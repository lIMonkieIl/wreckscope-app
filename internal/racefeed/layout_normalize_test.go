package racefeed

import "testing"

func TestNormalizeLayout(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in, fallback, want string
	}{
		{"classic", "dev", "classic"},
		{"dev", "classic", "dev"},
		{"carboard", "classic", "dev"}, // legacy alias
		{"", "dev", "dev"},
		{"nope", "classic", "classic"},
		{"", "", "classic"},
		{"nope", "nope", "classic"},
		{"", "carboard", "dev"},
	}
	for _, tc := range cases {
		if got := normalizeLayout(tc.in, tc.fallback); got != tc.want {
			t.Fatalf("normalizeLayout(%q, %q) = %q, want %q", tc.in, tc.fallback, got, tc.want)
		}
	}
}

func TestApplySettingsPersistsLayout(t *testing.T) {
	t.Parallel()
	e := New()
	saved, err := e.ApplySettings(Settings{
		Settings:  e.Settings().Settings,
		SpeedUnit: "km/h",
		Theme:     "wreckscope",
		Mode:      "system",
		View:      "recovery",
		Layout:    "dev",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Layout != "dev" {
		t.Fatalf("layout = %q, want dev", saved.Layout)
	}

	legacy, err := e.ApplySettings(Settings{
		Settings:  e.Settings().Settings,
		SpeedUnit: "km/h",
		Theme:     "wreckscope",
		Mode:      "system",
		View:      "recovery",
		Layout:    "carboard",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if legacy.Layout != "dev" {
		t.Fatalf("legacy carboard layout = %q, want dev", legacy.Layout)
	}
}
