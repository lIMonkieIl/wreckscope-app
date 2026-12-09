package app

import (
	"context"
	"time"
)

func (a *App) demoLoop(ctx context.Context) {
	if !a.demoFeaturesEnabled() {
		if a.engine.Mode() == "demo" {
			a.engine.SetMode("live")
			a.notify()
		}
		return
	}
	t := 0.0
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if a.engine.Mode() == "demo" {
				a.engine.DemoTick(t)
				a.notify()
				t += 0.1
			} else {
				t = 0
			}
		}
	}
}

func (a *App) emitLoop(ctx context.Context) {
	frame := time.NewTicker(33 * time.Millisecond)
	refresh := time.NewTicker(100 * time.Millisecond)
	defer frame.Stop()
	defer refresh.Stop()
	dirty := true
	for {
		select {
		case <-ctx.Done():
			return
		case <-a.signal:
			dirty = true
		case <-refresh.C:
			dirty = true
		case <-frame.C:
			if !dirty || a.wails == nil {
				continue
			}
			dirty = false
			a.wails.Event.Emit(EventTelemetry, a.engine.Snapshot())
		}
	}
}
