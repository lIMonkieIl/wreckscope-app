package settings

import (
	"wreckscope/internal/recovery"
)

// Settings is the persisted app prefs under %AppData%\WreckScope\settings.json.
// TelemetryConfigPath points at the game config.json (file stays in My Games).
// SetupCompleted is first-run only, not "telemetry already enabled".
type Settings struct {
	DrawTrackOutline bool `json:"drawTrackOutline"`
	recovery.Settings
	SpeedUnit           string `json:"speedUnit"`
	MuteAlertSound      bool   `json:"muteAlertSound"`
	Theme               string `json:"theme"`
	Mode                string `json:"mode"`   // system | light | dark
	View                string `json:"view"`   // race | recovery
	Layout              string `json:"layout"` // classic only; legacy carboard|dev coerced
	TelemetryConfigPath string `json:"telemetryConfigPath,omitempty"`
	SetupCompleted      bool   `json:"setupCompleted"`
}

// Default returns brand + detection defaults for a fresh install.
func Default() Settings {
	return Settings{
		Settings:  recovery.Settings{CautionSeconds: 1.0, AlertSeconds: 3.5, SpeedThreshold: 3.0},
		SpeedUnit: "km/h",
		Theme:     "wreckscope",
		Mode:      "system",
		View:      "recovery",
		Layout:    "classic",
	}
}

// Normalize fills blanks and coerces legacy values using fallbacks from current.
func Normalize(s, fallback Settings) Settings {
	if s.SpeedUnit != "mph" && s.SpeedUnit != "km/h" {
		s.SpeedUnit = fallback.SpeedUnit
	}
	if s.SpeedUnit != "mph" && s.SpeedUnit != "km/h" {
		s.SpeedUnit = "km/h"
	}
	s.Theme, s.Mode = normalizeAppearance(s.Theme, s.Mode, fallback.Theme, fallback.Mode)
	s.View = normalizeView(s.View, fallback.View)
	s.Layout = normalizeLayout(s.Layout, fallback.Layout)
	return s
}

func normalizeAppearance(theme, mode, fallbackTheme, fallbackMode string) (string, string) {
	if theme == "" {
		theme = fallbackTheme
	}
	if theme == "" {
		theme = "wreckscope"
	}
	switch mode {
	case "system", "light", "dark":
	default:
		mode = fallbackMode
	}
	if mode == "" {
		mode = "system"
	}
	return theme, mode
}

func normalizeView(view, fallback string) string {
	switch view {
	case "race", "recovery":
		return view
	}
	if fallback == "race" || fallback == "recovery" {
		return fallback
	}
	return "recovery"
}

func normalizeLayout(_, _ string) string {
	// Classic-only: coerce legacy carboard/dev (and anything else) to classic.
	return "classic"
}
