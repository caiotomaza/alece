//go:build !windows

package main

func startSystemTray(onOpen, onExit func()) func() {
	return func() {}
}

func showInfoDialog(title, msg string) {}
