package racefeed

import (
	"reflect"
	"testing"
	"time"

	"wreckscope/internal/settings"
)

func TestToggleMedicAssignNoCap(t *testing.T) {
	e := New()
	e.UpdateInfo(4, "Alpha", "car1", "", false)
	e.UpdateInfo(9, "Bravo", "car2", "", false)
	if got := e.Medics(); len(got) != 0 {
		t.Fatalf("start medics=%v", got)
	}
	if got := e.ToggleMedic(4); !reflect.DeepEqual(got, []int{4}) {
		t.Fatalf("assign 4: %v", got)
	}
	if got := e.ToggleMedic(9); !reflect.DeepEqual(got, []int{4, 9}) {
		t.Fatalf("assign 9: %v", got)
	}
	if got := e.ToggleMedic(4); !reflect.DeepEqual(got, []int{9}) {
		t.Fatalf("unmark 4: %v", got)
	}
	if got := e.ToggleMedic(-1); !reflect.DeepEqual(got, []int{9}) {
		t.Fatalf("invalid: %v", got)
	}
	if !reflect.DeepEqual(e.Snapshot().Medics, []int{9}) {
		t.Fatalf("snapshot=%v", e.Snapshot().Medics)
	}
	roster := e.Settings().Medics
	if len(roster) != 1 || roster[0].Name != "Bravo" || roster[0].MarkedAt == "" {
		t.Fatalf("roster=%+v", roster)
	}
	e.SetMode("demo")
	e.UpdateInfo(9, "Bravo", "car2", "", false)
	if !reflect.DeepEqual(e.Medics(), []int{9}) {
		t.Fatalf("persist across mode: %v", e.Medics())
	}
}

func TestToggleMedicPersistsAcrossRaceEpoch(t *testing.T) {
	e := New()
	_ = e.MarkPacket(0, true, false, 1000, 5000)
	e.UpdateInfo(2, "Sideways", "car3", "", false)
	e.ToggleMedic(2)
	if got := e.Medics(); !reflect.DeepEqual(got, []int{2}) {
		t.Fatalf("marked: %v", got)
	}
	_ = e.MarkPacket(0, true, false, 100, 100)
	if got := e.Medics(); len(got) != 0 {
		t.Fatalf("no slots until names return: %v", got)
	}
	e.UpdateInfo(7, "Sideways", "car3", "", false)
	if got := e.Medics(); !reflect.DeepEqual(got, []int{7}) {
		t.Fatalf("remapped by name after race: %v", got)
	}
}

func TestToggleMedicIgnoresUnnamed(t *testing.T) {
	e := New()
	if got := e.ToggleMedic(3); len(got) != 0 {
		t.Fatalf("unnamed: %v", got)
	}
}

func TestToggleMedicRefusesLocalDriver(t *testing.T) {
	e := New()
	e.UpdateInfo(4, "Monkie", "car1", "", false)
	e.UpdateInfo(9, "Bravo", "car2", "", false)
	e.UpdateLocalDriver(4, "Monkie")
	if got := e.ToggleMedic(4); len(got) != 0 {
		t.Fatalf("local assign refused: %v", got)
	}
	if got := e.ToggleMedic(9); !reflect.DeepEqual(got, []int{9}) {
		t.Fatalf("other still works: %v", got)
	}
	if len(e.Settings().Medics) != 1 || e.Settings().Medics[0].Name != "Bravo" {
		t.Fatalf("roster=%+v", e.Settings().Medics)
	}
}

func TestUnmarkMedicByName(t *testing.T) {
	e := New()
	e.UpdateInfo(1, "KartMan", "car1", "", false)
	e.ToggleMedic(1)
	if got := e.UnmarkMedic("KartMan"); len(got) != 0 {
		t.Fatalf("unmark: %v", got)
	}
	if len(e.Settings().Medics) != 0 {
		t.Fatalf("roster=%v", e.Settings().Medics)
	}
}

func TestMedicLastSeenUpdatesInSnapshot(t *testing.T) {
	clock := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	e := NewWithClock(func() time.Time { return clock })
	e.UpdateInfo(3, "Bishop", "car1", "", false)
	e.ToggleMedic(3)
	first := e.Settings().Medics[0].LastSeen
	clock = clock.Add(2 * time.Second)
	_ = e.Snapshot()
	second := e.Settings().Medics[0].LastSeen
	if second == first {
		t.Fatalf("lastSeen not updated: %s", second)
	}
	if !e.MedicsDirty() {
		t.Fatal("expected dirty after lastSeen touch")
	}
}

func TestAlwaysMedicRemapsWithoutUserRoster(t *testing.T) {
	if len(AlwaysMedicList) == 0 || AlwaysMedicList[0].Name == "" {
		t.Fatal("expected built-in always-medic")
	}
	name := AlwaysMedicList[0].Name
	e := New()
	_ = e.MarkPacket(0, true, false, 1000, 5000)
	e.UpdateInfo(5, name, "car1", "", false)
	if got := e.Medics(); !reflect.DeepEqual(got, []int{5}) {
		t.Fatalf("built-in slot: %v", got)
	}
	if len(e.Settings().Medics) != 0 {
		t.Fatalf("must not persist built-in: %+v", e.Settings().Medics)
	}
	_ = e.MarkPacket(0, true, false, 100, 100)
	if got := e.Medics(); len(got) != 0 {
		t.Fatalf("no slots until names return: %v", got)
	}
	e.UpdateInfo(12, name, "car1", "", false)
	if got := e.Medics(); !reflect.DeepEqual(got, []int{12}) {
		t.Fatalf("remapped built-in: %v", got)
	}
	snap := e.Snapshot()
	if len(snap.AlwaysMedics) == 0 || snap.AlwaysMedics[0].Name != name || snap.AlwaysMedics[0].Why == "" {
		t.Fatalf("snapshot alwaysMedics=%+v", snap.AlwaysMedics)
	}
}

func TestAlwaysMedicToggleDoesNotWipeOrPersist(t *testing.T) {
	name := AlwaysMedicList[0].Name
	e := New()
	e.UpdateInfo(2, name, "car1", "", false)
	if got := e.ToggleMedic(2); !reflect.DeepEqual(got, []int{2}) {
		t.Fatalf("toggle built-in still medic: %v", got)
	}
	if len(e.Settings().Medics) != 0 {
		t.Fatalf("roster=%+v", e.Settings().Medics)
	}
	// Stale user-roster copy of a built-in name is cleaned on toggle.
	e.settings.Medics = []settings.Medic{{Name: name, MarkedAt: "2026-01-01T00:00:00Z"}}
	if got := e.ToggleMedic(2); !reflect.DeepEqual(got, []int{2}) {
		t.Fatalf("still medic after cleanup: %v", got)
	}
	if len(e.Settings().Medics) != 0 {
		t.Fatalf("cleaned roster=%+v", e.Settings().Medics)
	}
	if got := e.UnmarkMedic(name); !reflect.DeepEqual(got, []int{2}) {
		t.Fatalf("unmark cannot clear built-in: %v", got)
	}
}
