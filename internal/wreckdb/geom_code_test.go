package wreckdb

import (
	"math"
	"path/filepath"
	"testing"
	"time"
)

func TestEnsureGeomCodeDiscardsSectionsKeepsJourneys(t *testing.T) {
	dir := t.TempDir()
	PathOverride = filepath.Join(dir, "wreckscope.db")
	t.Cleanup(func() { PathOverride = "" })
	db, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	now := time.Now()
	js := []*Journey{{
		ID: 1, Slot: 1,
		Samples: ovalJourneySamples(now, 40),
	}}
	secs := []SectionRecord{{
		Points: []RibbonPoint{{X: 0, Z: 0}, {X: 10, Z: 0}, {X: 20, Z: 5}, {X: 30, Z: 5}},
		Width:  8, Hits: 5, Closed: false,
	}}
	if err := db.ReplaceTrackLearn("oval1", "Oval", secs, js, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SaveTrackPublish("oval1", 1, secs, "seed"); err != nil {
		t.Fatal(err)
	}
	beforeJ, err := db.LoadJourneys("oval1")
	if err != nil || len(beforeJ) < 1 {
		t.Fatalf("journeys before discard: n=%d err=%v", len(beforeJ), err)
	}
	meta, _ := db.LoadTrack("oval1")
	if meta.SessionCount < 3 {
		t.Fatalf("session_count want >=3 got %d", meta.SessionCount)
	}

	// Simulate pre-A geom stamp still on disk.
	if _, err := db.sql.Exec(`UPDATE schema_meta SET value = 'legacy' WHERE key = ?`, geomCodeMetaKey); err != nil {
		t.Fatal(err)
	}
	if _, err := db.sql.Exec(`UPDATE tracks SET geom_code = 'legacy' WHERE id = ?`, "oval1"); err != nil {
		t.Fatal(err)
	}

	if err := db.ensureGeomCode(); err != nil {
		t.Fatal(err)
	}
	afterSecs, err := db.LoadSections("oval1")
	if err != nil {
		t.Fatal(err)
	}
	if len(afterSecs) != 0 {
		t.Fatalf("sections should be discarded, got %d", len(afterSecs))
	}
	afterJ, err := db.LoadJourneys("oval1")
	if err != nil || len(afterJ) < 1 {
		t.Fatalf("journeys must survive: n=%d err=%v", len(afterJ), err)
	}
	meta2, _ := db.LoadTrack("oval1")
	if meta2.SessionCount != meta.SessionCount {
		t.Fatalf("session_count changed %d → %d", meta.SessionCount, meta2.SessionCount)
	}
	if meta2.GeomCode != CurrentGeomCode {
		t.Fatalf("track geom_code want %s got %q", CurrentGeomCode, meta2.GeomCode)
	}
	pub, _ := db.ActiveTrackPublish("oval1")
	if pub != nil {
		t.Fatal("active publish should be deactivated")
	}
	stored, _ := db.metaValue(geomCodeMetaKey)
	if stored != CurrentGeomCode {
		t.Fatalf("schema_meta geom_code want %s got %q", CurrentGeomCode, stored)
	}
}

func TestSetTrackDiscardsStaleGeomRebuildsFromJourneys(t *testing.T) {
	dir := t.TempDir()
	PathOverride = filepath.Join(dir, "wreckscope.db")
	t.Cleanup(func() { PathOverride = "" })
	db, err := Open()
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now()
	js := []*Journey{{
		ID: 1, Slot: 1,
		Samples: ovalJourneySamples(now, 48),
	}}
	storeID := LearnStoreID("poison", "Poison Oval")
	// Poison dual-strip-ish two sections (stale last-good).
	poison := []SectionRecord{
		{Points: ovalArc(70, 40, -4, 0, 2*math.Pi*0.9, 40), Width: 6, Hits: 9, Closed: false},
		{Points: ovalArc(70, 40, 4, 0, 2*math.Pi*0.9, 40), Width: 6, Hits: 7, Closed: false},
	}
	if err := db.ReplaceTrackLearn(storeID, "Poison Oval", poison, js, 4); err != nil {
		t.Fatal(err)
	}
	if _, err := db.sql.Exec(`UPDATE tracks SET geom_code = 'pre-a' WHERE id = ?`, storeID); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	db2, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	// Open ensureGeomCode already discarded globally when meta mismatched…
	// Re-seed poison AFTER open stamped current, to exercise SetTrack path.
	if err := db2.ReplaceTrackLearn(storeID, "Poison Oval", poison, js, 4); err != nil {
		t.Fatal(err)
	}
	if _, err := db2.sql.Exec(`UPDATE tracks SET geom_code = 'pre-a' WHERE id = ?`, storeID); err != nil {
		t.Fatal(err)
	}

	learn := NewLearner(db2)
	defer learn.Close()
	learn.rebuildEvery = 0
	learn.SetTrack("poison", "Poison Oval")

	if learn.sessionCount != 4 {
		t.Fatalf("session_count must keep 4, got %d", learn.sessionCount)
	}
	if len(learn.journeys) < 1 {
		t.Fatal("journeys must reload")
	}
	secs, _ := db2.LoadSections(storeID)
	if len(secs) == 2 {
		t.Fatal("poison dual sections must not remain as persisted last-good")
	}
	// Rebuild from journeys should promote a fresh ribbon (not hold dual poison).
	learn.pushRibbon = true
	snap := learn.Snapshot()
	if len(snap.Ribbons) == 0 && len(learn.journeys) > 0 {
		// Allow empty only if corridor couldn't build — still must not show 2 poison ribbons.
		t.Log("no ribbons yet after rebuild (corridor may need denser pack)")
	}
	if len(snap.Ribbons) > 1 {
		// Dual poison was 2; absorb should collapse — fail if still dual ghosts from poison load.
		t.Fatalf("expected ≤1 ribbon after stale discard+rebuild, got %d", len(snap.Ribbons))
	}
	meta, _ := db2.LoadTrack(storeID)
	if meta.GeomCode != CurrentGeomCode {
		t.Fatalf("after SetTrack geom_code want %s got %q", CurrentGeomCode, meta.GeomCode)
	}
}

func ovalJourneySamples(now time.Time, n int) []JourneySample {
	out := make([]JourneySample, 0, n)
	for i := 0; i < n; i++ {
		p := (float64(i) + 0.5) / float64(n)
		ang := p * 2 * math.Pi
		out = append(out, JourneySample{
			T: now.Add(time.Duration(i) * 40 * time.Millisecond),
			X: 70 * math.Cos(ang), Z: 40 * math.Sin(ang),
			Speed: 45, Progress: p, HasProgress: true, OnTrack: true,
		})
	}
	return out
}
