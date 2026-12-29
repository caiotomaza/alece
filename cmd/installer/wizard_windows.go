//go:build windows

package main

import (
	"fmt"
	"runtime"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wsOverlappedWindow = 0x00CF0000
	wsThickFrame       = 0x00040000
	wsMaximizeBox      = 0x00010000
	wsVisible          = 0x10000000
	wsChild            = 0x40000000
	wsTabStop          = 0x00010000
	wsExClientEdge     = 0x00000200

	bsPushButton    = 0x00000000
	bsDefPushButton = 0x00000001
	bsAutoCheckBox  = 0x00000003
	esAutoHScroll   = 0x00000080

	bmGetCheck      = 0x00F0
	bmSetCheck      = 0x00F1
	bstChecked      = 1
	wmSetFont       = 0x0030
	wmCommand       = 0x0111
	wmClose         = 0x0010
	wmDestroy       = 0x0002
	wmTimer         = 0x0113
	wmCtlColorStat  = 0x0138
	wmCtlColorBtn   = 0x0135
	colorWindow     = 5
	colorBtnFace    = 15
	transparentMode = 1

	smCxScreen = 0
	smCyScreen = 1

	spiGetNonClientMetrics = 0x0029
	logPixelsY             = 90

	idEditDir     = 101
	idEditBackup  = 102
	idBtnBrowse   = 103
	idChkDesktop  = 104
	idChkStart    = 105
	idChkLaunch   = 106
	idBtnInstall  = 107
	idBtnCancel   = 108
	idLabelStatus = 109
	idBtnOpenNow  = 201
	idTimerCount  = 1
)

var (
	u32                  = windows.NewLazySystemDLL("user32.dll")
	g32                  = windows.NewLazySystemDLL("gdi32.dll")
	k32                  = windows.NewLazySystemDLL("kernel32.dll")
	comdlg32             = windows.NewLazySystemDLL("comdlg32.dll")
	comctl32             = windows.NewLazySystemDLL("comctl32.dll")
	procRegClassExW      = u32.NewProc("RegisterClassExW")
	procCreateWinExW     = u32.NewProc("CreateWindowExW")
	procDestroyWin       = u32.NewProc("DestroyWindow")
	procDefWinProcW      = u32.NewProc("DefWindowProcW")
	procGetMsgW          = u32.NewProc("GetMessageW")
	procTranslateMsg     = u32.NewProc("TranslateMessage")
	procDispatchMsgW     = u32.NewProc("DispatchMessageW")
	procPostQuitMsg      = u32.NewProc("PostQuitMessage")
	procSendMsgW         = u32.NewProc("SendMessageW")
	procGetWindowTextW   = u32.NewProc("GetWindowTextW")
	procSetWindowTextW   = u32.NewProc("SetWindowTextW")
	procEnableWindow     = u32.NewProc("EnableWindow")
	procGetSystemMetrics = u32.NewProc("GetSystemMetrics")
	procGetSysColorBrush = u32.NewProc("GetSysColorBrush")
	procSysParamInfoW    = u32.NewProc("SystemParametersInfoW")
	procLoadIconW        = u32.NewProc("LoadIconW")
	procLoadCursorW      = u32.NewProc("LoadCursorW")
	procGetDC            = u32.NewProc("GetDC")
	procReleaseDC        = u32.NewProc("ReleaseDC")
	procSetTimer         = u32.NewProc("SetTimer")
	procKillTimer        = u32.NewProc("KillTimer")
	procCreateFontIndW   = g32.NewProc("CreateFontIndirectW")
	procDeleteObject     = g32.NewProc("DeleteObject")
	procGetDeviceCaps    = g32.NewProc("GetDeviceCaps")
	procSetBkMode        = g32.NewProc("SetBkMode")
	procGetModHandleW    = k32.NewProc("GetModuleHandleW")
	procGetOpenFileNameW = comdlg32.NewProc("GetOpenFileNameW")
	procInitCommonCtrls  = comctl32.NewProc("InitCommonControlsEx")
)

type initCommonControlsEx struct {
	dwSize uint32
	dwICC  uint32
}

