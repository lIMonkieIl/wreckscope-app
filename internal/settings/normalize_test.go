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
