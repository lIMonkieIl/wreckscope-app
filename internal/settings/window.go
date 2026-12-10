package settings

// Window bounds persisted in settings.json (DIP pixels).
const (
	WindowMinWidth      = 450
	WindowMinHeight     = 300
	WindowDefaultWidth  = 1280
	WindowDefaultHeight = 800
)

// WindowBounds is the last normal (non-minimised) window placement.
type WindowBounds struct {
	X         int  `json:"x"`
	Y         int  `json:"y"`
	Width     int  `json:"width"`
	Height    int  `json:"height"`
	Maximised bool `json:"maximised,omitempty"`
}

// DefaultWindowBounds is the first-run placement (position applied by the OS / Center).
func DefaultWindowBounds() WindowBounds {
	return WindowBounds{
		Width:  WindowDefaultWidth,
		Height: WindowDefaultHeight,
	}
}

// NormalizeWindowBounds clamps size to the app minimum and drops empty sizes.
func NormalizeWindowBounds(b WindowBounds) WindowBounds {
	if b.Width <= 0 || b.Height <= 0 {
		d := DefaultWindowBounds()
		b.Width, b.Height = d.Width, d.Height
	}
	if b.Width < WindowMinWidth {
		b.Width = WindowMinWidth
	}
	if b.Height < WindowMinHeight {
		b.Height = WindowMinHeight
	}
	return b
}

// Saved is true when width/height were persisted (first run leaves these zero).
func (b WindowBounds) Saved() bool {
	return b.Width > 0 && b.Height > 0
}

// ScreenWorkArea is the usable monitor rectangle used for on-screen clamping.
type ScreenWorkArea struct {
	X, Y, Width, Height int
}

// ClampWindowToScreens keeps size ≥ min, fits a work area, and pulls off-screen windows back.
func ClampWindowToScreens(b WindowBounds, screens []ScreenWorkArea) WindowBounds {
	b = NormalizeWindowBounds(b)
	if len(screens) == 0 {
		return b
	}

	work := screens[0]
	for _, s := range screens {
		if rectsOverlap(b.X, b.Y, b.Width, b.Height, s.X, s.Y, s.Width, s.Height) {
			work = s
			break
		}
	}

	if b.Width > work.Width {
		b.Width = work.Width
	}
	if b.Height > work.Height {
		b.Height = work.Height
	}
	b = NormalizeWindowBounds(b)

	// Title-bar strip that must remain visible on some screen.
	const visible = 48
	if !anyScreenShowsStrip(b, screens, visible) {
		b.X = work.X + max(0, (work.Width-b.Width)/2)
		b.Y = work.Y + max(0, (work.Height-b.Height)/2)
		return b
	}

	if b.X+visible > work.X+work.Width {
		b.X = work.X + work.Width - visible
	}
	if b.Y+visible > work.Y+work.Height {
		b.Y = work.Y + work.Height - visible
	}
	if b.X+b.Width < work.X+visible {
		b.X = work.X + visible - b.Width
	}
	if b.Y < work.Y {
		b.Y = work.Y
	}
	return b
}

func rectsOverlap(ax, ay, aw, ah, bx, by, bw, bh int) bool {
	return ax < bx+bw && ax+aw > bx && ay < by+bh && ay+ah > by
}

func anyScreenShowsStrip(b WindowBounds, screens []ScreenWorkArea, visible int) bool {
	stripH := visible
	if stripH > b.Height {
		stripH = b.Height
	}
	for _, s := range screens {
		if rectsOverlap(b.X, b.Y, b.Width, stripH, s.X, s.Y, s.Width, s.Height) {
			return true
		}
	}
	return false
}
