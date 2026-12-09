package racefeed

import (
	"testing"

	"wreckscope/internal/settings"
)

func TestApplySettingsPersistsView(t *testing.T) {
	t.Parallel()
	e := New()
	saved, err := e.ApplySettings(settings.Settings{
		Settings:  e.Settings().Settings,
		SpeedUnit: "mph",
		Theme:     "wreckscope",
		Mode:      "dark",
		View:      "race",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if saved.View != "race" {
		t.Fatalf("view = %q, want race", saved.View)
	}
	if saved.SpeedUnit != "mph" {
		t.Fatalf("speedUnit = %q, want mph", saved.SpeedUnit)
	}
	if saved.Mode != "dark" {
		t.Fatalf("mode = %q, want dark", saved.Mode)
	}
}
