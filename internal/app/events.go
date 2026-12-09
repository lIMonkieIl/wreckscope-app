package app

import (
	"wreckscope/internal/update"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Custom event names (must stay in sync with RegisterEvent calls below).
// Snapshot telemetry uses HandleStream("telemetry"), not events.
const (
	EventUpdateStatus    = "update-status"
	EventUpdateAvailable = "update-available"
	EventUpdateChecking  = "update-checking"
)

func init() {
	// Discoverable by `wails3 generate bindings` for typed frontend Events.On.
	application.RegisterEvent[update.Status](EventUpdateStatus)
	application.RegisterEvent[update.Status](EventUpdateAvailable)
	application.RegisterEvent[bool](EventUpdateChecking)
}
