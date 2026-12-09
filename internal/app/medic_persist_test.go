package app

import (
	"embed"
	"path/filepath"
	"testing"

	"wreckscope/internal/settings"
)

func TestMedicRosterPersistsToSettings(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	settings.PathOverride = path
	t.Cleanup(func() { settings.PathOverride = "" })

	app := New(embed.FS{})
	app.engine.UpdateInfo(5, "RoadRunner", "car05", "", false)
	if slots := app.ToggleMedic(5); len(slots) != 1 || slots[0] != 5 {
		t.Fatalf("toggle slots=%v", slots)
	}
	got := app.GetSettings().Medics
	if len(got) != 1 || got[0].Name != "RoadRunner" || got[0].MarkedAt == "" {
		t.Fatalf("engine medics=%+v", got)
	}
	disk, err := settings.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(disk.Medics) != 1 || disk.Medics[0].Name != "RoadRunner" {
		t.Fatalf("disk medics=%+v", disk.Medics)
	}

	app2 := New(embed.FS{})
	if _, err := app2.engine.ApplySettings(disk, nil); err != nil {
		t.Fatal(err)
	}
	app2.engine.UpdateInfo(11, "RoadRunner", "car05", "", false)
	if slots := app2.engine.Medics(); len(slots) != 1 || slots[0] != 11 {
		t.Fatalf("reloaded remap=%v", slots)
	}
}
