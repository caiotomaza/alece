package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	_ "time/tzdata"

	"alece/internal/app"
	"alece/internal/updater"
	"alece/web"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func isDirWritable(dir string) bool {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return false
	}
	f, err := os.CreateTemp(dir, ".alece-write-check-*")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}

func defaultDesktopRootDir() (string, error) {
	if runtime.GOOS == "windows" {
		if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
			return filepath.Join(localAppData, "alece"), nil
		}
	}
	root, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "alece"), nil
}

func resolveDesktopBackupsAndLogsDirs(rootDir string) (backupDir, logDir string) {
	backupDir = filepath.Join(rootDir, "backups")
	logDir = filepath.Join(rootDir, "logs")
	if runtime.GOOS != "windows" {
		return backupDir, logDir
	}
	var candidates []string
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Dir(exe))
	}
	if pf := os.Getenv("ProgramFiles"); pf != "" {
		candidates = append(candidates, filepath.Join(pf, "alece"))
	}
	for _, cand := range candidates {
		bDir := filepath.Join(cand, "backups")
		lDir := filepath.Join(cand, "logs")
		if isDirWritable(bDir) && isDirWritable(lDir) {
			return bDir, lDir
		}
	}
	return backupDir, logDir
}

func copyFilePreserveTime(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	_ = os.Chtimes(dst, info.ModTime(), info.ModTime())
	return nil
}

func copyDirMerge(srcDir, dstDir string) error {
	info, err := os.Stat(srcDir)
	if err != nil || !info.IsDir() {
		return nil
	}
	return filepath.WalkDir(srcDir, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		rel, err := filepath.Rel(srcDir, path)
		if err != nil || rel == "." {
			return nil
		}
		dst := filepath.Join(dstDir, rel)
		if d.IsDir() {
			return os.MkdirAll(dst, 0700)
		}
		srcInfo, err := d.Info()
		if err != nil {
			return nil
		}
		if dstInfo, err := os.Stat(dst); err == nil && !srcInfo.ModTime().After(dstInfo.ModTime()) {
			return nil
		}
		return copyFilePreserveTime(path, dst)
	})
}

func effectiveSQLiteModTime(dbPath string) (time.Time, bool) {
	info, err := os.Stat(dbPath)
	if err != nil || info.IsDir() {
		return time.Time{}, false
	}
	latest := info.ModTime()
	for _, suffix := range []string{"-wal", "-shm"} {
		if si, err := os.Stat(dbPath + suffix); err == nil && !si.IsDir() && si.ModTime().After(latest) {
			latest = si.ModTime()
		}
	}
	return latest, true
}

