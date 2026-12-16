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
	// DrawTrackOutline: master "Draw track". When false, learn layer is cleared.
	DrawTrackOutline bool `json:"drawTrackOutline"`
	// HideLearningOutline: nested under Draw track. False (default) = show learning outline
	// (edge + learn HUD) when Draw track is on. Omitted/false keeps outline on for legacy JSON.
	HideLearningOutline bool `json:"hideLearningOutline,omitempty"`
	// HideTrails: when true, car trail polylines are not drawn on the map.
	// Omitted/false = show trails (legacy default).
	HideTrails bool `json:"hideTrails,omitempty"`
	// HideWreckedCars: when true, hide DNF/elim/wrecked/health-0 markers on the map.
	// Omitted/false = show (default ON).
	HideWreckedCars bool `json:"hideWreckedCars,omitempty"`
	// HideFinishedRacers: when true, hide STATUS_FINISH_SUCCESS markers on the map.
	// Omitted/false = show (default ON).
	HideFinishedRacers bool `json:"hideFinishedRacers,omitempty"`
	// MapDriverUp: when true, rotate the live map with the local car heading.
	// Omitted/false = north-up (default).
	MapDriverUp bool `json:"mapDriverUp,omitempty"`
	// TrailOpacityPct: nested under Show trails. 1–100; 0/omitted → 70.
	TrailOpacityPct int `json:"trailOpacityPct,omitempty"`
	// TrailLengthM: nested under Show trails. Metres of trail retained per car.
	// 0/omitted → 500.
	TrailLengthM int `json:"trailLengthM,omitempty"`
	// TrackColour: CSS colour for the learned fill (#RRGGBB or #RRGGBBAA).
	// Empty/omitted → #9aa8b0e0.
	TrackColour string `json:"trackColour,omitempty"`
	// FieldColour: map paint for race places 4+ (1–3 are fixed).
	FieldColour string `json:"fieldColour,omitempty"`
	// MedicColour: map paint for other medics (Settings Colours + previews).
	MedicColour string `json:"medicColour,omitempty"`
	// UrgentColour / WarningColour: map alert + caution paints.
	UrgentColour  string `json:"urgentColour,omitempty"`
	WarningColour string `json:"warningColour,omitempty"`
	// Sector / finish / start marker colours (#RRGGBB or #RRGGBBAA; alpha replaces opacity %).
	SectorColour string `json:"sectorColour,omitempty"`
	FinishColour string `json:"finishColour,omitempty"`
	StartColour  string `json:"startColour,omitempty"`
	// RacerMarkerStyle / MedicMarkerStyle: SVG stem under ui/static/markers/{racer,medic}/ (legacy g–l → a–f).
	RacerMarkerStyle string `json:"racerMarkerStyle,omitempty"`
	MedicMarkerStyle string `json:"medicMarkerStyle,omitempty"`
	// Racer/Medic marker opacity (5–100), body size (25–300), overlay size (40–200). 0/omitted → 100.
	RacerMarkerOpacityPct int `json:"racerMarkerOpacityPct,omitempty"`
	RacerMarkerSizePct    int `json:"racerMarkerSizePct,omitempty"`
	MedicMarkerOpacityPct int `json:"medicMarkerOpacityPct,omitempty"`
	MedicMarkerSizePct    int `json:"medicMarkerSizePct,omitempty"`
	// MarkerHideOutline: hide icon body stroke (omitempty = outline on).
	RacerMarkerHideOutline bool `json:"racerMarkerHideOutline,omitempty"`
	MedicMarkerHideOutline bool `json:"medicMarkerHideOutline,omitempty"`
	// Overlay = place # (racer) / medic cross. Size % is extra to icon scale (lives in same transform).
	// OffsetE +east, OffsetN +north (SVG y flipped). HideOutline omitempty = outline on by default.
	// OverlayHide omitempty = show number/cross by default.
	RacerOverlaySizePct     int  `json:"racerOverlaySizePct,omitempty"`
	RacerOverlayOffsetE     int  `json:"racerOverlayOffsetE,omitempty"`
	RacerOverlayOffsetN     int  `json:"racerOverlayOffsetN,omitempty"`
	RacerOverlayHideOutline bool `json:"racerOverlayHideOutline,omitempty"`
	RacerOverlayHide        bool `json:"racerOverlayHide,omitempty"`
	MedicOverlaySizePct     int  `json:"medicOverlaySizePct,omitempty"`
	MedicOverlayOffsetE     int  `json:"medicOverlayOffsetE,omitempty"`
	MedicOverlayOffsetN     int  `json:"medicOverlayOffsetN,omitempty"`
	MedicOverlayHideOutline bool `json:"medicOverlayHideOutline,omitempty"`
	MedicOverlayHide        bool `json:"medicOverlayHide,omitempty"`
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
	// Between-race loading timings (seconds). 0/omitted → defaults in Normalize.
	// ReplaySeconds: last-N race-time replay window + once slide (10–60, default 30).
	BetweenRaceReplaySeconds int `json:"betweenRaceReplaySeconds,omitempty"`
	// ResultsSeconds: Results card once slide (10–40, default 20).
	BetweenRaceResultsSeconds int `json:"betweenRaceResultsSeconds,omitempty"`
	// SlideshowSeconds: screenshots / collage / game-art cycle slides (10–60, default 20).
	BetweenRaceSlideshowSeconds int `json:"betweenRaceSlideshowSeconds,omitempty"`
	// Medics: marked players (survive quit); remapped to slots by name while racing.
	Medics []Medic `json:"medics,omitempty"`
	// Window: last size/position (desktop); omitted until first quit/move.
	Window WindowBounds `json:"window,omitempty"`
}

