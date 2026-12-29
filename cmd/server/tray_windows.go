//go:build windows

package main

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wmDestroy       = 0x0002
	wmCommand       = 0x0111
	wmApp           = 0x8000
	wmTrayIcon      = wmApp + 1
	wmLButtonDblClk = 0x0203
	wmRButtonUp     = 0x0205
	wmContextMenu   = 0x007B

	nimAdd    = 0x00000000
	nimModify = 0x00000001
	nimDelete = 0x00000002

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004

	mfString    = 0x00000000
	mfSeparator = 0x00000800

	tpmRightButton = 0x0002
	tpmBottomAlign = 0x0020
	tpmReturnCmd   = 0x0100

	imageIcon      = 1
	lrLoadFromFile = 0x00000010
	lrDefaultSize  = 0x00000040

	cmdTrayOpen = 1001
	cmdTrayExit = 1002
)

var (
	user32                  = windows.NewLazySystemDLL("user32.dll")
	shell32                 = windows.NewLazySystemDLL("shell32.dll")
	kernel32                = windows.NewLazySystemDLL("kernel32.dll")
	procRegisterClassExW    = user32.NewProc("RegisterClassExW")
	procCreateWindowExW     = user32.NewProc("CreateWindowExW")
	procDestroyWindow       = user32.NewProc("DestroyWindow")
	procDefWindowProcW      = user32.NewProc("DefWindowProcW")
	procGetMessageW         = user32.NewProc("GetMessageW")
	procTranslateMessage    = user32.NewProc("TranslateMessage")
	procDispatchMessageW    = user32.NewProc("DispatchMessageW")
	procPostQuitMessage     = user32.NewProc("PostQuitMessage")
	procPostMessageW        = user32.NewProc("PostMessageW")
	procCreatePopupMenu     = user32.NewProc("CreatePopupMenu")
	procAppendMenuW         = user32.NewProc("AppendMenuW")
	procSetMenuDefaultItem  = user32.NewProc("SetMenuDefaultItem")
	procTrackPopupMenu      = user32.NewProc("TrackPopupMenu")
	procDestroyMenu         = user32.NewProc("DestroyMenu")
	procGetCursorPos        = user32.NewProc("GetCursorPos")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	procLoadImageW          = user32.NewProc("LoadImageW")
	procLoadIconW           = user32.NewProc("LoadIconW")
	procShellNotifyIconW    = shell32.NewProc("Shell_NotifyIconW")
	procGetModuleHandleW    = kernel32.NewProc("GetModuleHandleW")
)

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type point struct {
	x, y int32
}

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

type notifyIconDataW struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uVersion         uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
}

var (
	trayMu      sync.Mutex
	trayOnOpen  func()
	trayOnExit  func()
	trayExiting bool
	trayNID     notifyIconDataW
)

func loadTrayIcon(hInst uintptr) uintptr {
	if exe, err := os.Executable(); err == nil {
		icoPath := filepath.Join(filepath.Dir(exe), "alece.ico")
		if _, err := os.Stat(icoPath); err == nil {
			p, _ := syscall.UTF16PtrFromString(icoPath)
			h, _, _ := procLoadImageW.Call(0, uintptr(unsafe.Pointer(p)), imageIcon, 0, 0, lrLoadFromFile|lrDefaultSize)
			if h != 0 {
				return h
			}
		}
	}
	// Fallback to embedded RT_GROUP_ICON ID=1
	h, _, _ := procLoadIconW.Call(hInst, 1)
	if h != 0 {
		return h
	}
	// Default application icon
	h, _, _ = procLoadIconW.Call(0, 32512)
	return h
}

func setTrayTip(tip string) {
	trayMu.Lock()
	defer trayMu.Unlock()
	if trayNID.hWnd == 0 {
		return
	}
	for i := range trayNID.szTip {
		trayNID.szTip[i] = 0
	}
	u16, _ := syscall.UTF16FromString(tip)
	copy(trayNID.szTip[:len(trayNID.szTip)-1], u16)
	trayNID.uFlags = nifTip
	_, _, _ = procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&trayNID)))
}

