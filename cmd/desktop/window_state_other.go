//go:build !windows

package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"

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

const (
	minSavedWindowWidth  = 960
	minSavedWindowHeight = 620
	maxSavedWindowWidth  = 7680
	maxSavedWindowHeight = 4320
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

func captureAndSaveWindowState(ctx context.Context, rootDir string) {
	maximized := wailsruntime.WindowIsMaximised(ctx)
	fullscreen := wailsruntime.WindowIsFullscreen(ctx)
	prev, hasPrev := loadWindowState(rootDir)

	var st windowState
	if (maximized || fullscreen) && hasPrev {
		st = prev
		st.Maximized = maximized
		st.Fullscreen = fullscreen
	} else {
		x, y := wailsruntime.WindowGetPosition(ctx)
		w, h := wailsruntime.WindowGetSize(ctx)
		if w < minSavedWindowWidth || w > maxSavedWindowWidth {
			w = 1280
		}
		if h < minSavedWindowHeight || h > maxSavedWindowHeight {
			h = 820
		}
		st = windowState{
			X:          x,
			Y:          y,
			Width:      w,
			Height:     h,
			Maximized:  maximized,
			Fullscreen: fullscreen,
		}
	}
	p := windowStatePath(rootDir)
	_ = os.MkdirAll(filepath.Dir(p), 0700)
	if data, err := json.MarshalIndent(st, "", "  "); err == nil {
		_ = os.WriteFile(p, data, 0600)
	}
}

func restoreWindowState(ctx context.Context, rootDir string) {
	st, ok := loadWindowState(rootDir)
	if !ok {
		return
	}
	validPos := true
	if screens, err := wailsruntime.ScreenGetAll(ctx); err == nil && len(screens) > 0 {
		validPos = false
		for _, sc := range screens {
			w := sc.Size.Width
			h := sc.Size.Height
			if w <= 0 || h <= 0 {
				continue
			}
			if st.X >= -w && st.X < w*len(screens) && st.Y >= -h && st.Y < h*len(screens) {
				if st.Width > w && w >= minSavedWindowWidth {
					st.Width = w
				}
				if st.Height > h && h >= minSavedWindowHeight {
					st.Height = h
				}
				validPos = true
				break
			}
		}
	}
	wailsruntime.WindowSetSize(ctx, st.Width, st.Height)
	if validPos {
		wailsruntime.WindowSetPosition(ctx, st.X, st.Y)
	}
	if st.Fullscreen {
		wailsruntime.WindowFullscreen(ctx)
	} else if st.Maximized {
		wailsruntime.WindowMaximise(ctx)
	}
}
