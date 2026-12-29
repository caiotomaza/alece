//go:build windows

package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"unsafe"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

type windowState struct {
	X          int  `json:"x"`
	Y          int  `json:"y"`
	Width      int  `json:"width"`
	Height     int  `json:"height"`
	Maximized  bool `json:"maximized"`
	Fullscreen bool `json:"fullscreen"`
}

type winPoint struct {
	X int32
	Y int32
}

type winRect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

type windowPlacement struct {
	Length           uint32
	Flags            uint32
	ShowCmd          uint32
	PtMinPosition    winPoint
	PtMaxPosition    winPoint
	RcNormalPosition winRect
}

type monitorInfo struct {
	CbSize    uint32
	RcMonitor winRect
	RcWork    winRect
	DwFlags   uint32
}

var (
	procGetWindowPlacement = user32.NewProc("GetWindowPlacement")
	procSetWindowPlacement = user32.NewProc("SetWindowPlacement")
	procMonitorFromRect    = user32.NewProc("MonitorFromRect")
	procMonitorFromWindow  = user32.NewProc("MonitorFromWindow")
	procGetMonitorInfoW    = user32.NewProc("GetMonitorInfoW")
)

const (
	swShowNormal            = 1
	swShowMinimized         = 2
	swShowMaximized         = 3
	wpfRestoreToMaximized   = 0x0002
	monitorDefaultToNull    = 0
	monitorDefaultToNearest = 2
	minSavedWindowWidth     = 960
	minSavedWindowHeight    = 620
	maxSavedWindowWidth     = 7680
	maxSavedWindowHeight    = 4320
)

func windowStatePath(rootDir string) string {
	return filepath.Join(rootDir, "config", "window_state.json")
}

func loadWindowState(rootDir string) (windowState, bool) {
	raw, err := os.ReadFile(windowStatePath(rootDir))
	if err != nil {
		return windowState{}, false
	}
	var st windowState
	if err := json.Unmarshal(raw, &st); err != nil {
		return windowState{}, false
	}
	if st.Width < minSavedWindowWidth || st.Height < minSavedWindowHeight {
		return windowState{}, false
	}
	if st.Width > maxSavedWindowWidth || st.Height > maxSavedWindowHeight {
		return windowState{}, false
	}
	return st, true
}

func saveWindowStateFile(rootDir string, st windowState) {
	if st.Width < minSavedWindowWidth {
		st.Width = 1280
	}
	if st.Height < minSavedWindowHeight {
		st.Height = 820
	}
	p := windowStatePath(rootDir)
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		slog.Warn("não foi possível criar diretório de configuração para estado da janela", "error", err)
		return
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return
	}
	if err := os.WriteFile(p, data, 0600); err != nil {
		slog.Warn("não foi possível salvar estado da janela", "error", err)
	}
}

func captureAndSaveWindowState(ctx context.Context, rootDir string) {
	fullscreen := wailsruntime.WindowIsFullscreen(ctx)
	hwnd := findMainWindowHWND("ALECE")
	if hwnd == 0 {
		x, y := wailsruntime.WindowGetPosition(ctx)
		w, h := wailsruntime.WindowGetSize(ctx)
		saveWindowStateFile(rootDir, windowState{
			X:          x,
			Y:          y,
			Width:      w,
			Height:     h,
			Maximized:  wailsruntime.WindowIsMaximised(ctx),
			Fullscreen: fullscreen,
		})
		return
	}

	var wp windowPlacement
	wp.Length = uint32(unsafe.Sizeof(wp))
	ok, _, _ := procGetWindowPlacement.Call(hwnd, uintptr(unsafe.Pointer(&wp)))
	if ok == 0 {
		return
	}

	maximized := wp.ShowCmd == swShowMaximized || (wp.ShowCmd == swShowMinimized && (wp.Flags&wpfRestoreToMaximized) != 0)
	rc := wp.RcNormalPosition
	width := int(rc.Right - rc.Left)
	height := int(rc.Bottom - rc.Top)
	if width < minSavedWindowWidth {
		width = 1280
	}
	if height < minSavedWindowHeight {
		height = 820
	}

	// Se a janela estiver maximizada/fullscreen em outro monitor diferente de RcNormalPosition,
	// ajusta a posição normal para o monitor atual para reabrir exatamente na mesma tela.
	curMon, _, _ := procMonitorFromWindow.Call(hwnd, monitorDefaultToNearest)
	rcMon, _, _ := procMonitorFromRect.Call(uintptr(unsafe.Pointer(&rc)), monitorDefaultToNull)
	if curMon != 0 && curMon != rcMon {
		var mi monitorInfo
		mi.CbSize = uint32(unsafe.Sizeof(mi))
		if got, _, _ := procGetMonitorInfoW.Call(curMon, uintptr(unsafe.Pointer(&mi))); got != 0 {
			workW := int(mi.RcWork.Right - mi.RcWork.Left)
			workH := int(mi.RcWork.Bottom - mi.RcWork.Top)
			if width > workW && workW >= minSavedWindowWidth {
				width = workW
			}
			if height > workH && workH >= minSavedWindowHeight {
				height = workH
			}
			left := int(mi.RcWork.Left) + (workW-width)/2
			top := int(mi.RcWork.Top) + (workH-height)/2
			rc = winRect{
				Left:   int32(left),
				Top:    int32(top),
				Right:  int32(left + width),
				Bottom: int32(top + height),
			}
		}
	}

	saveWindowStateFile(rootDir, windowState{
		X:          int(rc.Left),
		Y:          int(rc.Top),
		Width:      width,
		Height:     height,
		Maximized:  maximized,
		Fullscreen: fullscreen,
	})
}

