package settings

import "testing"

func TestNormalizeLayout(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in, fallback, want string
	}{
		{"classic", "dev", "classic"},
		{"dev", "classic", "classic"},
		{"carboard", "classic", "classic"},
		{"", "dev", "classic"},
		{"", "carboard", "classic"},
		{"nope", "classic", "classic"},
		{"", "", "classic"},
		{"nope", "nope", "classic"},
	}
	for _, tc := range cases {
		if got := normalizeLayout(tc.in, tc.fallback); got != tc.want {
			t.Fatalf("normalizeLayout(%q, %q) = %q, want %q", tc.in, tc.fallback, got, tc.want)
		}
	}
}

func TestNormalizeCoercesLegacyLayout(t *testing.T) {
	t.Parallel()
	fallback := Default()
	for _, layout := range []string{"dev", "carboard", "classic", "weird"} {
		got := Normalize(Settings{
			Settings:  fallback.Settings,
			SpeedUnit: "km/h",
			Theme:     "wreckscope",
			Mode:      "system",
			View:      "recovery",
			Layout:    layout,
		}, fallback)
		if got.Layout != "classic" {
			t.Fatalf("layout = %q, want classic (from %q)", got.Layout, layout)
		}
	}
}