type logFontW struct {
	lfHeight         int32
	lfWidth          int32
	lfEscapement     int32
	lfOrientation    int32
	lfWeight         int32
	lfItalic         byte
	lfUnderline      byte
	lfStrikeOut      byte
	lfCharSet        byte
	lfOutPrecision   byte
	lfClipPrecision  byte
	lfQuality        byte
	lfPitchAndFamily byte
	lfFaceName       [32]uint16
}

type nonClientMetricsW struct {
	cbSize             uint32
	iBorderWidth       int32
	iScrollWidth       int32
	iScrollHeight      int32
	iCaptionWidth      int32
	iCaptionHeight     int32
	lfCaptionFont      logFontW
	iSmCaptionWidth    int32
	iSmCaptionHeight   int32
	lfSmCaptionFont    logFontW
	iMenuWidth         int32
	iMenuHeight        int32
	lfMenuFont         logFontW
	lfStatusFont       logFontW
	lfMessageFont      logFontW
	iPaddedBorderWidth int32
}

type wizardConfig struct {
	InstallDir    string
	RestoreBackup string
	CreateDesktop bool
	CreateStart   bool
	LaunchAfter   bool
	Confirmed     bool
}

type wizWndClassExW struct {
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

type wizMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	ptX     int32
	ptY     int32
}

type wizardState struct {
	hwnd       uintptr
	editDir    uintptr
	editBackup uintptr
	chkDesktop uintptr
	chkStart   uintptr
	chkLaunch  uintptr
	btnInstall uintptr
	btnCancel  uintptr
	lblStatus  uintptr
	bgBrush    uintptr
	cfg        wizardConfig
}

var activeWizard *wizardState

func initSystemUI() (dpiScale float64, bodyFont, titleFont uintptr, bgBrush uintptr) {
	icc := initCommonControlsEx{
		dwSize: uint32(unsafe.Sizeof(initCommonControlsEx{})),
		dwICC:  0x00004000, // ICC_STANDARD_CLASSES
	}
	_, _, _ = procInitCommonCtrls.Call(uintptr(unsafe.Pointer(&icc)))

	dc, _, _ := procGetDC.Call(0)
	dpi := 96
	if dc != 0 {
		if d, _, _ := procGetDeviceCaps.Call(dc, logPixelsY); d > 0 {
			dpi = int(d)
		}
		_, _, _ = procReleaseDC.Call(0, dc)
	}
	dpiScale = float64(dpi) / 96.0
	if dpiScale < 1.0 {
		dpiScale = 1.0
	}

	var ncm nonClientMetricsW
	ncm.cbSize = uint32(unsafe.Sizeof(ncm))
	ok, _, _ := procSysParamInfoW.Call(spiGetNonClientMetrics, uintptr(ncm.cbSize), uintptr(unsafe.Pointer(&ncm)), 0)
	if ok != 0 {
		lf := ncm.lfMessageFont
		bodyFont, _, _ = procCreateFontIndW.Call(uintptr(unsafe.Pointer(&lf)))
		tlf := lf
		if tlf.lfHeight < 0 {
			tlf.lfHeight = int32(float64(tlf.lfHeight) * 1.45)
		} else if tlf.lfHeight > 0 {
			tlf.lfHeight = int32(float64(tlf.lfHeight) * 1.45)
		} else {
			tlf.lfHeight = -int32(18 * dpiScale)
		}
		tlf.lfWeight = 600
		titleFont, _, _ = procCreateFontIndW.Call(uintptr(unsafe.Pointer(&tlf)))
	}

	bgBrush, _, _ = procGetSysColorBrush.Call(colorBtnFace)
	return dpiScale, bodyFont, titleFont, bgBrush
}

func getWinText(hwnd uintptr) string {
	buf := make([]uint16, 1024)
	n, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf[:n])
}

func setWinText(hwnd uintptr, text string) {
	p, _ := syscall.UTF16PtrFromString(text)
	_, _, _ = procSetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(p)))
}

func isChecked(hwnd uintptr) bool {
	r, _, _ := procSendMsgW.Call(hwnd, bmGetCheck, 0, 0)
	return r == bstChecked
}

func wizardWndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	switch message {
	case wmCtlColorStat, wmCtlColorBtn:
		_, _, _ = procSetBkMode.Call(wParam, transparentMode)
		if activeWizard != nil && activeWizard.bgBrush != 0 {
			return activeWizard.bgBrush
		}
		return colorBtnFace + 1
	case wmCommand:
		id := uint16(wParam & 0xFFFF)
		switch id {
		case idBtnBrowse:
			if picked, ok := pickBackupZipDialog(hwnd); ok && picked != "" {
				setWinText(activeWizard.editBackup, picked)
			}
			return 0
		case idBtnInstall:
			dir := strings.TrimSpace(getWinText(activeWizard.editDir))
			if dir == "" {
				messageBox("Instalação do alece", "Informe a pasta de destino para a instalação.", 0x30)
				return 0
			}
			activeWizard.cfg.InstallDir = dir
			activeWizard.cfg.RestoreBackup = strings.TrimSpace(getWinText(activeWizard.editBackup))
			activeWizard.cfg.CreateDesktop = isChecked(activeWizard.chkDesktop)
			activeWizard.cfg.CreateStart = isChecked(activeWizard.chkStart)
			activeWizard.cfg.LaunchAfter = isChecked(activeWizard.chkLaunch)
			activeWizard.cfg.Confirmed = true
			setWinText(activeWizard.lblStatus, "Instalando o alece, aguarde...")
			_, _, _ = procEnableWindow.Call(activeWizard.btnInstall, 0)
			_, _, _ = procEnableWindow.Call(activeWizard.btnCancel, 0)
			_, _, _ = procDestroyWin.Call(hwnd)
			return 0
		case idBtnCancel:
			activeWizard.cfg.Confirmed = false
			_, _, _ = procDestroyWin.Call(hwnd)
			return 0
		}
	case wmClose:
		activeWizard.cfg.Confirmed = false
		_, _, _ = procDestroyWin.Call(hwnd)
		return 0
	case wmDestroy:
		_, _, _ = procPostQuitMsg.Call(0)
		return 0
	}
	ret, _, _ := procDefWinProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return ret
}

