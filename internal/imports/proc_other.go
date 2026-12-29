//go:build !windows

package imports

import "os/exec"

func hideWindow(_ *exec.Cmd) {}
