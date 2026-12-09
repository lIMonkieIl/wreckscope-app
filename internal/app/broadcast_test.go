package app

import (
	"encoding/json"
	"testing"
	"time"
)

func TestPublishSnapshotWakesSSEAndCachesFrame(t *testing.T) {
	app := New(lanTestAssets)
	ch := make(chan struct{}, 1)
	app.addSSEWake(ch)
	defer app.removeSSEWake(ch)

	app.publishSnapshot()

	select {
	case <-ch:
	case <-time.After(time.Second):
		t.Fatal("SSE wake not signaled")
	}

	frame := app.snapshotJSON()
	if len(frame) == 0 {
		t.Fatal("expected cached JSON frame")
	}
	var snap map[string]any
	if err := json.Unmarshal(frame, &snap); err != nil {
		t.Fatalf("frame JSON: %v", err)
	}
	if _, ok := snap["settings"]; !ok {
		t.Fatalf("snapshot missing settings: %v", snap)
	}

	// Latest-wins: a full buffer does not block publish.
	ch2 := make(chan struct{}, 1)
	ch2 <- struct{}{}
	app.addSSEWake(ch2)
	defer app.removeSSEWake(ch2)
	app.publishSnapshot() // must not block
}