func runInstallWizard(defaultDir, prefilledBackup string) wizardConfig {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	scale, bodyFont, titleFont, bgBrush := initSystemUI()
	if bodyFont != 0 {
		defer procDeleteObject.Call(bodyFont)
	}
	if titleFont != 0 {
		defer procDeleteObject.Call(titleFont)
	}
	px := func(v int) int { return int(float64(v) * scale) }

	state := &wizardState{
		bgBrush: bgBrush,
		cfg: wizardConfig{
			InstallDir:    defaultDir,
			RestoreBackup: prefilledBackup,
			CreateDesktop: true,
			CreateStart:   true,
			LaunchAfter:   true,
		},
	}
	activeWizard = state

	hInst, _, _ := procGetModHandleW.Call(0)
	hIcon, _, _ := procLoadIconW.Call(hInst, 1)
	hCursor, _, _ := procLoadCursorW.Call(0, 32512) // IDC_ARROW
	className, _ := syscall.UTF16PtrFromString("AleceSetupWizardClass")

	wc := wizWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wizWndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(wizardWndProc),
		hInstance:     hInst,
		hIcon:         hIcon,
		hIconSm:       hIcon,
		hCursor:       hCursor,
		hbrBackground: colorBtnFace + 1,
		lpszClassName: className,
	}
	_, _, _ = procRegClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	winW, winH := px(560), px(420)
	scrW, _, _ := procGetSystemMetrics.Call(smCxScreen)
	scrH, _, _ := procGetSystemMetrics.Call(smCyScreen)
	posX := (int(scrW) - winW) / 2
	posY := (int(scrH) - winH) / 2

	title, _ := syscall.UTF16PtrFromString("Instalação do alece")
	style := uint32(wsOverlappedWindow &^ wsThickFrame &^ wsMaximizeBox)
	hwnd, _, _ := procCreateWinExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		uintptr(style|wsVisible),
		uintptr(posX), uintptr(posY), uintptr(winW), uintptr(winH),
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return state.cfg
	}
	state.hwnd = hwnd

	addCtrl := func(exStyle uint32, cls, text string, st uint32, x, y, w, h int, id uintptr, font uintptr) uintptr {
		cPtr, _ := syscall.UTF16PtrFromString(cls)
		tPtr, _ := syscall.UTF16PtrFromString(text)
		ch, _, _ := procCreateWinExW.Call(
			uintptr(exStyle),
			uintptr(unsafe.Pointer(cPtr)),
			uintptr(unsafe.Pointer(tPtr)),
			uintptr(st),
			uintptr(px(x)), uintptr(px(y)), uintptr(px(w)), uintptr(px(h)),
			hwnd, id, hInst, 0,
		)
		if font != 0 {
			_, _, _ = procSendMsgW.Call(ch, wmSetFont, font, 1)
		}
		return ch
	}

	addCtrl(0, "STATIC", "Instalação do alece", wsChild|wsVisible, 24, 18, 500, 30, 0, titleFont)
	addCtrl(0, "STATIC", "Os arquivos do programa, banco de dados, backups e logs ficarão organizados na pasta abaixo:", wsChild|wsVisible, 24, 52, 500, 42, 0, bodyFont)

	addCtrl(0, "STATIC", "Pasta de instalação:", wsChild|wsVisible, 24, 102, 500, 22, 0, bodyFont)
	state.editDir = addCtrl(wsExClientEdge, "EDIT", defaultDir, wsChild|wsVisible|wsTabStop|esAutoHScroll, 24, 126, 496, 26, idEditDir, bodyFont)

	addCtrl(0, "STATIC", "Restaurar backup existente (.zip) — opcional:", wsChild|wsVisible, 24, 166, 500, 22, 0, bodyFont)
	state.editBackup = addCtrl(wsExClientEdge, "EDIT", prefilledBackup, wsChild|wsVisible|wsTabStop|esAutoHScroll, 24, 190, 390, 26, idEditBackup, bodyFont)
	addCtrl(0, "BUTTON", "Procurar...", wsChild|wsVisible|wsTabStop|bsPushButton, 424, 189, 96, 28, idBtnBrowse, bodyFont)

	state.chkDesktop = addCtrl(0, "BUTTON", "Criar atalho na Área de Trabalho", wsChild|wsVisible|wsTabStop|bsAutoCheckBox, 24, 232, 340, 24, idChkDesktop, bodyFont)
	state.chkStart = addCtrl(0, "BUTTON", "Criar atalho no Menu Iniciar", wsChild|wsVisible|wsTabStop|bsAutoCheckBox, 24, 260, 340, 24, idChkStart, bodyFont)
	state.chkLaunch = addCtrl(0, "BUTTON", "Abrir o alece ao concluir a instalação", wsChild|wsVisible|wsTabStop|bsAutoCheckBox, 24, 288, 340, 24, idChkLaunch, bodyFont)
	_, _, _ = procSendMsgW.Call(state.chkDesktop, bmSetCheck, bstChecked, 0)
	_, _, _ = procSendMsgW.Call(state.chkStart, bmSetCheck, bstChecked, 0)
	_, _, _ = procSendMsgW.Call(state.chkLaunch, bmSetCheck, bstChecked, 0)

	state.lblStatus = addCtrl(0, "STATIC", "", wsChild|wsVisible, 24, 336, 280, 22, idLabelStatus, bodyFont)
	state.btnInstall = addCtrl(0, "BUTTON", "Instalar", wsChild|wsVisible|wsTabStop|bsDefPushButton, 316, 330, 96, 32, idBtnInstall, bodyFont)
	state.btnCancel = addCtrl(0, "BUTTON", "Cancelar", wsChild|wsVisible|wsTabStop|bsPushButton, 424, 330, 96, 32, idBtnCancel, bodyFont)

	var m wizMsg
	for {
		ret, _, _ := procGetMsgW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		_, _, _ = procTranslateMsg.Call(uintptr(unsafe.Pointer(&m)))
		_, _, _ = procDispatchMsgW.Call(uintptr(unsafe.Pointer(&m)))
	}
	return state.cfg
}

type countdownState struct {
	hwnd       uintptr
	lblBody    uintptr
	bgBrush    uintptr
	remaining  int
	installDir string
}

var activeCountdown *countdownState

func countdownWndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	switch message {
	case wmCtlColorStat, wmCtlColorBtn:
		_, _, _ = procSetBkMode.Call(wParam, transparentMode)
		if activeCountdown != nil && activeCountdown.bgBrush != 0 {
			return activeCountdown.bgBrush
		}
		return colorBtnFace + 1
	case wmTimer:
		if activeCountdown == nil {
			return 0
		}
		activeCountdown.remaining--
		if activeCountdown.remaining <= 0 {
			_, _, _ = procKillTimer.Call(hwnd, idTimerCount)
			_, _, _ = procDestroyWin.Call(hwnd)
			return 0
		}
		setWinText(activeCountdown.lblBody, fmt.Sprintf(
			"O alece foi instalado com sucesso em:\n%s\n\nO ícone do alece ficará na bandeja do sistema (ao lado do relógio) com as opções Abrir e Sair.\n\nO alece será aberto em %d segundos...",
			activeCountdown.installDir,
			activeCountdown.remaining,
		))
		return 0
	case wmCommand:
		if uint16(wParam&0xFFFF) == idBtnOpenNow {
			_, _, _ = procKillTimer.Call(hwnd, idTimerCount)
			_, _, _ = procDestroyWin.Call(hwnd)
			return 0
		}
	case wmClose:
		_, _, _ = procKillTimer.Call(hwnd, idTimerCount)
		_, _, _ = procDestroyWin.Call(hwnd)
		return 0
	case wmDestroy:
		_, _, _ = procPostQuitMsg.Call(0)
		return 0
	}
	ret, _, _ := procDefWinProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return ret
}

