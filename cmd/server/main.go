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
	"sync/atomic"
	"syscall"
	"time"

	"alece/internal/app"
	"alece/internal/updater"
	_ "time/tzdata"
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

// defaultDesktopRootDir stores runtime application data (data, uploads, config, temp)
// in %LOCALAPPDATA%\alece on Windows (standard Windows convention) and in UserConfigDir/alece elsewhere.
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

// resolveDesktopBackupsAndLogsDirs keeps backups and logs inside the Windows installation folder
// (C:\Program Files\alece\backups and C:\Program Files\alece\logs) when writable,
// falling back to rootDir\backups and rootDir\logs.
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

// migrateLegacyDataFromDir performs a safe one-time migration of data/alece.db, uploads, and config
// from a legacy installation directory (such as C:\Program Files\alece) into targetRootDir (%LOCALAPPDATA%\alece).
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
		// On Windows GUI builds (-H=windowsgui), os.Stderr has no console handle and returns an error.
		// Never let a stderr write failure prevent persisting logs to disk.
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

func run() error {
	address := flag.String(
		"addr",
		envOr("ALECE_ADDR", "127.0.0.1:8080"),
		"HTTP listen address",
	)

	dataDir := flag.String(
		"data-dir",
		envOr("ALECE_DATA_DIR", ""),
		"persistent data directory",
	)

	backup := flag.String("backup", "", "salvar cópia em um novo arquivo (.zip ou .db)")
	restore := flag.String("restore", "", "restaurar em diretório vazio (.zip ou .db)")
	flag.Parse()

	desktop := len(os.Args) == 1 && *dataDir == "" && os.Getenv("ALECE_ADDR") == ""
	if desktop {
		dir, err := defaultDesktopRootDir()
		if err != nil {
			return err
		}
		*dataDir = dir
		*address = "127.0.0.1:19761"
	}
	if *dataDir == "" {
		return fmt.Errorf("data directory is required")
	}

	rootDir, dbPath := resolvePaths(*dataDir)
	backupDir := filepath.Join(rootDir, "backups")
	logDir := filepath.Join(rootDir, "logs")
	if desktop {
		backupDir, logDir = resolveDesktopBackupsAndLogsDirs(rootDir)
	}
	ensureLayout(rootDir, backupDir, logDir)

	if logFile, err := openRunLog(logDir); err == nil {
		defer logFile.Close()
	} else {
		slog.Warn("não foi possível abrir arquivo de log", "error", err)
	}

	if desktop {
		migrateLegacyWindowsData(rootDir)
		if busy, st := updater.IsInProgress(rootDir); busy {
			msg := fmt.Sprintf("O alece está em atualização no momento (%d%%). Aguarde a conclusão para abrir novamente.", st.Percent)
			showInfoDialog("alece", msg)
			return nil
		}
		updater.WriteInstalledVersion(rootDir, updater.CurrentVersion)
	}

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	if *restore != "" {
		if *backup != "" {
			return errors.New("selecione uma operação")
		}
		return app.Restore(ctx, *restore, dbPath)
	}
	startup, cancel := context.WithTimeout(
		ctx, 15*time.Second,
	)

	application, err := app.Open(startup, dbPath)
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

	// Check-up silencioso de integridade na inicialização (banco, permissões e backups).
	preflightCtx, preflightCancel := context.WithTimeout(ctx, 10*time.Second)
	pf := application.PreFlightCheck(preflightCtx)
	preflightCancel()
	if pf.OK {
		slog.Info("check-up inicial concluído", "modo", updater.DetectRuntimeMode(), "integridade", pf.DBIntegrity, "backups", pf.BackupCount)
	} else {
		slog.Warn("check-up inicial encontrou alertas", "modo", updater.DetectRuntimeMode(), "alertas", pf.Issues)
	}

	// Periodic daily backup checkpoint (works for Desktop, Linux, Docker, and NAS).
	go func() {
		ticker := time.NewTicker(6 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				bCtx, bCancel := context.WithTimeout(context.Background(), 30*time.Second)
				if path, err := application.AutoBackup(bCtx, backupDir, 3, now); err != nil {
					slog.Warn("falha no backup automático periódico", "error", err)
				} else if path != "" {
					slog.Info("backup automático periódico salvo", "arquivo", filepath.Base(path))
				}
				bCancel()
			}
		}
	}()

	// Graceful shutdown: wait for any in-progress backup and save today's daily ZIP backup before exiting.
	defer func() {
		application.WaitBackups()
		backupCtx, backupCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer backupCancel()
		if path, err := application.AutoBackup(backupCtx, backupDir, 3, time.Now()); err != nil {
			slog.Warn("falha no backup automático ao encerrar", "error", err)
		} else if path != "" {
			slog.Info("backup automático salvo ao encerrar", "arquivo", filepath.Base(path))
		}
		if desktop && updater.DetectRuntimeMode().SupportsAutoUpdate() {
			uCfg := updater.LoadConfig(rootDir)
			if updater.ShouldCheckToday(uCfg, time.Now()) {
				uCtx, uCancel := context.WithTimeout(context.Background(), 15*time.Second)
				if st, err := updater.CheckLatestRelease(uCtx, rootDir); err != nil {
					slog.Warn("falha ao verificar atualização ao encerrar", "error", err)
				} else if st.UpdateAvailable {
					slog.Info("nova versão disponível no GitHub", "atual", st.CurrentVersion, "nova", st.LatestVersion)
				}
				uCancel()
			}
		}
	}()

	const desktopIdleTimeout = 30 * time.Second
	var lastActivity atomic.Int64
	var handler http.Handler
	if desktop {
		lastActivity.Store(time.Now().UnixNano())

		onActivity := func() {
			lastActivity.Store(time.Now().UnixNano())
		}
		// Ao fechar a aba (/api/bye), reinicia o marco de atividade para iniciar exatamente
		// a contagem de 30s; se nenhuma aba voltar a enviar heartbeat, faz backup automático e encerra.
		onBye := func() {
			lastActivity.Store(time.Now().UnixNano())
			slog.Info("aba do navegador fechada; aguardando 30s para backup e encerramento")
		}

		handler, err = application.HandlerWithHooks(onActivity, onBye)
	} else {
		handler, err = application.Handler()
	}
	if err != nil {
		return err
	}
	server := &http.Server{
		Addr:              *address,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    32 * 1024,
	}

	listener, err := net.Listen("tcp", *address)
	if err != nil {
		if desktop {
			client := http.Client{Timeout: 2 * time.Second}
			resp, e := client.Get("http://" + *address + "/healthz")
			if e == nil {
				defer resp.Body.Close()
				if resp.StatusCode == 200 && resp.Header.Get("X-Alece") == "local" {
					return openBrowser("http://" + *address)
				}
			}
		}
		return err
	}
	defer listener.Close()
	serverErrors := make(chan error, 1)

	go func() {
		slog.Info("server starting", "address", *address, "rootDir", rootDir, "dbPath", dbPath, "backupDir", backupDir, "logDir", logDir)
		serverErrors <- server.Serve(listener)
	}()

	if desktop {
		url := "http://" + *address
		lastActivity.Store(time.Now().UnixNano())
		go startDesktopIdleWatchdog(ctx, &lastActivity, desktopIdleTimeout, time.Second, func() {
			slog.Info("inatividade de 30s sem aba ativa no navegador; iniciando backup automático e encerrando")
			stop()
		})

		if err = openBrowser(url); err != nil {
			slog.Warn("Abra o alece no navegador", "endereço", *address)
		}
	}

	select {
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}

	case <-ctx.Done():
		slog.Info("server shutting down")

		shutdown, cancel := context.WithTimeout(
			context.Background(), 15*time.Second,
		)
		defer cancel()

		if err := server.Shutdown(shutdown); err != nil {
			_ = server.Close()
			return err
		}
	}

	return nil
}

func startDesktopIdleWatchdog(ctx context.Context, lastActivity *atomic.Int64, timeout, poll time.Duration, onTimeout func()) {
	ticker := time.NewTicker(poll)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			last := time.Unix(0, lastActivity.Load())
			if time.Since(last) >= timeout {
				onTimeout()
				return
			}
		}
	}
}

func main() {
	if err := run(); err != nil {
		slog.Error("server failed", "error", err)
		os.Exit(1)
	}
}
