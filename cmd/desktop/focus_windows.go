//go:build windows

package main

import (
	"log/slog"
	"os"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procEnumWindows              = user32.NewProc("EnumWindows")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procGetWindowTextW           = user32.NewProc("GetWindowTextW")
	procGetWindowLongPtrW        = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtrW        = user32.NewProc("SetWindowLongPtrW")
	procCallWindowProcW          = user32.NewProc("CallWindowProcW")
	procDefWindowProcW           = user32.NewProc("DefWindowProcW")

	focusHookMu        sync.Mutex
	focusHookInstalled bool
	origWndProc        atomic.Uintptr
	safeWndProcPtr     = syscall.NewCallback(safeFocusWndProc)
)

const wmSetFocus = 0x0007

// safeFocusWndProc evita o crash do Wails v2 / go-webview2 (issue #6745) no Windows,
// onde WM_SETFOCUS ao abrir/fechar diálogos nativos (<input type="file">) chama
// Chromium.Focus() -> MoveFocus() em estado transitório e dispara os.Exit(1).
func safeFocusWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	if msg == wmSetFocus {
		ret, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
		return ret
	}
	if prev := origWndProc.Load(); prev != 0 {
		ret, _, _ := procCallWindowProcW.Call(prev, hwnd, msg, wParam, lParam)
		return ret
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return ret
}

func findMainWindowHWND(expectedTitle string) uintptr {
	targetPID := uint32(os.Getpid())
	var found uintptr
	cb := syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
		var pid uint32
		_, _, _ = procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if pid != targetPID {
			return 1 // continue
		}
		buf := make([]uint16, 128)
		n, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if n > 0 && windows.UTF16ToString(buf[:n]) == expectedTitle {
			found = hwnd
			return 0 // stop
		}
		return 1
	})
	_, _, _ = procEnumWindows.Call(cb, 0)
	return found
}

func installSafeFocusHook() {
	focusHookMu.Lock()
	defer focusHookMu.Unlock()
	if focusHookInstalled {
		return
	}
	hwnd := findMainWindowHWND("ALECE")
	if hwnd == 0 {
		slog.Warn("janela principal não localizada para proteção de foco WebView2")
		return
	}
	const gwlpWndProc = ^uintptr(3) // GWLP_WNDPROC (-4)
	existing, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlpWndProc)
	if existing == 0 || existing == safeWndProcPtr {
		return
	}
	origWndProc.Store(existing)
	prev, _, err := procSetWindowLongPtrW.Call(hwnd, gwlpWndProc, safeWndProcPtr)
	if prev == 0 {
		origWndProc.Store(0)
		slog.Warn("não foi possível ativar proteção de foco WebView2", "error", err)
		return
	}
	origWndProc.Store(prev)
	focusHookInstalled = true
	slog.Info("proteção de foco WebView2 ativada")
}