// runCountdownPopup displays a native Windows completion dialog using the system font/theme
// that counts down from `seconds` before opening alece automatically.
func runCountdownPopup(installDir string, seconds int) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	scale, bodyFont, titleFont, bgBrush := initSystemUI()
	if bodyFont != 0 {
		defer procDeleteObject.Call(bodyFont)
	}
	if titleFont != 0 {
		defer procDeleteObject.Call(titleFont)
	}
	px := func(v int) int { return int(float64(v) * scale) }

	st := &countdownState{
		bgBrush:    bgBrush,
		remaining:  seconds,
		installDir: installDir,
	}
	activeCountdown = st

	hInst, _, _ := procGetModHandleW.Call(0)
	hIcon, _, _ := procLoadIconW.Call(hInst, 1)
	hCursor, _, _ := procLoadCursorW.Call(0, 32512)
	className, _ := syscall.UTF16PtrFromString("AleceSetupDoneClass")

	wc := wizWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wizWndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(countdownWndProc),
		hInstance:     hInst,
		hIcon:         hIcon,
		hIconSm:       hIcon,
		hCursor:       hCursor,
		hbrBackground: colorBtnFace + 1,
		lpszClassName: className,
	}
	_, _, _ = procRegClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	winW, winH := px(480), px(270)
	scrW, _, _ := procGetSystemMetrics.Call(smCxScreen)
	scrH, _, _ := procGetSystemMetrics.Call(smCyScreen)
	posX := (int(scrW) - winW) / 2
	posY := (int(scrH) - winH) / 2

	title, _ := syscall.UTF16PtrFromString("Instalação do alece")
	style := uint32(wsOverlappedWindow &^ wsThickFrame &^ wsMaximizeBox)
	hwnd, _, _ := procCreateWinExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		uintptr(style|wsVisible),
		uintptr(posX), uintptr(posY), uintptr(winW), uintptr(winH),
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return
	}
	st.hwnd = hwnd

	addCtrl := func(cls, text string, stFlags uint32, x, y, w, h int, id uintptr, font uintptr) uintptr {
		cPtr, _ := syscall.UTF16PtrFromString(cls)
		tPtr, _ := syscall.UTF16PtrFromString(text)
		ch, _, _ := procCreateWinExW.Call(
			0,
			uintptr(unsafe.Pointer(cPtr)),
			uintptr(unsafe.Pointer(tPtr)),
			uintptr(stFlags),
			uintptr(px(x)), uintptr(px(y)), uintptr(px(w)), uintptr(px(h)),
			hwnd, id, hInst, 0,
		)
		if font != 0 {
			_, _, _ = procSendMsgW.Call(ch, wmSetFont, font, 1)
		}
		return ch
	}

	addCtrl("STATIC", "Instalação concluída com sucesso!", wsChild|wsVisible, 24, 18, 420, 30, 0, titleFont)
	st.lblBody = addCtrl(
		"STATIC",
		fmt.Sprintf(
			"O alece foi instalado com sucesso em:\n%s\n\nO ícone do alece ficará na bandeja do sistema (ao lado do relógio) com as opções Abrir e Sair.\n\nO alece será aberto em %d segundos...",
			installDir,
			seconds,
		),
		wsChild|wsVisible,
		24, 56, 420, 118, 0, bodyFont,
	)
	addCtrl("BUTTON", "Abrir agora", wsChild|wsVisible|wsTabStop|bsDefPushButton, 336, 186, 108, 32, idBtnOpenNow, bodyFont)

	_, _, _ = procSetTimer.Call(hwnd, idTimerCount, 1000, 0)

	var m wizMsg
	for {
		ret, _, _ := procGetMsgW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		_, _, _ = procTranslateMsg.Call(uintptr(unsafe.Pointer(&m)))
		_, _, _ = procDispatchMsgW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

type openFileNameW struct {
	lStructSize       uint32
	hwndOwner         uintptr
	hInstance         uintptr
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
	pvReserved        unsafe.Pointer
	dwReserved        uint32
	flagsEx           uint32
}

// pickBackupZipDialog uses utf16.Encode directly so embedded NUL separators in lpstrFilter work properly.
func pickBackupZipDialog(owner uintptr) (string, bool) {
	fileBuf := make([]uint16, 4096)
	filter := utf16.Encode([]rune("Backup alece (*.zip)\x00*.zip\x00Todos os arquivos (*.*)\x00*.*\x00\x00"))
	title, _ := syscall.UTF16PtrFromString("Selecione o arquivo de backup do alece (.zip)")
	ofn := openFileNameW{
		lStructSize: uint32(unsafe.Sizeof(openFileNameW{})),
		hwndOwner:   owner,
		lpstrFilter: &filter[0],
		lpstrFile:   &fileBuf[0],
		nMaxFile:    uint32(len(fileBuf)),
		lpstrTitle:  title,
		flags:       0x00001000 | 0x00000800 | 0x00000008, // OFN_FILEMUSTEXIST | OFN_PATHMUSTEXIST | OFN_NOCHANGEDIR
	}
	ret, _, _ := procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if ret == 0 {
		return "", false
	}
	return syscall.UTF16ToString(fileBuf), true
}

const (
	idBtnMaintUpdate    = 301
	idBtnMaintRepair    = 302
	idBtnMaintUninstall = 303
	idBtnMaintCancel    = 304
)

type maintState struct {
	hwnd    uintptr
	bgBrush uintptr
	choice  string
}

var activeMaint *maintState

func maintWndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	switch message {
	case wmCtlColorStat, wmCtlColorBtn:
		_, _, _ = procSetBkMode.Call(wParam, transparentMode)
		if activeMaint != nil && activeMaint.bgBrush != 0 {
			return activeMaint.bgBrush
		}
		return colorBtnFace + 1
	case wmCommand:
		switch uint16(wParam & 0xFFFF) {
		case idBtnMaintUpdate:
			activeMaint.choice = "update"
			_, _, _ = procDestroyWin.Call(hwnd)
			return 0
		case idBtnMaintRepair:
			activeMaint.choice = "repair"
			_, _, _ = procDestroyWin.Call(hwnd)
			return 0
		case idBtnMaintUninstall:
			activeMaint.choice = "uninstall"
			_, _, _ = procDestroyWin.Call(hwnd)
			return 0
		case idBtnMaintCancel:
			activeMaint.choice = ""
			_, _, _ = procDestroyWin.Call(hwnd)
			return 0
		}
	case wmClose:
		activeMaint.choice = ""
		_, _, _ = procDestroyWin.Call(hwnd)
		return 0
	case wmDestroy:
		_, _, _ = procPostQuitMsg.Call(0)
		return 0
	}
	ret, _, _ := procDefWinProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return ret
}

