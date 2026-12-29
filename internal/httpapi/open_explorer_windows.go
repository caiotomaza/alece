//go:build windows

package httpapi

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// openFileManager opens Windows Explorer directly at the backup folder,
// optionally highlighting the selected backup file.
// Uses SysProcAttr.CmdLine so Go does not quote "/select,<path>" together,
// which causes explorer.exe to ignore /select and fall back to Documents.
func openFileManager(absTarget string, selectFile bool) error {
	clean := filepath.Clean(absTarget)
	clean = strings.ReplaceAll(clean, `"`, "")
	// Escape trailing backslash (e.g. drive root "D:\") so it does not escape the closing quote.
	quoted := clean
	if strings.HasSuffix(quoted, `\`) {
		quoted += `\`
	}
	explorerPath := "explorer.exe"
	if sysRoot := strings.TrimSpace(os.Getenv("SystemRoot")); sysRoot != "" {
		cand := filepath.Join(sysRoot, "explorer.exe")
		if _, err := os.Stat(cand); err == nil {
			explorerPath = cand
		}
	}
	cmd := exec.Command(explorerPath)
	if selectFile {
		cmd.SysProcAttr = &syscall.SysProcAttr{
			CmdLine: `explorer.exe /select,"` + quoted + `"`,
		}
	} else {
		cmd.SysProcAttr = &syscall.SysProcAttr{
			CmdLine: `explorer.exe "` + quoted + `"`,
		}
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