func migrateLegacyDataFromDir(legacyDir, targetRootDir string) (bool, error) {
	cleanLegacy := filepath.Clean(legacyDir)
	cleanTarget := filepath.Clean(targetRootDir)
	if strings.EqualFold(cleanLegacy, cleanTarget) {
		return false, nil
	}
	markerPath := filepath.Join(cleanTarget, "config", ".migrated-from-programfiles")
	if _, err := os.Stat(markerPath); err == nil {
		return false, nil
	}
	legacyDB := filepath.Join(cleanLegacy, "data", "alece.db")
	legacyMod, ok := effectiveSQLiteModTime(legacyDB)
	if !ok {
		return false, nil
	}

	targetDataDir := filepath.Join(cleanTarget, "data")
	targetDB := filepath.Join(targetDataDir, "alece.db")
	if err := os.MkdirAll(targetDataDir, 0700); err != nil {
		return false, err
	}
	if err := os.MkdirAll(filepath.Join(cleanTarget, "config"), 0700); err != nil {
		return false, err
	}

	shouldCopy := true
	hasExistingTarget := false
	if targetMod, exists := effectiveSQLiteModTime(targetDB); exists {
		hasExistingTarget = true
		if !legacyMod.After(targetMod) {
			shouldCopy = false
		}
	}

	if shouldCopy {
		stageDir, err := os.MkdirTemp(targetDataDir, ".migrate-stage-*")
		if err != nil {
			return false, err
		}
		defer os.RemoveAll(stageDir)

		stagedDB := filepath.Join(stageDir, "alece.db")
		if err := copyFilePreserveTime(legacyDB, stagedDB); err != nil {
			return false, err
		}
		var stagedSuffixes []string
		for _, suffix := range []string{"-wal", "-shm"} {
			if _, err := os.Stat(legacyDB + suffix); err == nil {
				if err := copyFilePreserveTime(legacyDB+suffix, stagedDB+suffix); err != nil {
					return false, err
				}
				stagedSuffixes = append(stagedSuffixes, suffix)
			}
		}

		stamp := time.Now().Format("20060102-150405")
		type renameRec struct{ oldPath, backupPath string }
		var backedUp []renameRec
		rollback := func() {
			for _, suffix := range append([]string{""}, stagedSuffixes...) {
				_ = os.Remove(targetDB + suffix)
			}
			for i := len(backedUp) - 1; i >= 0; i-- {
				_ = os.Rename(backedUp[i].backupPath, backedUp[i].oldPath)
			}
		}

		if hasExistingTarget {
			for _, suffix := range []string{"", "-wal", "-shm"} {
				src := targetDB + suffix
				if _, err := os.Stat(src); err == nil {
					bak := targetDB + ".old-" + stamp + suffix
					if err := os.Rename(src, bak); err != nil {
						rollback()
						return false, err
					}
					backedUp = append(backedUp, renameRec{oldPath: src, backupPath: bak})
				}
			}
		}

		for _, suffix := range append([]string{""}, stagedSuffixes...) {
			if err := os.Rename(stagedDB+suffix, targetDB+suffix); err != nil {
				rollback()
				return false, err
			}
		}

		if err := copyDirMerge(filepath.Join(cleanLegacy, "uploads"), filepath.Join(cleanTarget, "uploads")); err != nil {
			slog.Warn("falha parcial ao copiar uploads legados", "error", err)
		}
		if err := copyDirMerge(filepath.Join(cleanLegacy, "config"), filepath.Join(cleanTarget, "config")); err != nil {
			slog.Warn("falha parcial ao copiar config legado", "error", err)
		}

		_ = os.Rename(filepath.Join(cleanLegacy, "data"), filepath.Join(cleanLegacy, "data.migrated-"+stamp))
	}

	if err := os.WriteFile(markerPath, []byte(time.Now().UTC().Format(time.RFC3339)+"\n"), 0600); err != nil {
		return shouldCopy, err
	}
	return shouldCopy, nil
}

func migrateLegacyWindowsData(targetRootDir string) {
	if runtime.GOOS != "windows" {
		return
	}
	var candidates []string
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Dir(exe))
	}
	if pf := os.Getenv("ProgramFiles"); pf != "" {
		candidates = append(candidates, filepath.Join(pf, "alece"))
	}
	for _, cand := range candidates {
		migrated, err := migrateLegacyDataFromDir(cand, targetRootDir)
		if err != nil {
			slog.Warn("falha ao migrar dados antigos para AppData", "origem", cand, "destino", targetRootDir, "error", err)
			continue
		}
		if migrated {
			slog.Info("dados migrados com segurança para AppData Local", "origem", cand, "destino", targetRootDir)
			return
		}
	}
}

func resolvePaths(rootOrDataDir string) (rootDir, dbPath string) {
	clean := filepath.Clean(rootOrDataDir)
	base := strings.ToLower(filepath.Base(clean))
	if clean == string(filepath.Separator)+"data" {
		return clean, filepath.Join(clean, "alece.db")
	}
	if base == "data" || base == "dados" {
		return filepath.Dir(clean), filepath.Join(clean, "alece.db")
	}
	if _, err := os.Stat(filepath.Join(clean, "alece.db")); err == nil {
		return clean, filepath.Join(clean, "alece.db")
	}
	if _, err := os.Stat(filepath.Join(clean, "dados", "alece.db")); err == nil {
		return clean, filepath.Join(clean, "dados", "alece.db")
	}
	return clean, filepath.Join(clean, "data", "alece.db")
}

func ensureLayout(rootDir, backupDir, logDir string) {
	for _, sub := range []string{"data", "uploads", filepath.Join("uploads", "avatars"), "temp", "config"} {
		_ = os.MkdirAll(filepath.Join(rootDir, sub), 0700)
	}
	if backupDir != "" {
		_ = os.MkdirAll(backupDir, 0700)
	}
	if logDir != "" {
		_ = os.MkdirAll(logDir, 0700)
	}
}

