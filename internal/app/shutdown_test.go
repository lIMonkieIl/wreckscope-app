package app

import (
	"context"
	"embed"
	"testing"
	"time"

	wailsapp "github.com/wailsapp/wails/v3/pkg/application"
)

func TestStopBackgroundIsIdempotent(t *testing.T) {
	app := New(embed.FS{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := app.ServiceStartup(ctx, wailsapp.ServiceOptions{}); err != nil {
		t.Fatal(err)
	}
	app.StopBackground()
	app.StopBackground()
	done := make(chan struct{})
	go func() {
		_ = app.ServiceShutdown()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("ServiceShutdown hung after StopBackground")
	}
}
