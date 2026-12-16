package settings

import (
	"encoding/json"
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
	if legacy.MedicColour != "#4fd1c5" {
		t.Fatalf("legacy MedicColour = %q, want brand default", legacy.MedicColour)
	}
}
