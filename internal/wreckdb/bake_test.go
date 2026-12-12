package wreckdb

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestDumpBakeDemoFromCSV: offline white-mask bake for inspection.
// WF2_BAKE_DEMO_CSV + WF2_BAKE_DEMO_OUT required.
func TestDumpBakeDemoFromCSV(t *testing.T) {
	csvPath := os.Getenv("WF2_BAKE_DEMO_CSV")
	outDir := os.Getenv("WF2_BAKE_DEMO_OUT")
	if csvPath == "" || outDir == "" {
		t.Skip("set WF2_BAKE_DEMO_CSV and WF2_BAKE_DEMO_OUT")
	}
	js, err := loadJourneysFromSamplesCSV(csvPath)
	if err != nil {
		t.Fatal(err)
	}
	secs := corridorRoad(js, 3)
	if len(secs) == 0 {
		t.Fatal("no sections")
	}
	dir := t.TempDir()
	PathOverride = filepath.Join(dir, "wreckscope.db")
	t.Cleanup(func() { PathOverride = "" })
	meta, err := WriteTrackBake("track07_3", secs, 3, 1)
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(outDir, "baked-mask-smoke12-demo.png")
	raw, err := os.ReadFile(meta.Path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dest, raw, 0644); err != nil {
		t.Fatal(err)
	}
	metaDest := filepath.Join(outDir, "baked-mask-smoke12-demo.meta.json")
	mraw, _ := os.ReadFile(filepath.Join(filepath.Dir(meta.Path), "track07_3.meta.json"))
	_ = os.WriteFile(metaDest, mraw, 0644)
	t.Logf("wrote %s conf=%.3f %dx%d sections=%d", dest, meta.Confidence, meta.WidthPx, meta.HeightPx, len(secs))
}

func TestTrackConfidenceRamp(t *testing.T) {
	secs := []Section{{
		Points: []RibbonPoint{{X: 0, Z: 0}, {X: 100, Z: 0}, {X: 200, Z: 10}, {X: 300, Z: 10}},
		Hits:   20,
		Width:  10,
	}}
	c1 := TrackConfidence(secs, 1)
	c5 := TrackConfidence(secs, 5)
	c10 := TrackConfidence(secs, 10)
	if !(c1 < c5 && c5 < c10) {
		t.Fatalf("confidence should rise with sessions: %.3f %.3f %.3f", c1, c5, c10)
	}
	if LiveBakePublish && !ShouldPublishBake(0.9) {
		t.Fatal("LiveBakePublish on: high confidence should open bake gate")
	}
	if !LiveBakePublish && ShouldPublishBake(0.9) {
		t.Fatal("LiveBakePublish off: bake gate must stay closed")
	}
}

func TestWriteTrackBakeMask(t *testing.T) {
	dir := t.TempDir()
	PathOverride = filepath.Join(dir, "wreckscope.db")
	t.Cleanup(func() { PathOverride = "" })

	secs := []Section{{
		Points: []RibbonPoint{
			{X: 0, Z: 0}, {X: 40, Z: 5}, {X: 80, Z: 0}, {X: 120, Z: -5}, {X: 160, Z: 0},
		},
		Hits:  50,
		Width: 10,
		Closed: false,
	}}
	meta, err := WriteTrackBake("track07_3", secs, 5, 42)
	if err != nil {
		t.Fatal(err)
	}
	if meta.WidthPx < 8 || meta.HeightPx < 8 {
		t.Fatalf("tiny bake %dx%d", meta.WidthPx, meta.HeightPx)
	}
	if _, err := os.Stat(meta.Path); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadBakeMeta("track07_3")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Revision != 42 || loaded.TrackID != "track07_3" {
		t.Fatalf("meta %+v", loaded)
	}

	db, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.UpsertTrackBake("track07_3", meta); err != nil {
		t.Fatal(err)
	}
	row, err := db.LoadTrackBakeMeta("track07_3")
	if err != nil {
		t.Fatal(err)
	}
	if row.Path != meta.Path || row.Confidence <= 0 {
		t.Fatalf("db meta %+v", row)
	}
}

func TestLiveBakePublishEnqueuesWhenConfident(t *testing.T) {
	if !LiveBakePublish {
		t.Skip("LiveBakePublish off")
	}
	dir := t.TempDir()
	PathOverride = filepath.Join(dir, "wreckscope.db")
	t.Cleanup(func() { PathOverride = "" })
	db, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	l := NewLearner(db)
	l.trackID = "track07_3"
	l.sessionCount = 10
	l.revision = 3
	secs := []Section{{
		Points: []RibbonPoint{
			{X: 0, Z: 0}, {X: 40, Z: 0}, {X: 80, Z: 5}, {X: 120, Z: 0}, {X: 160, Z: -5}, {X: 200, Z: 0},
		},
		Hits:  80,
		Width: 10,
	}}
	l.sections = secs
	recs := []SectionRecord{{
		Points: append([]RibbonPoint(nil), secs[0].Points...),
		Hits:   80,
		Width:  10,
	}}
	if _, err := db.SaveTrackPublish("track07_3", 3, recs, "bake-test"); err != nil {
		t.Fatal(err)
	}
	conf := TrackConfidence(secs, l.sessionCount)
	if conf < BakeConfidenceMin {
		t.Fatalf("fixture confidence %.3f below gate %.2f", conf, BakeConfidenceMin)
	}
	l.maybeEnqueueBakeLocked()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		l.mu.Lock()
		ready := l.bakeDataURL != "" && l.bakeMeta != nil
		l.mu.Unlock()
		if ready {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.bakeDataURL == "" || l.bakeMeta == nil {
		t.Fatal("expected background bake data URL from published")
	}
	if l.bakeMeta.Revision != 3 {
		t.Fatalf("bake revision %d want published 3", l.bakeMeta.Revision)
	}
	if !ShouldPublishBake(conf) {
		t.Fatal("ShouldPublishBake should be true")
	}
}

func TestCountTrackBakes(t *testing.T) {
	dir := t.TempDir()
	PathOverride = filepath.Join(dir, "wreckscope.db")
	t.Cleanup(func() { PathOverride = "" })
	db, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	n, err := db.CountTrackBakes("track06_3")
	if err != nil || n != 0 {
		t.Fatalf("empty count %d err=%v", n, err)
	}
	meta, err := WriteTrackBake("track06_3", []Section{{
		Points: []RibbonPoint{{X: 0, Z: 0}, {X: 40, Z: 0}, {X: 80, Z: 5}},
		Hits:   20,
		Width:  8,
	}}, 5, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.UpsertTrackBake("track06_3", meta); err != nil {
		t.Fatal(err)
	}
	n, err = db.CountTrackBakes("track06_3")
	if err != nil || n != 1 {
		t.Fatalf("after upsert count %d err=%v", n, err)
	}
}

func TestBakeSkipsWithoutPublished(t *testing.T) {
	if !LiveBakePublish {
		t.Skip("LiveBakePublish off")
	}
	dir := t.TempDir()
	PathOverride = filepath.Join(dir, "wreckscope.db")
	t.Cleanup(func() { PathOverride = "" })
	db, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	l := NewLearner(db)
	l.trackID = "track07_3"
	l.sessionCount = 10
	l.sections = []Section{{
		Points: []RibbonPoint{{X: 0, Z: 0}, {X: 100, Z: 0}, {X: 200, Z: 0}},
		Hits:   80,
		Width:  10,
	}}
	l.maybeEnqueueBakeLocked()
	time.Sleep(80 * time.Millisecond)
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.bakeDataURL != "" {
		t.Fatal("must not bake unpublished live sections")
	}
}