// runMaintenanceWizard shows native Windows options (Atualizar / Reparar / Desinstalar)
// when an existing installation of alece is detected.
func runMaintenanceWizard(installDir, installedVer, newVer string) string {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	scale, bodyFont, titleFont, bgBrush := initSystemUI()
	if bodyFont != 0 {
		defer procDeleteObject.Call(bodyFont)
	}
	if titleFont != 0 {
		defer procDeleteObject.Call(titleFont)
	}
	px := func(v int) int { return int(float64(v) * scale) }

	st := &maintState{bgBrush: bgBrush}
	activeMaint = st

	hInst, _, _ := procGetModHandleW.Call(0)
	hIcon, _, _ := procLoadIconW.Call(hInst, 1)
	hCursor, _, _ := procLoadCursorW.Call(0, 32512)
	className, _ := syscall.UTF16PtrFromString("AleceSetupMaintClass")

	wc := wizWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wizWndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(maintWndProc),
		hInstance:     hInst,
		hIcon:         hIcon,
		hIconSm:       hIcon,
		hCursor:       hCursor,
		hbrBackground: colorBtnFace + 1,
		lpszClassName: className,
	}
	_, _, _ = procRegClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	winW, winH := px(520), px(340)
	scrW, _, _ := procGetSystemMetrics.Call(smCxScreen)
	scrH, _, _ := procGetSystemMetrics.Call(smCyScreen)
	posX := (int(scrW) - winW) / 2
	posY := (int(scrH) - winH) / 2

	title, _ := syscall.UTF16PtrFromString("Manutenção do alece")
	style := uint32(wsOverlappedWindow &^ wsThickFrame &^ wsMaximizeBox)
	hwnd, _, _ := procCreateWinExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		uintptr(style|wsVisible),
		uintptr(posX), uintptr(posY), uintptr(winW), uintptr(winH),
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return ""
	}
	st.hwnd = hwnd

	addCtrl := func(cls, text string, stFlags uint32, x, y, w, h int, id uintptr, font uintptr) uintptr {
		cPtr, _ := syscall.UTF16PtrFromString(cls)
		tPtr, _ := syscall.UTF16PtrFromString(text)
		ch, _, _ := procCreateWinExW.Call(
			0,
			uintptr(unsafe.Pointer(cPtr)),
			uintptr(unsafe.Pointer(tPtr)),
			uintptr(stFlags),
			uintptr(px(x)), uintptr(px(y)), uintptr(px(w)), uintptr(px(h)),
			hwnd, id, hInst, 0,
		)
		if font != 0 {
			_, _, _ = procSendMsgW.Call(ch, wmSetFont, font, 1)
		}
		return ch
	}

	addCtrl("STATIC", "O alece já está instalado", wsChild|wsVisible, 24, 18, 460, 30, 0, titleFont)
	addCtrl(
		"STATIC",
		fmt.Sprintf("Pasta detectada: %s\nVersão instalada: v%s  |  Versão do instalador: v%s\n\nEscolha o que deseja fazer:", installDir, installedVer, newVer),
		wsChild|wsVisible,
		24, 54, 460, 68, 0, bodyFont,
	)

	updateLabel := fmt.Sprintf("Atualizar alece (v%s → v%s) — cria backup automático", installedVer, newVer)
	addCtrl("BUTTON", updateLabel, wsChild|wsVisible|wsTabStop|bsDefPushButton, 24, 132, 456, 36, idBtnMaintUpdate, bodyFont)
	addCtrl("BUTTON", "Reparar instalação — mantém backups e reinstala arquivos", wsChild|wsVisible|wsTabStop|bsPushButton, 24, 176, 456, 36, idBtnMaintRepair, bodyFont)
	addCtrl("BUTTON", "Desinstalar alece — preserva os dados por padrão", wsChild|wsVisible|wsTabStop|bsPushButton, 24, 220, 456, 36, idBtnMaintUninstall, bodyFont)
	addCtrl("BUTTON", "Cancelar", wsChild|wsVisible|wsTabStop|bsPushButton, 376, 266, 104, 30, idBtnMaintCancel, bodyFont)

	var m wizMsg
	for {
		ret, _, _ := procGetMsgW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		_, _, _ = procTranslateMsg.Call(uintptr(unsafe.Pointer(&m)))
		_, _, _ = procDispatchMsgW.Call(uintptr(unsafe.Pointer(&m)))
	}
	return st.choice
}
