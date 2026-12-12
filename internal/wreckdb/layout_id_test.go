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
