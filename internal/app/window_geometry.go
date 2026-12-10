package app

import (
	"log"
	"sync"
	"time"

	"wreckscope/internal/settings"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// ApplyWindowPlacement fills WebviewWindowOptions from saved bounds.
// Must be used at NewWithOptions time — SetPosition/SetSize before Run can no-op or deadlock.
//
//wails:ignore
func ApplyWindowPlacement(opts *application.WebviewWindowOptions, wails *application.App, saved settings.WindowBounds, hadSaved bool) {
	if opts == nil {
		return
	}
	b := settings.NormalizeWindowBounds(saved)
	opts.Width = b.Width
	opts.Height = b.Height
	opts.MinWidth = settings.WindowMinWidth
	opts.MinHeight = settings.WindowMinHeight
	if !hadSaved {
		opts.InitialPosition = application.WindowCentered
		return
	}
	b = settings.ClampWindowToScreens(b, screenWorkAreas(wails))
	opts.Width = b.Width
	opts.Height = b.Height
	opts.X = b.X
	opts.Y = b.Y
	opts.InitialPosition = application.WindowXY
	if b.Maximised {
		opts.StartState = application.WindowStateMaximised
	}
}

func screenWorkAreas(wails *application.App) []settings.ScreenWorkArea {
	if wails == nil || wails.Screen == nil {
		return nil
	}
	screens := wails.Screen.GetAll()
	out := make([]settings.ScreenWorkArea, 0, len(screens))
	for _, s := range screens {
		if s == nil {
			continue
		}
		w := s.WorkArea
		if w.Width <= 0 || w.Height <= 0 {
			w = s.Bounds
		}
		if w.Width <= 0 || w.Height <= 0 {
			continue
		}
		out = append(out, settings.ScreenWorkArea{X: w.X, Y: w.Y, Width: w.Width, Height: w.Height})
	}
	return out
}

func (a *App) wireWindowGeometry(win *application.WebviewWindow) {
	if win == nil {
		return
	}
	var (
		mu    sync.Mutex
		timer *time.Timer
	)
	// Never call IsMinimised/IsMaximised (InvokeSync) inside the event callback —
	// that deadlocks when the callback already runs on the UI thread.
	schedule := func() {
		mu.Lock()
		defer mu.Unlock()
		if timer != nil {
			timer.Stop()
		}
		timer = time.AfterFunc(400*time.Millisecond, func() {
			a.captureWindowBounds(win)
		})
	}

	win.OnWindowEvent(events.Common.WindowDidMove, func(_ *application.WindowEvent) {
		schedule()
	})
	win.OnWindowEvent(events.Common.WindowDidResize, func(_ *application.WindowEvent) {
		schedule()
	})
	win.OnWindowEvent(events.Common.WindowMaximise, func(_ *application.WindowEvent) {
		schedule()
	})
	win.OnWindowEvent(events.Common.WindowUnMaximise, func(_ *application.WindowEvent) {
		schedule()
	})
}

func (a *App) captureWindowBounds(win *application.WebviewWindow) {
	if win == nil || a.quitting.Load() || !a.settingsReady.Load() {
		return
	}
	// Safe here: AfterFunc runs off the UI thread.
	if win.IsMinimised() {
		return
	}
	if win.IsMaximised() {
		cur := settings.NormalizeWindowBounds(a.engine.Settings().Window)
		cur.Maximised = true
		a.persistWindowBounds(cur)
		return
	}
	w, h := win.Size()
	x, y := win.Position()
	if w <= 0 || h <= 0 {
		return
	}
	b := settings.ClampWindowToScreens(settings.WindowBounds{
		X:         x,
		Y:         y,
		Width:     w,
		Height:    h,
		Maximised: false,
	}, screenWorkAreas(a.wails))
	a.persistWindowBounds(b)
}

func (a *App) persistWindowBounds(b settings.WindowBounds) {
	if !a.settingsReady.Load() {
		return
	}
	cur := a.engine.Settings()
	if cur.Window == b {
		return
	}
	cur.Window = b
	path, err := settings.Path()
	if err != nil {
		return
	}
	// Keep engine + disk in sync without waking the telemetry fan-out.
	if _, err := a.engine.ApplySettings(cur, func(next settings.Settings) error {
		return settings.Save(path, next)
	}); err != nil {
		log.Printf("Save window bounds: %v", err)
		return
	}
}

func (a *App) flushWindowBounds() {
	a.uiMu.Lock()
	win := a.mainWindow
	a.uiMu.Unlock()
	if win == nil {
		return
	}
	a.captureWindowBounds(win)
}

func (a *App) markSettingsReady() {
	a.settingsReady.Store(true)
}

// LoadSavedWindowBounds reads window placement from settings.json.
// hadSaved is false on first run so the window is centered instead of forced to 0,0.
func LoadSavedWindowBounds() (bounds settings.WindowBounds, hadSaved bool) {
	path, err := settings.Path()
	if err != nil {
		return settings.DefaultWindowBounds(), false
	}
	saved, err := settings.Load(path)
	if err != nil || !saved.Window.Saved() {
		return settings.DefaultWindowBounds(), false
	}
	return settings.NormalizeWindowBounds(saved.Window), true
}