// Default returns brand + detection defaults for a fresh install.
func Default() Settings {
	return Settings{
		Settings:              recovery.Settings{CautionSeconds: 1.0, AlertSeconds: 3.5, SpeedThreshold: 3.0},
		FieldColour:             "#45d4ac",
		MedicColour:             "#55c3feff",
		UrgentColour:            "#f85e63",
		WarningColour:           "#ffc66e",
		SectorColour:            "#9ca6adb3",
		FinishColour:            "#ff6268e6",
		StartColour:             "#5ec8ffe6",
		RacerMarkerStyle:        "sedan",
		MedicMarkerStyle:        "wrecker",
		RacerMarkerOpacityPct:   100,
		RacerMarkerSizePct:      100,
		MedicMarkerOpacityPct:   100,
		MedicMarkerSizePct:      100,
		RacerOverlaySizePct:     100,
		MedicOverlaySizePct:     100,
		MedicOverlayHideOutline: true,
		MedicOverlayHide:        true,
		TrackColour:             "#9aa8b0e0",
		TrailOpacityPct:       70,
		TrailLengthM:          500,
		SpeedUnit:             "km/h",
		Theme:                 "wreckscope",
		Mode:                  "system",
		View:                  "recovery",
		LanEnabled:                      false,
		HideToTray:                      false,
		BetweenRaceReplaySeconds:        30,
		BetweenRaceResultsSeconds:       20,
		BetweenRaceSlideshowSeconds:     20,
		Medics:                          nil,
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
	s.FieldColour = normalizeColour(s.FieldColour, fallback.FieldColour, "#45d4ac")
	s.MedicColour = normalizeColour(s.MedicColour, fallback.MedicColour, "#55c3feff")
	s.UrgentColour = normalizeColour(s.UrgentColour, fallback.UrgentColour, "#f85e63")
	s.WarningColour = normalizeColour(s.WarningColour, fallback.WarningColour, "#ffc66e")
	s.SectorColour = normalizeColour(s.SectorColour, fallback.SectorColour, "#9ca6adb3")
	s.FinishColour = normalizeColour(s.FinishColour, fallback.FinishColour, "#ff6268e6")
	s.StartColour = normalizeColour(s.StartColour, fallback.StartColour, "#5ec8ffe6")
	s.TrackColour = normalizeColour(s.TrackColour, fallback.TrackColour, "#9aa8b0e0")
	s.RacerMarkerStyle = normalizeMarkerStyle(s.RacerMarkerStyle, fallback.RacerMarkerStyle, "sedan")
	s.MedicMarkerStyle = normalizeMarkerStyle(s.MedicMarkerStyle, fallback.MedicMarkerStyle, "wrecker")
	s.RacerMarkerOpacityPct = normalizeTrailOpacityPct(s.RacerMarkerOpacityPct, fallback.RacerMarkerOpacityPct, 100)
	s.MedicMarkerOpacityPct = normalizeTrailOpacityPct(s.MedicMarkerOpacityPct, fallback.MedicMarkerOpacityPct, 100)
	s.RacerMarkerSizePct = normalizeMarkerBodySizePct(s.RacerMarkerSizePct, fallback.RacerMarkerSizePct, 100)
	s.MedicMarkerSizePct = normalizeMarkerBodySizePct(s.MedicMarkerSizePct, fallback.MedicMarkerSizePct, 100)
	s.RacerOverlaySizePct = normalizeMarkerOverlaySizePct(s.RacerOverlaySizePct, fallback.RacerOverlaySizePct, 100)
	s.MedicOverlaySizePct = normalizeMarkerOverlaySizePct(s.MedicOverlaySizePct, fallback.MedicOverlaySizePct, 100)
	s.RacerOverlayOffsetE = normalizeMarkerOverlayOffset(s.RacerOverlayOffsetE, fallback.RacerOverlayOffsetE)
	s.RacerOverlayOffsetN = normalizeMarkerOverlayOffset(s.RacerOverlayOffsetN, fallback.RacerOverlayOffsetN)
	s.MedicOverlayOffsetE = normalizeMarkerOverlayOffset(s.MedicOverlayOffsetE, fallback.MedicOverlayOffsetE)
	s.MedicOverlayOffsetN = normalizeMarkerOverlayOffset(s.MedicOverlayOffsetN, fallback.MedicOverlayOffsetN)
	s.TrailOpacityPct = normalizeTrailOpacityPct(s.TrailOpacityPct, fallback.TrailOpacityPct, 70)
	s.TrailLengthM = normalizeTrailLengthM(s.TrailLengthM, fallback.TrailLengthM, 500)
	s.BetweenRaceReplaySeconds = normalizeBetweenRaceSeconds(s.BetweenRaceReplaySeconds, fallback.BetweenRaceReplaySeconds, 30, 10, 60)
	s.BetweenRaceResultsSeconds = normalizeBetweenRaceSeconds(s.BetweenRaceResultsSeconds, fallback.BetweenRaceResultsSeconds, 20, 10, 40)
	s.BetweenRaceSlideshowSeconds = normalizeBetweenRaceSeconds(s.BetweenRaceSlideshowSeconds, fallback.BetweenRaceSlideshowSeconds, 20, 10, 60)
	s.Medics = normalizeMedics(s.Medics)
	return s
}

func normalizeBetweenRaceSeconds(value, fallback, brand, min, max int) int {
	if value >= min && value <= max {
		return value
	}
	if fallback >= min && fallback <= max {
		return fallback
	}
	return brand
}

// Marker body scale (Settings / map markScale). Matches UI MARKER_BODY_SIZE.
func normalizeMarkerBodySizePct(value, fallback, brand int) int {
	if value >= 25 && value <= 300 {
		return value
	}
	if fallback >= 25 && fallback <= 300 {
		return fallback
	}
	return brand
}

// Place # / medic cross overlay scale. Matches UI MARKER_OVERLAY_SIZE.
func normalizeMarkerOverlaySizePct(value, fallback, brand int) int {
	if value >= 40 && value <= 200 {
		return value
	}
	if fallback >= 40 && fallback <= 200 {
		return fallback
	}
	return brand
}

// Overlay nudge in marker SVG units (−20…20). 0 is valid (centred).
func normalizeMarkerOverlayOffset(value, fallback int) int {
	if value >= -20 && value <= 20 {
		return value
	}
	if fallback >= -20 && fallback <= 20 {
		return fallback
	}
	return 0
}

func normalizeTrailOpacityPct(value, fallback, brand int) int {
	if value >= 1 && value <= 100 {
		return value
	}
	if fallback >= 1 && fallback <= 100 {
		return fallback
	}
	return brand
}

func normalizeTrailLengthM(value, fallback, brand int) int {
	if value >= 200 && value <= 4000 {
		return value
	}
	if fallback >= 200 && fallback <= 4000 {
		return fallback
	}
	return brand
}

func normalizeMarkerStyle(value, fallback, brand string) string {
	if id := markerStyleID(value); id != "" {
		return id
	}
	if id := markerStyleID(fallback); id != "" {
		return id
	}
	if id := markerStyleID(brand); id != "" {
		return id
	}
	return "b"
}

// markerStyleID accepts SVG filename stems (a–z…); remaps legacy g–l → a–f.
func markerStyleID(value string) string {
	v := strings.ToLower(strings.TrimSpace(value))
	switch v {
	case "g":
		return "a"
	case "h":
		return "b"
	case "i":
		return "c"
	case "j":
		return "d"
	case "k":
		return "e"
	case "l":
		return "f"
	}
	if len(v) == 0 || len(v) > 32 {
		return ""
	}
	for i, r := range v {
		if i == 0 {
			if r < 'a' || r > 'z' {
				return ""
			}
			continue
		}
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			continue
		}
		return ""
	}
	return v
}

func normalizeColour(value, fallback, brand string) string {
	v := strings.TrimSpace(value)
	if isHexColour(v) {
		return v
	}
	f := strings.TrimSpace(fallback)
	if isHexColour(f) {
		return f
	}
	return brand
}

func isHexColour(v string) bool {
	if len(v) != 7 && len(v) != 9 {
		return false
	}
	if v[0] != '#' {
		return false
	}
	for i := 1; i < len(v); i++ {
		c := v[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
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
