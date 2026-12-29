//go:build !windows

package httpapi

import (
	"os/exec"
	"path/filepath"
	"runtime"
)

func openFileManager(absTarget string, selectFile bool) error {
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		if selectFile {
			cmd = exec.Command("open", "-R", absTarget)
		} else {
			cmd = exec.Command("open", absTarget)
		}
	} else {
		openDir := absTarget
		if selectFile {
			openDir = filepath.Dir(openDir)
		}
		cmd = exec.Command("xdg-open", openDir)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
