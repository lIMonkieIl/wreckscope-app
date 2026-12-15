package wreckdb

import "testing"

func TestLearnStoreIDDisambiguatesNames(t *testing.T) {
	a := LearnStoreID("track11_1", "Moorfeld, Race Route")
	b := LearnStoreID("track11_1", "Moorfeld, Crash Route")
	if a == "" || b == "" || a == b {
		t.Fatalf("expected distinct learn keys, got %q vs %q", a, b)
	}
	if LearnStoreID("track07_3", "") != "track07_3" {
		t.Fatal("empty name must keep raw id")
	}
}

func TestStickyLearnStoreIDNoMidSessionRemint(t *testing.T) {
	// Started under raw id; name fills in → keep raw (no sess wipe).
	id, remint := stickyLearnStoreID("track07_3", "track07_3", "", "track07_3", "Dirt Oval")
	if remint || id != "track07_3" {
		t.Fatalf("name fill-in remint=%v id=%q", remint, id)
	}
	// Empty-name blip while slugged → keep slug.
	race := LearnStoreID("track11_1", "Moorfeld, Race Route")
	id, remint = stickyLearnStoreID(race, "track11_1", "Moorfeld, Race Route", "track11_1", "")
	if remint || id != race {
		t.Fatalf("empty name blip remint=%v id=%q want %q", remint, id, race)
	}
	// Real layout switch Race→Crash → remint.
	crash := LearnStoreID("track11_1", "Moorfeld, Crash Route")
	id, remint = stickyLearnStoreID(race, "track11_1", "Moorfeld, Race Route", "track11_1", "Moorfeld, Crash Route")
	if !remint || id != crash {
		t.Fatalf("race→crash remint=%v id=%q want %q", remint, id, crash)
	}
}

func TestSetTrackNameFillInKeepsSession(t *testing.T) {
	learn := NewLearner(nil)
	learn.SetTrack("track07_3", "")
	learn.sessionCount = 4
	key := learn.Snapshot().TrackID
	learn.SetTrack("track07_3", "Some Oval")
	info := learn.Snapshot()
	if info.TrackID != key {
		t.Fatalf("name fill-in reminted %q → %q", key, info.TrackID)
	}
	if info.SessionCount != 4 {
		t.Fatalf("sessionCount wiped to %d", info.SessionCount)
	}
	if info.TrackName != "Some Oval" {
		t.Fatalf("trackName=%q", info.TrackName)
	}
}

func TestPreviewAssetIDPicksCrashSibling(t *testing.T) {
	has := func(id string) bool {
		switch id {
		case "track11_1", "track11_2", "track11":
			return true
		default:
			return false
		}
	}
	got := PreviewAssetID("track11_1", "Moorfeld, Crash Route", has)
	if got != "track11_2" {
		t.Fatalf("crash route preview want track11_2 got %q", got)
	}
	got = PreviewAssetID("track11_1", "Moorfeld, Race Route", has)
	if got != "track11_1" {
		t.Fatalf("race route preview want track11_1 got %q", got)
	}
}

func TestPreviewAssetIDReverse(t *testing.T) {
	has := func(id string) bool {
		return id == "track02_1" || id == "track02_1_rev"
	}
	got := PreviewAssetID("track02_1", "Savolax Main Circuit Reverse", has)
	if got != "track02_1_rev" {
		t.Fatalf("reverse preview want track02_1_rev got %q", got)
	}
}
