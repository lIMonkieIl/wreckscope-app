package app

import (
	"wreckscope/internal/racefeed"
	"wreckscope/internal/settings"
	"wreckscope/internal/update"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Custom event names (must stay in sync with RegisterEvent calls below).
const (
	EventTelemetry       = "telemetry"
	EventSettings        = "settings"
	EventUpdateStatus    = "update-status"
	EventUpdateAvailable = "update-available"
	EventUpdateChecking  = "update-checking"
)

func init() {
	// Discoverable by `wails3 generate bindings` for typed frontend Events.On.
	application.RegisterEvent[racefeed.Snapshot](EventTelemetry)
	application.RegisterEvent[settings.Settings](EventSettings)
	application.RegisterEvent[update.Status](EventUpdateStatus)
	application.RegisterEvent[update.Status](EventUpdateAvailable)
	application.RegisterEvent[bool](EventUpdateChecking)
}
