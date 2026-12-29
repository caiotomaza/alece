//go:build windows

package main

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"alece/internal/app"
	"alece/internal/updater"
	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	appName      = "alece"
	appPublisher = "alece"
	uninstallKey = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\alece`
)

var appVersion = updater.CurrentVersion

func main() {
	uninstallMode := flag.Bool("uninstall", false, "desinstalar o alece")
	purgeData := flag.Bool("purge-data", false, "remover também os backups ao desinstalar")
	updateOnly := flag.Bool("update-only", false, "atualizar instalação existente preservando dados e backups")
	restoreBackup := flag.String("restore-backup", "", "caminho opcional de backup .zip para restaurar na instalação inicial")
	silent := flag.Bool("silent", false, "executar sem janela gráfica")
	flag.Parse()

	if !isElevated() {
		if err := relaunchElevated(); err != nil {
			if !*silent {
				messageBox("Instalação do alece", "É necessário autorizar a elevação de administrador (UAC) para continuar.", 0x10)
			}
			os.Exit(1)
		}
		return
	}

	exeName := strings.ToLower(filepath.Base(os.Args[0]))
	if *uninstallMode || strings.Contains(exeName, "desinstalador") || strings.Contains(exeName, "uninstall") {
		if err := uninstallFlow(*purgeData, *silent); err != nil {
			if !*silent {
				messageBox("Desinstalador alece", "Não foi possível desinstalar o alece:\n\n"+err.Error(), 0x10)
			}
			os.Exit(1)
		}
		return
	}

	installDir := defaultInstallDir()
	installed, installedVer := detectExistingInstall(installDir)

	if *updateOnly {
		cfg := wizardConfig{
			InstallDir:    installDir,
			CreateDesktop: true,
			CreateStart:   true,
			LaunchAfter:   false,
			Confirmed:     true,
		}
		if err := installWithBackup(cfg, true, false); err != nil {
			os.Exit(1)
		}
		return
	}

	if installed && !*silent {
		action := runMaintenanceWizard(installDir, installedVer, appVersion)
		switch action {
		case "update":
			cfg := wizardConfig{
				InstallDir:    installDir,
				CreateDesktop: true,
				CreateStart:   true,
				LaunchAfter:   true,
				Confirmed:     true,
			}
			if err := installWithBackup(cfg, false, false); err != nil {
				messageBox("Atualização do alece", "Não foi possível atualizar o alece:\n\n"+err.Error(), 0x10)
				os.Exit(1)
			}
			return
		case "repair":
			cfg := wizardConfig{
				InstallDir:    installDir,
				CreateDesktop: true,
				CreateStart:   true,
				LaunchAfter:   true,
				Confirmed:     true,
			}
			if err := installWithBackup(cfg, false, true); err != nil {
				messageBox("Reparo do alece", "Não foi possível reparar o alece:\n\n"+err.Error(), 0x10)
				os.Exit(1)
			}
			return
		case "uninstall":
			if err := uninstallFlow(false, false); err != nil {
				messageBox("Desinstalador alece", "Não foi possível desinstalar o alece:\n\n"+err.Error(), 0x10)
				os.Exit(1)
			}
			return
		default:
			return
		}
	}

	cfg := wizardConfig{
		InstallDir:    installDir,
		RestoreBackup: *restoreBackup,
		CreateDesktop: true,
		CreateStart:   true,
		LaunchAfter:   true,
		Confirmed:     true,
	}
	if !*silent {
		cfg = runInstallWizard(installDir, *restoreBackup)
		if !cfg.Confirmed {
			return
		}
	}

	apply := func() error {
		if existing, _ := detectExistingInstall(cfg.InstallDir); existing {
			return installWithBackup(cfg, *silent, false)
		}
		return install(cfg, *silent)
	}
	if err := apply(); err != nil {
		if !*silent {
			messageBox("Instalação do alece", "Não foi possível concluir a instalação do alece:\n\n"+err.Error(), 0x10)
		}
		os.Exit(1)
	}
}

func detectExistingInstall(installDir string) (bool, string) {
	if _, err := os.Stat(filepath.Join(installDir, "alece.exe")); err != nil {
		return false, ""
	}
	if b, err := os.ReadFile(filepath.Join(installDir, "config", "version.txt")); err == nil {
		if v := strings.TrimSpace(string(b)); v != "" {
			return true, v
		}
	}
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, uninstallKey, registry.QUERY_VALUE); err == nil {
		defer k.Close()
		if v, _, err := k.GetStringValue("DisplayVersion"); err == nil && strings.TrimSpace(v) != "" {
			return true, strings.TrimSpace(v)
		}
	}
	return true, "desconhecida"
}

// Não encerre processos pelo nome. Outra instalação pode estar em uso.
func checkClosed(dir string) error {
	path, err := windows.UTF16PtrFromString(filepath.Join(dir, "alece.exe"))
	if err != nil {
		return err
	}
	h, err := windows.CreateFile(path, windows.GENERIC_READ|windows.DELETE, 0, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("use Sair na bandeja e confira as permissões antes de continuar: %w", err)
	}
	return windows.CloseHandle(h)
}

func isElevated() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}

func relaunchElevated() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cwd, _ := os.Getwd()
	var quotedArgs []string
	for _, a := range os.Args[1:] {
		quotedArgs = append(quotedArgs, syscall.EscapeArg(a))
	}
	verbPtr, _ := syscall.UTF16PtrFromString("runas")
	exePtr, _ := syscall.UTF16PtrFromString(exe)
	argPtr, _ := syscall.UTF16PtrFromString(strings.Join(quotedArgs, " "))
	cwdPtr, _ := syscall.UTF16PtrFromString(cwd)
	return windows.ShellExecute(0, verbPtr, exePtr, argPtr, cwdPtr, windows.SW_SHOWNORMAL)
}

func defaultInstallDir() string {
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, uninstallKey, registry.QUERY_VALUE); err == nil {
		defer k.Close()
		if dir, _, e := k.GetStringValue("InstallLocation"); e == nil && filepath.IsAbs(dir) {
			return filepath.Clean(dir)
		}
	}

	if pf := os.Getenv("ProgramFiles"); pf != "" {
		return filepath.Join(pf, appName)
	}
	return filepath.Join(`C:\Program Files`, appName)
}

func preventiveBackup(dir, dest string, run func(string, ...string) error) error {
	if err := run(filepath.Join(dir, "alece.exe"), "-data-dir", dir, "-backup", dest); err != nil {
		return fmt.Errorf("backup preventivo não concluído: %w", err)
	}
	if _, err := app.ValidateBackupZip(context.Background(), dest); err != nil {
		return fmt.Errorf("backup preventivo inválido: %w", err)
	}
	return nil
}

func installWithBackup(cfg wizardConfig, silent, isRepair bool) (result error) {
	defer func() {
		if result != nil {
			_ = updater.SaveState(cfg.InstallDir, updater.State{Status: "error", TargetVersion: appVersion, Message: "Manutenção interrompida"})
		}
	}()
	installDir := filepath.Clean(cfg.InstallDir)
	_ = updater.SaveState(installDir, updater.State{
		Status:        "updating",
		Percent:       15,
		TargetVersion: appVersion,
		Message:       "Verificando se o aplicativo está fechado...",
	})

	if err := checkClosed(installDir); err != nil {
		return err
	}

	// Create preventive backup before updating or repairing if DB exists.
	dbPath, err := installedDatabase(installDir)
	if err != nil {
		return err
	}
	backupDir := filepath.Join(installDir, "backups")
	if dbPath != "" {
		_ = updater.SaveState(installDir, updater.State{
			Status:        "updating",
			Percent:       35,
			TargetVersion: appVersion,
			Message:       "Criando backup preventivo...",
		})
		if err := os.MkdirAll(backupDir, 0700); err != nil {
			return err
		}
		label := "pre-update-"
		if isRepair {
			label = "pre-repair-"
		}
		bkpDest := filepath.Join(backupDir, label+time.Now().Format("2006-01-02-150405.000000000")+".zip")
		if err := preventiveBackup(installDir, bkpDest, runHidden); err != nil {
			_ = updater.SaveState(installDir, updater.State{Status: "error", TargetVersion: appVersion, Message: "Falha no backup preventivo"})
			return err
		}
	}

	_ = updater.SaveState(installDir, updater.State{
		Status:        "updating",
		Percent:       65,
		TargetVersion: appVersion,
		Message:       "Aplicando novos arquivos...",
	})

	err = install(cfg, silent)
	if err != nil {
		_ = updater.SaveState(installDir, updater.State{
			Status:        "error",
			Percent:       0,
			TargetVersion: appVersion,
			Message:       err.Error(),
		})
		return err
	}

	_ = updater.SaveState(installDir, updater.State{
		Status:        "updated",
		Percent:       100,
		TargetVersion: appVersion,
		Message:       "Concluído com sucesso.",
	})
	return nil
}

func install(cfg wizardConfig, silent bool) error {
	installDir := filepath.Clean(cfg.InstallDir)
	dataDir := filepath.Join(installDir, "data")
	dbPath := filepath.Join(dataDir, "alece.db")

	if err := os.MkdirAll(installDir, 0755); err != nil {
		return fmt.Errorf("execute o instalador como Administrador para gravar em %s: %w", installDir, err)
	}

	owner, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	grant := func(p string) error {
		// Não conceder escrita ao grupo de todos os usuários da máquina.
		return runHidden("icacls", p, "/grant", "*"+owner.User.Sid.String()+":(OI)(CI)M", "/T", "/Q")
	}
	mutableSubs := []string{"data", "backups", "logs", "uploads", filepath.Join("uploads", "avatars"), "temp", "config"}
	for _, sub := range mutableSubs {
		p := filepath.Join(installDir, sub)
		if err := os.MkdirAll(p, 0755); err != nil {
			return fmt.Errorf("falha ao criar pasta %s: %w", sub, err)
		}
		if err := grant(p); err != nil {
			return fmt.Errorf("falha na permissão de %s: %w", sub, err)
		}
	}

	if cfg.RestoreBackup != "" {
		if _, err := os.Stat(dbPath); err == nil {
			return errors.New("já existe um banco de dados instalado nesta pasta; faça a restauração dentro do alece em Configurações > Backup")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		err := app.RestoreZipToDir(ctx, cfg.RestoreBackup, dataDir)
		cancel()
		if err != nil {
			return fmt.Errorf("falha ao restaurar backup selecionado: %w", err)
		}
		for _, sub := range []string{"data", "uploads", "config"} {
			if err := grant(filepath.Join(installDir, sub)); err != nil {
				return err
			}
		}
	}

	stageDir, err := os.MkdirTemp(installDir, ".stage-")
	if err != nil {
		return fmt.Errorf("falha ao preparar pasta temporária: %w", err)
	}
	defer os.RemoveAll(stageDir)

	if err := extractPayload(stageDir); err != nil {
		return err
	}

	if err := replaceProgram(stageDir, installDir, os.Rename); err != nil {
		return err
	}

	// Write installed version and default update config (auto_update=true on fresh installs).
	updater.WriteInstalledVersion(installDir, appVersion)
	if _, err := os.Stat(filepath.Join(installDir, "config", "update.json")); err != nil {
		_ = updater.SaveConfig(installDir, updater.Config{AutoUpdate: true})
	}

	uninstallerPath := filepath.Join(installDir, "desinstalador.exe")
	if selfPath, err := os.Executable(); err == nil {
		if selfBytes, err := os.ReadFile(selfPath); err == nil {
			_ = os.WriteFile(uninstallerPath, selfBytes, 0755)
		}
	}

	exePath := filepath.Join(installDir, "alece.exe")
	iconPath := filepath.Join(installDir, "alece.ico")
	if _, err := os.Stat(iconPath); err != nil {
		iconPath = exePath + ",0"
	}

	if err := createShortcuts(exePath, installDir, iconPath, cfg.CreateDesktop, cfg.CreateStart); err != nil {
		return err
	}
	if err := writeUninstallRegistry(installDir, uninstallerPath, iconPath); err != nil {
		return err
	}
	notifyShell()

	if !silent {
		if cfg.LaunchAfter {
			runCountdownPopup(installDir, 10)
		} else {
			messageBox(
				"Instalação do alece",
				"Instalação concluída com sucesso em:\n"+installDir+"\n\nO ícone do alece ficará disponível na bandeja do sistema (ao lado do relógio) com as opções Abrir e Sair.",
				0x40,
			)
		}
	}

	if cfg.LaunchAfter {
		cmd := exec.Command(exePath)
		cmd.Dir = installDir
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
		return cmd.Start()
	}
	return nil
}

func runHidden(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return cmd.Run()
}

func uninstallFlow(purgeData, silent bool) error {
	installDir := defaultInstallDir()
	if !silent {
		if messageBox("Desinstalador alece", "Remover o programa de "+installDir+"? Os dados serão preservados por padrão.", 0x124) != 6 {
			return nil
		}
		purgeData = messageBox("Dados do ALECE", "Apagar também o banco, as fotos, as configurações e os backups? Esta ação é irreversível.", 0x134) == 6
	}
	if err := checkClosed(installDir); err != nil {
		return err
	}
	if err := removeComponents(installDir, purgeData); err != nil {
		return err
	}
	uninstaller := filepath.Join(installDir, "desinstalador.exe")
	if err := os.Remove(uninstaller); err != nil && !os.IsNotExist(err) {
		path, e := windows.UTF16PtrFromString(uninstaller)
		if e != nil {
			return e
		}
		if e = windows.MoveFileEx(path, nil, windows.MOVEFILE_DELAY_UNTIL_REBOOT); e != nil {
			return e
		}
	}
	removeShortcuts()
	if err := registry.DeleteKey(registry.LOCAL_MACHINE, uninstallKey); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	notifyShell()
	if !silent {
		messageBox("Desinstalador alece", "Programa removido. Arquivos em uso podem exigir reinicialização.", 0x40)
	}
	return nil
}

func extractPayload(target string) error {
	zr, err := zip.NewReader(bytes.NewReader(payload), int64(len(payload)))
	if err != nil {
		return err
	}
	base := filepath.Clean(target) + string(filepath.Separator)
	for _, f := range zr.File {
		dest := filepath.Join(target, filepath.FromSlash(f.Name))
		if !strings.HasPrefix(filepath.Clean(dest)+string(filepath.Separator), base) && filepath.Clean(dest) != filepath.Clean(target) {
			return errors.New("pacote de instalação inválido")
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(dest, 0755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(dest, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0755)
		if err != nil {
			_ = rc.Close()
			return err
		}
		_, copyErr := io.Copy(out, rc)
		closeErr := out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

func resolveShortcutDirs(shell *ole.IDispatch, desktop, startMenu bool) []string {
	seen := map[string]bool{}
	var dirs []string
	addDir := func(d string) {
		d = strings.TrimSpace(d)
		if d == "" {
			return
		}
		key := strings.ToLower(filepath.Clean(d))
		if !seen[key] {
			seen[key] = true
			dirs = append(dirs, d)
		}
	}

	if shell != nil {
		if desktop {
			for _, special := range []string{"Desktop", "AllUsersDesktop"} {
				if raw, err := oleutil.CallMethod(shell, "SpecialFolders", special); err == nil {
					addDir(raw.ToString())
				}
			}
		}
		if startMenu {
			for _, special := range []string{"AllUsersPrograms", "Programs"} {
				if raw, err := oleutil.CallMethod(shell, "SpecialFolders", special); err == nil {
					addDir(raw.ToString())
				}
			}
		}
	}
	if startMenu {
		if pd := os.Getenv("ProgramData"); pd != "" {
			addDir(filepath.Join(pd, "Microsoft", "Windows", "Start Menu", "Programs"))
		}
	}
	if desktop {
		if pub := os.Getenv("PUBLIC"); pub != "" {
			addDir(filepath.Join(pub, "Desktop"))
		}
	}
	return dirs
}

func createShortcuts(targetExe, workDir, iconLocation string, desktop, startMenu bool) error {
	if !desktop && !startMenu {
		return nil
	}
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		return err
	}
	defer ole.CoUninitialize()
	obj, err := oleutil.CreateObject("WScript.Shell")
	if err != nil {
		return err
	}
	defer obj.Release()
	shell, err := obj.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return err
	}
	defer shell.Release()

	for _, dir := range resolveShortcutDirs(shell, desktop, startMenu) {
		if err := os.MkdirAll(dir, 0755); err != nil {
			continue
		}
		_ = os.Remove(filepath.Join(dir, "ALECE.lnk"))
		linkPath := filepath.Join(dir, "alece.lnk")
		raw, err := oleutil.CallMethod(shell, "CreateShortcut", linkPath)
		if err != nil {
			continue
		}
		link := raw.ToIDispatch()
		oleutil.PutProperty(link, "TargetPath", targetExe)
		oleutil.PutProperty(link, "WorkingDirectory", workDir)
		oleutil.PutProperty(link, "IconLocation", iconLocation)
		oleutil.PutProperty(link, "Description", "alece — controle financeiro pessoal")
		_, _ = oleutil.CallMethod(link, "Save")
		link.Release()
	}
	return nil
}

func removeShortcuts() {
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err == nil {
		defer ole.CoUninitialize()
		if obj, err := oleutil.CreateObject("WScript.Shell"); err == nil {
			defer obj.Release()
			if shell, err := obj.QueryInterface(ole.IID_IDispatch); err == nil {
				defer shell.Release()
				for _, dir := range resolveShortcutDirs(shell, true, true) {
					_ = os.Remove(filepath.Join(dir, "alece.lnk"))
					_ = os.Remove(filepath.Join(dir, "ALECE.lnk"))
				}
				return
			}
		}
	}
	for _, dir := range resolveShortcutDirs(nil, true, true) {
		_ = os.Remove(filepath.Join(dir, "alece.lnk"))
		_ = os.Remove(filepath.Join(dir, "ALECE.lnk"))
	}
}

func writeUninstallRegistry(installDir, uninstallerPath, iconPath string) error {
	_ = registry.DeleteKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\ALECE`)
	k, _, err := registry.CreateKey(registry.LOCAL_MACHINE, uninstallKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	_ = k.SetStringValue("DisplayName", appName)
	_ = k.SetStringValue("Publisher", appPublisher)
	_ = k.SetStringValue("DisplayVersion", appVersion)
	_ = k.SetStringValue("InstallLocation", installDir)
	_ = k.SetStringValue("DisplayIcon", iconPath)
	_ = k.SetStringValue("UninstallString", `"`+uninstallerPath+`" -uninstall`)
	_ = k.SetDWordValue("NoModify", 1)
	_ = k.SetDWordValue("NoRepair", 1)
	return nil
}

func notifyShell() {
	const (
		shcneAssocChanged = 0x08000000
		shcnfIdList       = 0x0000
	)
	_, _, _ = syscall.NewLazyDLL("shell32.dll").NewProc("SHChangeNotify").Call(
		shcneAssocChanged,
		shcnfIdList,
		0,
		0,
	)
}

func messageBox(title, body string, flags uintptr) int {
	t, _ := syscall.UTF16PtrFromString(title)
	b, _ := syscall.UTF16PtrFromString(body)
	ret, _, _ := syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(
		0,
		uintptr(unsafe.Pointer(b)),
		uintptr(unsafe.Pointer(t)),
		flags,
	)
	return int(ret)
}
