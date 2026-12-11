package wreckdb

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"
)

func TestOrderSkeletonPolylineIsContiguous(t *testing.T) {
	// Two parallel scan rows — unordered would zigzag; ordered should stay on one chain.
	pts := []RibbonPoint{
		{X: 0, Z: 0}, {X: 10, Z: 0}, {X: 20, Z: 0}, {X: 30, Z: 0},
		{X: 0, Z: 2}, {X: 10, Z: 2}, {X: 20, Z: 2}, {X: 30, Z: 2},
	}
	out := orderSkeletonPolyline(pts)
	if len(out) < 4 {
		t.Fatalf("short chain: %d", len(out))
	}
	jumps := 0
	for i := 1; i < len(out); i++ {
		if math.Hypot(out[i].X-out[i-1].X, out[i].Z-out[i-1].Z) > 12 {
			jumps++
		}
	}
	if jumps > 1 {
		t.Fatalf("polyline still zigzags (%d long jumps)", jumps)
	}
}

func TestPriorSnapPullsTowardSkeleton(t *testing.T) {
	prior := []RibbonPoint{{X: 0, Z: 0}, {X: 0, Z: 10}, {X: 0, Z: 20}}
	pts := []RibbonPoint{{X: 3, Z: 5}, {X: 4, Z: 15}}
	out := snapRibbonToPrior(pts, prior)
	if out[0].X >= pts[0].X {
		t.Fatalf("expected snap toward prior X=0, got %v", out[0])
	}
}

func TestPriorSegmentSnapStaysOnCenterline(t *testing.T) {
	prior := []RibbonPoint{{X: 0, Z: 0}, {X: 0, Z: 10}, {X: 0, Z: 20}, {X: 0, Z: 30}}
	p, d := nearestPriorOnSegment(prior, 5, 15)
	if d > 5.1 || math.Abs(p.X) > 0.01 || math.Abs(p.Z-15) > 0.01 {
		t.Fatalf("expected projection onto X=0 Z=15, got %+v d=%.2f", p, d)
	}
}

func TestLoadPriorFromPreviewFS(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 80, 40))
	for x := 5; x < 75; x++ {
		img.Set(x, 20, color.RGBA{R: 255, G: 255, B: 255, A: 255})
		img.Set(x, 19, color.RGBA{R: 200, G: 200, B: 200, A: 255})
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "track99.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	f.Close()

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	fsys := fstest.MapFS{"track-previews/track99.png": &fstest.MapFile{Data: raw}}
	learn := NewLearner(nil)
	learn.rebuildEvery = 0
	learn.SetPriorFS(fsys, "track-previews")
	learn.SetTrack("track99", "Synthetic")
	if learn.prior == nil || len(learn.prior.pix) < 8 {
		t.Fatalf("prior not loaded from PNG: %+v", learn.prior)
	}
	now := time.Now()
	for i := 0; i < 16; i++ {
		ts := now.Add(time.Duration(i) * 40 * time.Millisecond)
		learn.Ingest([]Sample{{
			X: float64(i) * 5, Z: 0, Speed: 40, OnTrack: true, Racing: true,
			Progress: float64(i) / 20, HasProgress: true,
			Heading: 0, HasHeading: true, Slot: 1, Updated: ts,
		}}, ts)
	}
	// Rebuild fits prior from journeys.
	learn.rebuildLocked()
	if !learn.prior.fitted || len(learn.prior.Pts) < 8 {
		t.Fatal("prior failed to fit to telemetry")
	}
}
