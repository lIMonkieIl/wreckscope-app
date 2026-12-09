package racefeed

import (
	"testing"

	"wreckscope/internal/settings"
)

func TestApplySettingsCoercesLayout(t *testing.T) {
	t.Parallel()
	e := New()
	for _, layout := range []string{"dev", "carboard", "classic", "weird"} {
		saved, err := e.ApplySettings(settings.Settings{
			Settings:  e.Settings().Settings,
			SpeedUnit: "km/h",
			Theme:     "wreckscope",
			Mode:      "system",
			View:      "recovery",
			Layout:    layout,
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if saved.Layout != "classic" {
			t.Fatalf("layout = %q, want classic (from %q)", saved.Layout, layout)
		}
	}
}