func restoreWindowState(ctx context.Context, rootDir string) {
	st, ok := loadWindowState(rootDir)
	if !ok {
		return
	}

	hwnd := findMainWindowHWND("ALECE")
	if hwnd == 0 {
		wailsruntime.WindowSetSize(ctx, st.Width, st.Height)
		wailsruntime.WindowSetPosition(ctx, st.X, st.Y)
		if st.Fullscreen {
			wailsruntime.WindowFullscreen(ctx)
		} else if st.Maximized {
			wailsruntime.WindowMaximise(ctx)
		}
		return
	}

	rc := winRect{
		Left:   int32(st.X),
		Top:    int32(st.Y),
		Right:  int32(st.X + st.Width),
		Bottom: int32(st.Y + st.Height),
	}

	// Valida se o monitor salvo ainda está conectado para evitar janela fora da tela.
	mon, _, _ := procMonitorFromRect.Call(uintptr(unsafe.Pointer(&rc)), monitorDefaultToNull)
	if mon == 0 {
		if st.Fullscreen {
			wailsruntime.WindowFullscreen(ctx)
		} else if st.Maximized {
			wailsruntime.WindowMaximise(ctx)
		}
		return
	}

	var mi monitorInfo
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	if got, _, _ := procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); got != 0 {
		workW := mi.RcWork.Right - mi.RcWork.Left
		workH := mi.RcWork.Bottom - mi.RcWork.Top

		// Verifica interseção útil (ao menos 120×40 px dentro da área visível do monitor).
		interLeft := max(rc.Left, mi.RcWork.Left)
		interTop := max(rc.Top, mi.RcWork.Top)
		interRight := min(rc.Right, mi.RcWork.Right)
		interBottom := min(rc.Bottom, mi.RcWork.Bottom)
		if interRight-interLeft < 120 || interBottom-interTop < 40 {
			if st.Fullscreen {
				wailsruntime.WindowFullscreen(ctx)
			} else if st.Maximized {
				wailsruntime.WindowMaximise(ctx)
			}
			return
		}

		// Garante que tamanho e posição caibam na área útil do monitor atual.
		w := rc.Right - rc.Left
		h := rc.Bottom - rc.Top
		if workW >= minSavedWindowWidth && w > workW {
			w = workW
		}
		if workH >= minSavedWindowHeight && h > workH {
			h = workH
		}
		if rc.Left < mi.RcWork.Left {
			rc.Left = mi.RcWork.Left
		}
		if rc.Left+w > mi.RcWork.Right {
			rc.Left = max(mi.RcWork.Left, mi.RcWork.Right-w)
		}
		if rc.Top < mi.RcWork.Top {
			rc.Top = mi.RcWork.Top
		}
		if rc.Top+h > mi.RcWork.Bottom {
			rc.Top = max(mi.RcWork.Top, mi.RcWork.Bottom-h)
		}
		rc.Right = rc.Left + w
		rc.Bottom = rc.Top + h
	}

	var wp windowPlacement
	wp.Length = uint32(unsafe.Sizeof(wp))
	wp.RcNormalPosition = rc
	if st.Fullscreen {
		wp.ShowCmd = swShowNormal
		_, _, _ = procSetWindowPlacement.Call(hwnd, uintptr(unsafe.Pointer(&wp)))
		wailsruntime.WindowFullscreen(ctx)
		return
	}
	if st.Maximized {
		wp.ShowCmd = swShowMaximized
	} else {
		wp.ShowCmd = swShowNormal
	}
	_, _, _ = procSetWindowPlacement.Call(hwnd, uintptr(unsafe.Pointer(&wp)))
}
