package racefeed

import (
	"testing"
	"time"
)

func TestParticipantRacingGates(t *testing.T) {
	if !ParticipantRacing(2, true) || !ParticipantRacing(2, false) {
		t.Fatal("status Racing must always contribute")
	}
	if ParticipantRacing(3, true) || ParticipantRacing(1, true) || ParticipantRacing(8, true) {
		t.Fatal("finished/lobby/DNF must never contribute")
	}
	if !ParticipantRacing(0, true) {
		t.Fatal("unset status during SessionRacing should contribute (board lag)")
	}
	if ParticipantRacing(0, false) {
		t.Fatal("unset status outside session racing must not contribute")
	}
}

func TestCarsForTrackLearnIncludesBotsWhenHidden(t *testing.T) {
	e := New()
	s := e.Settings()
	s.HideBots = true
	if _, err := e.ApplySettings(s, nil); err != nil {
		t.Fatal(err)
	}

	now := time.Now()
	e.SetMode("demo")
	// Force session racing via DemoTick path isn't needed — MarkPacket style:
	e.mu.Lock()
	e.racing = true
	e.clockAt = now
	e.lastPacket = now
	e.mu.Unlock()

	e.UpdateInfo(0, "Human", "car01", "", false)
	e.UpdateInfo(1, "BotRival", "car02", "", true)
	e.UpdateMotion(0, 10, 0, 10, 20)
	e.UpdateMotion(1, 20, 0, 20, 20)
	e.UpdateBoard(0, 2, 1, 1, 100, -1, nil)
	e.UpdateBoard(1, 2, 2, 1, 100, -1, nil)

	ui := e.Snapshot().Cars
	learn := e.CarsForTrackLearn()
	if len(ui) != 1 {
		t.Fatalf("UI cars with HideBots want 1, got %d", len(ui))
	}
	if len(learn) != 2 {
		t.Fatalf("learn cars want 2 (human+bot), got %d", len(learn))
	}
	board := e.BoardForTrackLearn()
	if len(board) < 2 {
		t.Fatalf("board for learn want ≥2 slots, got %d", len(board))
	}
	if !board[0].HasLap || board[0].Lap != 1 {
		t.Fatalf("LearnBoard should expose lap from standings, got has=%v lap=%d", board[0].HasLap, board[0].Lap)
	}
}
