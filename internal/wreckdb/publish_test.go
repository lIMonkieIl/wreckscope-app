package wreckdb

import (
	"path/filepath"
	"testing"
	"testing/fstest"
)

func TestTrackPublishSaveActiveRollback(t *testing.T) {
	dir := t.TempDir()
	PathOverride = filepath.Join(dir, "pub.db")
	t.Cleanup(func() { PathOverride = "" })

	db, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	secs1 := []SectionRecord{{
		Points: []RibbonPoint{{X: 0, Z: 0}, {X: 10, Z: 0}, {X: 10, Z: 10}},
		Width:  8,
		Hits:   3,
	}}
	secs2 := []SectionRecord{{
		Points: []RibbonPoint{{X: 0, Z: 0}, {X: 12, Z: 0}, {X: 12, Z: 12}},
		Width:  9,
		Hits:   5,
		Closed: true,
	}}

	id1, err := db.SaveTrackPublish("track11_1#moorfeld-race-route", 1, secs1, "first")
	if err != nil || id1 == 0 {
		t.Fatalf("save1: id=%d err=%v", id1, err)
	}
	id2, err := db.SaveTrackPublish("track11_1#moorfeld-race-route", 2, secs2, "second")
	if err != nil || id2 == 0 {
		t.Fatalf("save2: id=%d err=%v", id2, err)
	}

	active, err := db.ActiveTrackPublish("track11_1#moorfeld-race-route")
	if err != nil || active == nil {
		t.Fatalf("active: %#v err=%v", active, err)
	}
	if active.ID != id2 || active.Revision != 2 || !active.Active || len(active.Sections) != 1 {
		t.Fatalf("active want id2 rev2: %#v", active)
	}
	if !active.Sections[0].Closed || active.Sections[0].Width != 9 {
		t.Fatalf("active sections: %#v", active.Sections[0])
	}

	rolled, err := db.RollbackTrackPublish("track11_1#moorfeld-race-route")
	if err != nil || rolled == nil {
		t.Fatalf("rollback: %#v err=%v", rolled, err)
	}
	if rolled.ID != id1 || rolled.Revision != 1 || !rolled.Active {
		t.Fatalf("rolled want id1: %#v", rolled)
	}
	active2, _ := db.ActiveTrackPublish("track11_1#moorfeld-race-route")
	if active2 == nil || active2.ID != id1 {
		t.Fatalf("after rollback active=%#v", active2)
	}
}

func TestSetTrackDisambiguatesCollidingTrackID(t *testing.T) {
	dir := t.TempDir()
	PathOverride = filepath.Join(dir, "id.db")
	t.Cleanup(func() { PathOverride = "" })

	db, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	learn := NewLearner(db)
	defer learn.Close()

	learn.SetTrack("track11_1", "Moorfeld, Race Route")
	info := learn.Snapshot()
	raceKey := info.TrackID
	if raceKey == "track11_1" || raceKey == "" {
		t.Fatalf("race store key should include name slug, got %q", raceKey)
	}
	if info.GameTrackID != "track11_1" {
		t.Fatalf("gameTrackID=%q", info.GameTrackID)
	}

	learn.SetTrack("track11_1", "Moorfeld, Crash Route")
	info2 := learn.Snapshot()
	if info2.TrackID == raceKey {
		t.Fatalf("crash must use distinct store key, both %q", raceKey)
	}
	if info2.GameTrackID != "track11_1" {
		t.Fatalf("gameTrackID after crash=%q", info2.GameTrackID)
	}
}

func TestPreviewAssetFollowsLayoutName(t *testing.T) {
	learn := NewLearner(nil)
	learn.SetPriorFS(fstest.MapFS{
		"track-previews/track11_1.png": &fstest.MapFile{Data: []byte("x")},
		"track-previews/track11_2.png": &fstest.MapFile{Data: []byte("x")},
	}, "track-previews")

	learn.SetTrack("track11_1", "Moorfeld, Race Route")
	if got := learn.Snapshot().PreviewAssetID; got != "track11_1" {
		t.Fatalf("race preview=%q", got)
	}
	learn.SetTrack("track11_1", "Moorfeld, Crash Route")
	if got := learn.Snapshot().PreviewAssetID; got != "track11_2" {
		t.Fatalf("crash preview=%q want track11_2", got)
	}
}
