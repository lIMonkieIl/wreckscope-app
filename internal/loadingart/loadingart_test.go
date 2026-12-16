package loadingart

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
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
	GameArtDirOverride = filepath.Join(t.TempDir(), "no-loading-art")
	t.Cleanup(func() { GameArtDirOverride = "" })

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

func TestLoadGameArtFromCache(t *testing.T) {
	root := t.TempDir()
	GameArtDirOverride = root
	t.Cleanup(func() { GameArtDirOverride = "" })

	writePNG := func(rel string, w, h int) {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		if err := png.Encode(f, img); err != nil {
			f.Close()
			t.Fatal(err)
		}
		f.Close()
	}
	writePNG("track-thumbnails/gui/image/track/loading_track01.png", 64, 64)
	writePNG("car-previews/gui/image/car/car01_default.png", 32, 32)
	writePNG("menu-backgrounds/gui/image/titlescreen.png", 48, 48)
	writePNG("track-thumbnails/gui/image/track/env_track01_blur.png", 16, 16)

	arts := loadGameArt(root, 12)
	if len(arts) < 3 {
		t.Fatalf("game art %d want >= 3", len(arts))
	}
	for _, a := range arts {
		if a.Kind != "gameart" {
			t.Fatalf("kind %q", a.Kind)
		}
		if !strings.HasPrefix(a.DataURL, "data:image/jpeg;base64,") {
			t.Fatalf("expected jpeg data URL for %s", a.Name)
		}
	}
	// Prefer loading_track over blur env thumb when scoring/picking.
	names := map[string]bool{}
	for _, a := range arts {
		names[filepath.Base(a.Name)] = true
	}
	if !names["loading_track01.png"] {
		t.Fatal("missing preferred loading_track01.png")
	}
}

func TestLoadRealLoadingArt(t *testing.T) {
	root := filepath.Join(os.Getenv("APPDATA"), "WreckScope", "loading-art")
	st, err := os.Stat(root)
	if err != nil || !st.IsDir() {
		t.Skip("no real loading-art cache")
	}
	arts := loadGameArt(root, maxGameArtFiles)
	if len(arts) == 0 {
		t.Fatal("expected game art from real cache")
	}
	total := 0
	for _, a := range arts {
		total += len(a.DataURL)
	}
	t.Logf("loaded %d game-art images, ~%d KB payload", len(arts), total/1024)
	if total > 25<<20 {
		t.Fatalf("payload too large for Wails IPC: %d", total)
	}
}