type bestEffortMultiWriter struct {
	primary  io.Writer
	fallback io.Writer
}

func (w bestEffortMultiWriter) Write(p []byte) (int, error) {
	n, err := w.primary.Write(p)
	if w.fallback != nil {
		_, _ = w.fallback.Write(p)
	}
	return n, err
}

func openRunLog(logDir string) (*os.File, error) {
	if err := os.MkdirAll(logDir, 0700); err != nil {
		return nil, err
	}
	name := time.Now().Format("2006-01-02-15-04") + ".log"
	path := filepath.Join(logDir, name)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(bestEffortMultiWriter{
		primary:  file,
		fallback: os.Stderr,
	}, nil)))
	return file, nil
}

type desktopBridge struct {
	mu          sync.RWMutex
	ctx         context.Context
	closing     atomic.Bool
	application *app.App
	rootDir     string
	backupDir   string
}

func (d *desktopBridge) startup(ctx context.Context) {
	d.mu.Lock()
	d.ctx = ctx
	d.mu.Unlock()
}

func (d *desktopBridge) domReady(ctx context.Context) {
	restoreWindowState(ctx, d.rootDir)
	installSafeFocusHook()
	// Verificação diária opt-in de atualização em background (não bloqueia o encerramento).
	if updater.DetectRuntimeMode().SupportsAutoUpdate() {
		go func(root string) {
			select {
			case <-time.After(5 * time.Second):
			case <-ctx.Done():
				return
			}
			if d.closing.Load() {
				return
			}
			uCfg := updater.LoadConfig(root)
			if !updater.ShouldCheckToday(uCfg, time.Now()) {
				return
			}
			uCtx, uCancel := context.WithTimeout(ctx, 10*time.Second)
			defer uCancel()
			if st, err := updater.CheckLatestRelease(uCtx, root); err != nil {
				slog.Warn("falha ao verificar atualização em segundo plano", "error", err)
			} else if st.UpdateAvailable {
				slog.Info("nova versão disponível no GitHub", "atual", st.CurrentVersion, "nova", st.LatestVersion)
			}
		}(d.rootDir)
	}
}

func (d *desktopBridge) beforeClose(ctx context.Context) bool {
	d.closing.Store(true)
	captureAndSaveWindowState(ctx, d.rootDir)
	return false
}

func (d *desktopBridge) onSecondInstance(_ options.SecondInstanceData) {
	if d.closing.Load() {
		return
	}
	d.mu.RLock()
	ctx := d.ctx
	d.mu.RUnlock()
	if ctx != nil {
		wailsruntime.WindowUnminimise(ctx)
		wailsruntime.Show(ctx)
	}
}

func (d *desktopBridge) shutdown(_ context.Context) {
	d.closing.Store(true)
	waitCtx, waitCancel := context.WithTimeout(context.Background(), 10*time.Second)
	d.application.WaitBackupsTimeout(waitCtx)
	waitCancel()

	backupCtx, backupCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer backupCancel()
	if path, err := d.application.AutoBackup(backupCtx, d.backupDir, 3, time.Now()); err != nil {
		slog.Warn("falha no backup automático ao encerrar", "error", err)
	} else if path != "" {
		slog.Info("backup automático salvo ao encerrar", "arquivo", filepath.Base(path))
	}
}

