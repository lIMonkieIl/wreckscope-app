package app

import (
	"fmt"
	"strconv"

	"github.com/wailsapp/wails/v3/pkg/services/dock"
)

// AttachDock wires the Wails dock/taskbar badge service (Windows overlay icon).
//
//wails:ignore
func (a *App) AttachDock(d *dock.DockService) {
	a.badgeMu.Lock()
	defer a.badgeMu.Unlock()
	a.dock = d
}

func badgeLabel(count int) string {
	if count <= 0 {
		return ""
	}
	if count > 9 {
		return "9+"
	}
	return strconv.Itoa(count)
}

// SetUrgentBadge overlays the urgent recovery alert count on the Windows
// taskbar icon (ITaskbarList3 overlay) and, when shown, the tray icon.
// Discord-style: 1–9, then 9+; cleared when count is 0.
func (a *App) SetUrgentBadge(count int) {
	if count < 0 {
		count = 0
	}
	a.badgeMu.Lock()
	changed := a.urgentCount != count
	a.urgentCount = count
	dockSvc := a.dock
	a.badgeMu.Unlock()
	if !changed {
		return
	}

	label := badgeLabel(count)
	if dockSvc != nil {
		if label == "" {
			_ = dockSvc.RemoveBadge()
		} else {
			_ = dockSvc.SetBadge(label)
		}
	}
	a.refreshTrayBadge()
}

func (a *App) refreshTrayBadge() {
	a.trayMu.Lock()
	defer a.trayMu.Unlock()
	if a.tray == nil {
		return
	}
	a.badgeMu.Lock()
	count := a.urgentCount
	base := append([]byte(nil), a.trayIcon...)
	a.badgeMu.Unlock()

	icon := base
	label := badgeLabel(count)
	if label != "" && len(base) > 0 {
		if badged, err := badgeTrayPNG(base, label); err == nil {
			icon = badged
		}
	}
	if len(icon) > 0 {
		a.tray.SetIcon(icon)
	}
	if label == "" {
		a.tray.SetTooltip("WreckScope")
	} else {
		a.tray.SetTooltip(fmt.Sprintf("WreckScope — %s urgent", label))
	}
}
