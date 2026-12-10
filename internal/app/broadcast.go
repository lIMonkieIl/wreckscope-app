package app

import (
	"encoding/json"
	"errors"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Desktop Wails stream name (must match JSONStream("telemetry") in the UI).
const StreamTelemetry = "telemetry"

// refreshSnapshotFrame marshals the engine Snapshot into latestFrame (no fan-out).
func (a *App) refreshSnapshotFrame() []byte {
	snap := a.engine.Snapshot()
	a.enrichTrackLearn(&snap)
	b, err := json.Marshal(snap)
	if err != nil {
		return nil
	}
	a.frameMu.Lock()
	a.latestFrame = b
	a.frameMu.Unlock()
	return b
}

// publishSnapshot marshals once and fans out to desktop Streams (TrySend,
// latest-wins drop) and LAN SSE wake channels (buffered signal, latest-wins).
func (a *App) publishSnapshot() {
	b := a.refreshSnapshotFrame()
	if len(b) == 0 {
		return
	}

	a.streamMu.Lock()
	conns := make([]*application.StreamConn, 0, len(a.streams))
	for c := range a.streams {
		conns = append(conns, c)
	}
	a.streamMu.Unlock()
	for _, c := range conns {
		// Fresh slice per TrySend: Send/TrySend take ownership of the buffer.
		payload := append([]byte(nil), b...)
		if err := c.TrySend(payload); err != nil &&
			!errors.Is(err, application.ErrStreamFull) &&
			!errors.Is(err, application.ErrStreamClosed) {
			continue
		}
	}

	a.sseMu.Lock()
	for ch := range a.sseWake {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	a.sseMu.Unlock()
}

func (a *App) snapshotJSON() []byte {
	a.frameMu.Lock()
	defer a.frameMu.Unlock()
	if len(a.latestFrame) == 0 {
		return nil
	}
	return append([]byte(nil), a.latestFrame...)
}

func (a *App) addStream(c *application.StreamConn) {
	a.streamMu.Lock()
	defer a.streamMu.Unlock()
	if a.streams == nil {
		a.streams = map[*application.StreamConn]struct{}{}
	}
	a.streams[c] = struct{}{}
}

func (a *App) removeStream(c *application.StreamConn) {
	a.streamMu.Lock()
	defer a.streamMu.Unlock()
	delete(a.streams, c)
}

func (a *App) addSSEWake(ch chan struct{}) {
	a.sseMu.Lock()
	defer a.sseMu.Unlock()
	if a.sseWake == nil {
		a.sseWake = map[chan struct{}]struct{}{}
	}
	a.sseWake[ch] = struct{}{}
}

func (a *App) removeSSEWake(ch chan struct{}) {
	a.sseMu.Lock()
	defer a.sseMu.Unlock()
	delete(a.sseWake, ch)
}

func (a *App) handleTelemetryStream(c *application.StreamConn) {
	defer c.Close()
	a.addStream(c)
	defer a.removeStream(c)

	frame := a.snapshotJSON()
	if len(frame) == 0 {
		frame = append([]byte(nil), a.refreshSnapshotFrame()...)
	}
	if len(frame) > 0 {
		_ = c.TrySend(frame)
	}
	<-c.Context().Done()
}

func (a *App) registerTelemetryStream() {
	if a.wails == nil {
		return
	}
	a.wails.HandleStream(StreamTelemetry, a.handleTelemetryStream)
}

func (a *App) initBroadcast() {
	a.streamMu.Lock()
	if a.streams == nil {
		a.streams = map[*application.StreamConn]struct{}{}
	}
	a.streamMu.Unlock()
	a.sseMu.Lock()
	if a.sseWake == nil {
		a.sseWake = map[chan struct{}]struct{}{}
	}
	a.sseMu.Unlock()
}
