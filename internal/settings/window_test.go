package settings

import "testing"

func TestNormalizeWindowBounds(t *testing.T) {
	got := NormalizeWindowBounds(WindowBounds{Width: 100, Height: 50})
	if got.Width != WindowMinWidth || got.Height != WindowMinHeight {
		t.Fatalf("min clamp: %+v", got)
	}
	got = NormalizeWindowBounds(WindowBounds{})
	if got.Width != WindowDefaultWidth || got.Height != WindowDefaultHeight {
		t.Fatalf("defaults: %+v", got)
	}
}

func TestClampWindowToScreensPullsOffscreen(t *testing.T) {
	screens := []ScreenWorkArea{{X: 0, Y: 0, Width: 1920, Height: 1080}}
	got := ClampWindowToScreens(WindowBounds{X: 5000, Y: 5000, Width: 800, Height: 600}, screens)
	if got.X < 0 || got.Y < 0 || got.X >= 1920 || got.Y >= 1080 {
		t.Fatalf("still off-screen: %+v", got)
	}
	if got.Width < WindowMinWidth || got.Height < WindowMinHeight {
		t.Fatalf("below min: %+v", got)
	}
}

func TestClampWindowToScreensShrinksToWorkArea(t *testing.T) {
	screens := []ScreenWorkArea{{X: 0, Y: 0, Width: 800, Height: 500}}
	got := ClampWindowToScreens(WindowBounds{X: 0, Y: 0, Width: 2000, Height: 1500}, screens)
	if got.Width > 800 || got.Height > 500 {
		t.Fatalf("not shrunk: %+v", got)
	}
}
