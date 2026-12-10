package settings

import (
	"sort"
	"strings"

	"wreckscope/internal/recovery"
)

// Medic is a persisted medic mark keyed by player name (WF2 has no Steam id in telemetry).
type Medic struct {
	Name     string `json:"name"`
	MarkedAt string `json:"markedAt"`           // RFC3339 UTC when marked
	LastSeen string `json:"lastSeen,omitempty"` // RFC3339 UTC last seen in a race snapshot
}

// Settings is the persisted app prefs under %AppData%\WreckScope\settings.json.
// TelemetryConfigPath points at the game config.json (file stays in My Games).
// SetupCompleted is first-run only, not "telemetry already enabled".
type Settings struct {
	DrawTrackOutline bool `json:"drawTrackOutline"`
	// TrackColour: CSS colour for the learned outline (empty = map label token).
	TrackColour string `json:"trackColour,omitempty"`
	recovery.Settings
	SpeedUnit           string `json:"speedUnit"`
	MuteAlertSound      bool   `json:"muteAlertSound"`
	Theme               string `json:"theme"`
	Mode                string `json:"mode"` // system | light | dark
	View                string `json:"view"` // race | recovery
	TelemetryConfigPath string `json:"telemetryConfigPath,omitempty"`
	SetupCompleted      bool   `json:"setupCompleted"`
	// LanEnabled: Device/phone companion HTTP. Off by default (WR-71); Device dialog opts in.
	LanEnabled bool `json:"lanEnabled"`
	// HideToTray: when Device LAN is on, minimise/close hide to the system tray (Settings toggle).
	HideToTray bool `json:"hideToTray"`
	// Medics: marked players (survive quit); remapped to slots by name while racing.
	Medics []Medic `json:"medics,omitempty"`
	// Window: last size/position (desktop); omitted until first quit/move.
	Window WindowBounds `json:"window,omitempty"`
}

// Default returns brand + detection defaults for a fresh install.
func Default() Settings {
	return Settings{
		Settings:   recovery.Settings{CautionSeconds: 1.0, AlertSeconds: 3.5, SpeedThreshold: 3.0},
		SpeedUnit:  "km/h",
		Theme:      "wreckscope",
		Mode:       "system",
		View:       "recovery",
		LanEnabled: false,
		HideToTray: false,
		Medics:     nil,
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
	s.Medics = normalizeMedics(s.Medics)
	return s
}

func normalizeMedics(list []Medic) []Medic {
	if len(list) == 0 {
		return nil
	}
	out := make([]Medic, 0, len(list))
	seen := make(map[string]int, len(list))
	for _, m := range list {
		name := strings.TrimSpace(m.Name)
		if name == "" {
			continue
		}
		m.Name = name
		m.MarkedAt = strings.TrimSpace(m.MarkedAt)
		m.LastSeen = strings.TrimSpace(m.LastSeen)
		if i, ok := seen[name]; ok {
			out[i] = m
			continue
		}
		seen[name] = len(out)
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	if len(out) == 0 {
		return nil
	}
	return out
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
