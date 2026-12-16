package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizeView(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in, fallback, want string
	}{
		{"race", "recovery", "race"},
		{"recovery", "race", "recovery"},
		{"", "race", "race"},
		{"", "recovery", "recovery"},
		{"nope", "race", "race"},
		{"", "", "recovery"},
		{"nope", "nope", "recovery"},
	}
	for _, tc := range cases {
		if got := normalizeView(tc.in, tc.fallback); got != tc.want {
			t.Fatalf("normalizeView(%q, %q) = %q, want %q", tc.in, tc.fallback, got, tc.want)
		}
	}
}

func TestLoadDropsLegacyLayoutField(t *testing.T) {
	t.Parallel()
	var got Settings
	err := json.Unmarshal([]byte(`{
		"theme":"wreckscope",
		"mode":"system",
		"view":"race",
		"speedUnit":"km/h",
		"layout":"classic"
	}`), &got)
	if err != nil {
		t.Fatal(err)
	}
	if got.View != "race" || got.Theme != "wreckscope" {
		t.Fatalf("got %+v", got)
	}
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var asMap map[string]any
	if err := json.Unmarshal(raw, &asMap); err != nil {
		t.Fatal(err)
	}
	if _, ok := asMap["layout"]; ok {
		t.Fatalf("layout should not round-trip: %s", raw)
	}
}

func TestDefaultTrailAndTrackColour(t *testing.T) {
	t.Parallel()
	d := Default()
	if d.DrawTrackOutline {
		t.Fatal("DrawTrackOutline default must stay false (WIP)")
	}
	if d.TrailOpacityPct != 70 || d.TrailLengthM != 500 {
		t.Fatalf("trail defaults = %d%% / %dm, want 70 / 500", d.TrailOpacityPct, d.TrailLengthM)
	}
	if d.TrackColour != "#9aa8b0e0" {
		t.Fatalf("TrackColour = %q, want #9aa8b0e0", d.TrackColour)
	}
	legacy := Normalize(Settings{}, Default())
	if legacy.TrailOpacityPct != 70 || legacy.TrailLengthM != 500 || legacy.TrackColour != "#9aa8b0e0" {
		t.Fatalf("Normalize empty = trail %d/%d colour %q", legacy.TrailOpacityPct, legacy.TrailLengthM, legacy.TrackColour)
	}
}

func TestMapDriverUpSaveLoadRoundTrip(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")

	on := Default()
	on.MapDriverUp = true
	if err := Save(path, on); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"mapDriverUp": true`) {
		t.Fatalf("disk missing mapDriverUp true: %s", raw)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.MapDriverUp {
		t.Fatal("Load dropped MapDriverUp")
	}

	off := loaded
	off.MapDriverUp = false
	if err := Save(path, off); err != nil {
		t.Fatal(err)
	}
	again, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if again.MapDriverUp {
		t.Fatal("north-up should load as MapDriverUp false")
	}
}

func TestMarkerSizeRangesPersist(t *testing.T) {
	t.Parallel()
	in := Default()
	in.RacerMarkerSizePct = 25
	in.MedicMarkerSizePct = 300
	in.RacerOverlaySizePct = 40
	in.MedicOverlaySizePct = 200
	got := Normalize(in, Default())
	if got.RacerMarkerSizePct != 25 || got.MedicMarkerSizePct != 300 {
		t.Fatalf("body size = %d/%d, want 25/300", got.RacerMarkerSizePct, got.MedicMarkerSizePct)
	}
	if got.RacerOverlaySizePct != 40 || got.MedicOverlaySizePct != 200 {
		t.Fatalf("overlay size = %d/%d, want 40/200", got.RacerOverlaySizePct, got.MedicOverlaySizePct)
	}
	// Out of range snaps to brand default (100), not the old 50–160 window.
	bad := Default()
	bad.RacerMarkerSizePct = 20
	bad.MedicMarkerSizePct = 320
	bad.RacerOverlaySizePct = 30
	bad.MedicOverlaySizePct = 250
	clamped := Normalize(bad, Default())
	if clamped.RacerMarkerSizePct != 100 || clamped.MedicMarkerSizePct != 100 {
		t.Fatalf("out-of-range body = %d/%d, want brand 100/100", clamped.RacerMarkerSizePct, clamped.MedicMarkerSizePct)
	}
	if clamped.RacerOverlaySizePct != 100 || clamped.MedicOverlaySizePct != 100 {
		t.Fatalf("out-of-range overlay = %d/%d, want 100/100", clamped.RacerOverlaySizePct, clamped.MedicOverlaySizePct)
	}
	if d := Default(); d.RacerMarkerStyle != "sedan" || d.MedicMarkerStyle != "wrecker" {
		t.Fatalf("marker style defaults = %q/%q, want sedan/wrecker", d.RacerMarkerStyle, d.MedicMarkerStyle)
	}
	if d := Default(); !d.MedicOverlayHideOutline || !d.MedicOverlayHide {
		t.Fatalf("medic overlay hide defaults = outline=%v hide=%v, want true/true", d.MedicOverlayHideOutline, d.MedicOverlayHide)
	}
}

func TestMedicColourRoundTrip(t *testing.T) {
	t.Parallel()
	const want = "#ff6644ff"
	in := Default()
	in.MedicColour = want
	got := Normalize(in, Default())
	if got.MedicColour != want {
		t.Fatalf("Normalize MedicColour = %q, want %q", got.MedicColour, want)
	}
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var decoded Settings
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	again := Normalize(decoded, Default())
	if again.MedicColour != want {
		t.Fatalf("JSON round-trip MedicColour = %q, want %q (raw=%s)", again.MedicColour, want, raw)
	}
	// Legacy JSON without medicColour fills brand default.
	legacy := Normalize(Settings{}, Default())
	if legacy.MedicColour != "#55c3feff" {
		t.Fatalf("legacy MedicColour = %q, want brand default", legacy.MedicColour)
	}
}
