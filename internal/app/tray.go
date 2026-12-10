package app

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// AttachUI wires the main window for Device-view tray behaviour (WR-72).
// Call before app.Run. When lanEnabled and hideToTray, close/minimise hide to tray; Quit exits fully.
//
//wails:ignore
func (a *App) AttachUI(wails *application.App, win *application.WebviewWindow) {
	if wails == nil || win == nil {
		return
	}
	a.uiMu.Lock()
	a.wails = wails
	a.mainWindow = win
	a.uiMu.Unlock()

	a.wireWindowGeometry(win)

	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		a.onWindowClosing(e)
	})
	win.OnWindowEvent(events.Common.WindowMinimise, func(_ *application.WindowEvent) {
		a.onWindowMinimise()
	})
}

// SetTrayIcon stores PNG bytes for the Windows notification-area icon.
//
//wails:ignore
func (a *App) SetTrayIcon(icon []byte) {
	a.trayIcon = append([]byte(nil), icon...)
}

// HideToTray hides the main window to the system tray when Device LAN + hideToTray are on.
func (a *App) HideToTray() {
	if !a.shouldTray() {
		return
	}
	a.hideToTray()
}

func (a *App) shouldTray() bool {
	return a.lan && a.engine.Settings().HideToTray && !a.quitting.Load()
}

func (a *App) onWindowClosing(e *application.WindowEvent) {
	if a.shouldTray() {
		e.Cancel()
		a.hideToTray()
		return
	}
	a.flushWindowBounds()
	a.destroyTray()
	a.StopBackground()
}

func (a *App) onWindowMinimise() {
	if !a.shouldTray() {
		return
	}
	a.hideToTray()
}

func (a *App) hideToTray() {
	a.ensureTray()
	a.uiMu.Lock()
	win := a.mainWindow
	a.uiMu.Unlock()
	if win == nil {
		return
	}
	win.Restore()
	win.Hide()
}

func (a *App) showMainWindow() {
	a.uiMu.Lock()
	win := a.mainWindow
	a.uiMu.Unlock()
	if win == nil {
		return
	}
	win.Restore()
	win.Show()
	win.Focus()
	// Icon only while hidden; drop it as soon as the window is back.
	a.destroyTray()
}

func (a *App) ensureTray() {
	a.trayMu.Lock()
	if a.tray != nil || a.wails == nil || a.quitting.Load() {
		a.trayMu.Unlock()
		return
	}
	tray := a.wails.SystemTray.New()
	menu := a.wails.NewMenu()
	menu.Add("Show").OnClick(func(_ *application.Context) {
		a.showMainWindow()
	})
	menu.AddSeparator()
	menu.Add("Quit").OnClick(func(_ *application.Context) {
		a.quitFromTray()
	})
	tray.SetMenu(menu)
	tray.OnClick(func() {
		a.showMainWindow()
	})
	a.tray = tray
	a.trayMu.Unlock()
	a.refreshTrayBadge()
}

func (a *App) destroyTray() {
	a.trayMu.Lock()
	defer a.trayMu.Unlock()
	if a.tray == nil {
		return
	}
	a.tray.Destroy()
	a.tray = nil
}

func (a *App) quitFromTray() {
	a.flushWindowBounds()
	a.quitting.Store(true)
	a.destroyTray()
	a.StopBackground()
	a.uiMu.Lock()
	wails := a.wails
	a.uiMu.Unlock()
	if wails != nil {
		wails.Quit()
	}
}

// syncTrayWithLAN tears down the tray when lanEnabled/hideToTray no longer allow it.
// The icon is created only in hideToTray — never just because Device view is on.
func (a *App) syncTrayWithLAN() {
	if a.shouldTray() {
		return
	}
	a.destroyTray()
}
