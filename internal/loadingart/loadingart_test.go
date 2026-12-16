package loadingart

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSavegameRootFromTelemetry(t *testing.T) {
	got := SavegameRootFromTelemetry(`C:\Users\x\Documents\My Games\Wreckfest 2\765\savegame\telemetry\config.json`)
	want := filepath.Clean(`C:\Users\x\Documents\My Games\Wreckfest 2\765\savegame`)
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if SavegameRootFromTelemetry("") != "" {
		t.Fatal("empty path")
	}
}

func TestLoadBundleFromTempSavegame(t *testing.T) {
	base := t.TempDir()
	sg := filepath.Join(base, "savegame")
	for _, sub := range []string{"screenshots", "car_icons", "decal_groups"} {
		if err := os.MkdirAll(filepath.Join(sg, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	png := []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d,
		0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x02, 0x00, 0x00, 0x00, 0x90, 0x77, 0x53, 0xde, 0x00, 0x00, 0x00,
		0x0c, 0x49, 0x44, 0x41, 0x54, 0x08, 0xd7, 0x63, 0xf8, 0xcf, 0xc0, 0x00,
		0x00, 0x00, 0x03, 0x00, 0x01, 0x00, 0x05, 0xfe, 0xd4, 0xef, 0x00, 0x00,
		0x00, 0x00, 0x49, 0x45, 0x4e, 0x44, 0xae, 0x42, 0x60, 0x82,
	}
	if err := os.WriteFile(filepath.Join(sg, "screenshots", "a.jpg"), []byte{0xff, 0xd8, 0xff, 0xd9}, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sg, "car_icons", "c.png"), png, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sg, "decal_groups", "d.png"), png, 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(sg, "telemetry", "config.json")
	if err := os.MkdirAll(filepath.Dir(cfg), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg, []byte(`{"udp":[{"enabled":1,"ip":"127.0.0.1","port":"23123"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}

	b, err := LoadBundle(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if b.SavegameRoot != sg {
		t.Fatalf("root %q", b.SavegameRoot)
	}
	if len(b.Screenshots) != 1 {
		t.Fatalf("screenshots %d", len(b.Screenshots))
	}
	if len(b.Collage) != 1 {
		t.Fatalf("garage wall (cars) %d", len(b.Collage))
	}
	if len(b.ArtWall) != 1 {
		t.Fatalf("art wall (decals) %d", len(b.ArtWall))
	}
	if len(b.GameArt) != 0 {
		t.Fatalf("expected empty game art without cache")
	}
}