func showTrayMenu(hwnd uintptr) {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)

	openText, _ := syscall.UTF16PtrFromString("Abrir alece")
	exitText, _ := syscall.UTF16PtrFromString("Sair")
	_, _, _ = procAppendMenuW.Call(menu, mfString, cmdTrayOpen, uintptr(unsafe.Pointer(openText)))
	_, _, _ = procAppendMenuW.Call(menu, mfSeparator, 0, 0)
	_, _, _ = procAppendMenuW.Call(menu, mfString, cmdTrayExit, uintptr(unsafe.Pointer(exitText)))
	_, _, _ = procSetMenuDefaultItem.Call(menu, cmdTrayOpen, 0)

	var pt point
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	_, _, _ = procSetForegroundWindow.Call(hwnd)

	cmd, _, _ := procTrackPopupMenu.Call(
		menu,
		tpmRightButton|tpmBottomAlign|tpmReturnCmd,
		uintptr(pt.x),
		uintptr(pt.y),
		0,
		hwnd,
		0,
	)

	switch cmd {
	case cmdTrayOpen:
		trayMu.Lock()
		fn := trayOnOpen
		trayMu.Unlock()
		if fn != nil {
			go fn()
		}
	case cmdTrayExit:
		trayMu.Lock()
		already := trayExiting
		trayExiting = true
		fn := trayOnExit
		trayMu.Unlock()
		if !already && fn != nil {
			setTrayTip("alece — salvando backup...")
			go fn()
		}
	}
}

func trayWndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	switch message {
	case wmTrayIcon:
		ev := uint32(lParam & 0xFFFF)
		switch ev {
		case wmLButtonDblClk:
			trayMu.Lock()
			fn := trayOnOpen
			trayMu.Unlock()
			if fn != nil {
				go fn()
			}
			return 0
		case wmRButtonUp, wmContextMenu:
			showTrayMenu(hwnd)
			return 0
		}
	case wmDestroy:
		trayMu.Lock()
		if trayNID.hWnd != 0 {
			_, _, _ = procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&trayNID)))
			trayNID.hWnd = 0
		}
		trayMu.Unlock()
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return ret
}

// startSystemTray starts the Windows notification area icon (Steam-style).
// Returns a cleanup function to remove the icon on server shutdown.
func startSystemTray(onOpen, onExit func()) func() {
	trayMu.Lock()
	trayOnOpen = onOpen
	trayOnExit = onExit
	trayExiting = false
	trayMu.Unlock()

	ready := make(chan uintptr, 1)
	done := make(chan struct{})

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(done)

		hInst, _, _ := procGetModuleHandleW.Call(0)
		className, _ := syscall.UTF16PtrFromString("AleceTrayWindowClass")
		wc := wndClassExW{
			cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
			lpfnWndProc:   syscall.NewCallback(trayWndProc),
			hInstance:     hInst,
			lpszClassName: className,
		}
		_, _, _ = procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

		title, _ := syscall.UTF16PtrFromString("alece")
		hwnd, _, _ := procCreateWindowExW.Call(
			0,
			uintptr(unsafe.Pointer(className)),
			uintptr(unsafe.Pointer(title)),
			0, 0, 0, 0, 0, 0, 0, hInst, 0,
		)
		if hwnd == 0 {
			ready <- 0
			return
		}

		icon := loadTrayIcon(hInst)
		var nid notifyIconDataW
		nid.cbSize = uint32(unsafe.Sizeof(nid))
		nid.hWnd = hwnd
		nid.uID = 1
		nid.uFlags = nifMessage | nifIcon | nifTip
		nid.uCallbackMessage = wmTrayIcon
		nid.hIcon = icon
		tip, _ := syscall.UTF16FromString("alece")
		copy(nid.szTip[:len(nid.szTip)-1], tip)

		trayMu.Lock()
		trayNID = nid
		trayMu.Unlock()

		_, _, _ = procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
		ready <- hwnd

		var m msg
		for {
			ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(ret) <= 0 {
				break
			}
			_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
		}
	}()

	hwnd := <-ready
	return func() {
		if hwnd != 0 {
			_, _, _ = procPostMessageW.Call(hwnd, wmDestroy, 0, 0)
			<-done
		}
	}
}

func showInfoDialog(title, msg string) {
	t, _ := syscall.UTF16PtrFromString(title)
	m, _ := syscall.UTF16PtrFromString(msg)
	_, _, _ = user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x40)
}