func runHeadless(ctx context.Context, application *app.App, address, rootDir, dbPath, backupDir, logDir string) error {
	handler, err := application.Handler()
	if err != nil {
		return err
	}
	server := &http.Server{
		Addr:              address,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    32 * 1024,
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	defer listener.Close()
	serverErrors := make(chan error, 1)
	go func() {
		slog.Info("headless server starting", "address", address, "rootDir", rootDir, "dbPath", dbPath, "backupDir", backupDir, "logDir", logDir)
		serverErrors <- server.Serve(listener)
	}()
	select {
	case err := <-serverErrors:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(shutdownCtx)
	}
}

func run() error {
	address := flag.String("addr", envOr("ALECE_ADDR", ""), "HTTP listen address (headless/test mode)")
	dataDir := flag.String("data-dir", envOr("ALECE_DATA_DIR", ""), "persistent data directory")
	backup := flag.String("backup", "", "salvar cópia em um novo arquivo (.zip ou .db)")
	restore := flag.String("restore", "", "restaurar em diretório vazio (.zip ou .db)")
	flag.Parse()

	headless := *address != "" || *backup != "" || *restore != ""
	if *dataDir == "" {
		dir, err := defaultDesktopRootDir()
		if err != nil {
			return err
		}
		*dataDir = dir
	}

	rootDir, dbPath := resolvePaths(*dataDir)
	backupDir := filepath.Join(rootDir, "backups")
	logDir := filepath.Join(rootDir, "logs")
	if !headless {
		backupDir, logDir = resolveDesktopBackupsAndLogsDirs(rootDir)
	}
	ensureLayout(rootDir, backupDir, logDir)

	if logFile, err := openRunLog(logDir); err == nil {
		defer logFile.Close()
	} else {
		slog.Warn("não foi possível abrir arquivo de log", "error", err)
	}

	if !headless {
		migrateLegacyWindowsData(rootDir)
		if busy, st := updater.IsInProgress(rootDir); busy {
			msg := fmt.Sprintf("O ALECE está em atualização no momento (%d%%). Aguarde a conclusão para abrir novamente.", st.Percent)
			showInfoDialog("ALECE", msg)
			return nil
		}
		updater.WriteInstalledVersion(rootDir, updater.CurrentVersion)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if *restore != "" {
		if *backup != "" {
			return errors.New("selecione uma operação")
		}
		return app.Restore(ctx, *restore, dbPath)
	}

	startupCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	application, err := app.Open(startupCtx, dbPath)
	cancel()
	if err != nil {
		return err
	}
	defer application.Close()
	application.SetBackupDir(backupDir)
	application.SetLogDir(logDir)

	if *backup != "" {
		return application.Backup(ctx, *backup)
	}

	_ = app.PruneDailyBackups(backupDir, 3)

	preflightCtx, preflightCancel := context.WithTimeout(ctx, 10*time.Second)
	pf := application.PreFlightCheck(preflightCtx)
	preflightCancel()
	if pf.OK {
		slog.Info("check-up inicial concluído", "modo", updater.DetectRuntimeMode(), "integridade", pf.DBIntegrity, "backups", pf.BackupCount)
	} else {
		slog.Warn("check-up inicial encontrou alertas", "modo", updater.DetectRuntimeMode(), "alertas", pf.Issues)
	}

	if headless {
		return runHeadless(ctx, application, *address, rootDir, dbPath, backupDir, logDir)
	}

	// Native Desktop App (Wails v2): zero TCP port opened, single-instance lock,
	// automatic daily backup on close, opt-in GitHub update check (off by default).
	apiHandler, err := application.Handler()
	if err != nil {
		return err
	}
	bridge := &desktopBridge{
		application: application,
		rootDir:     rootDir,
		backupDir:   backupDir,
	}

	slog.Info("iniciando aplicativo desktop nativo", "rootDir", rootDir, "dbPath", dbPath, "backupDir", backupDir, "logDir", logDir)

	startWidth, startHeight := 1280, 820
	if saved, ok := loadWindowState(rootDir); ok {
		startWidth, startHeight = saved.Width, saved.Height
	}

	return wails.Run(&options.App{
		Title:     "ALECE",
		Width:     startWidth,
		Height:    startHeight,
		MinWidth:  960,
		MinHeight: 620,
		AssetServer: &assetserver.Options{
			Assets:  web.DistFS(),
			Handler: apiHandler,
		},
		BackgroundColour: &options.RGBA{R: 228, G: 230, B: 226, A: 255},
		OnStartup:        bridge.startup,
		OnDomReady:       bridge.domReady,
		OnBeforeClose:    bridge.beforeClose,
		OnShutdown:       bridge.shutdown,
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId:               "alece-desktop-single-instance",
			OnSecondInstanceLaunch: bridge.onSecondInstance,
		},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			DisableWindowIcon:    false,
		},
	})
}

func main() {
	if err := run(); err != nil {
		slog.Error("falha ao iniciar ALECE", "error", err)
		showInfoDialog("ALECE", "Não foi possível iniciar o ALECE: "+err.Error())
		os.Exit(1)
	}
}
