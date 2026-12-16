package wreckdb

// cellKey indexes occupancy / graph cells in XZ.
type cellKey struct {
	CX, CZ int
}

// softSmoothOpen blends each interior point with neighbours (open polyline).
func softSmoothOpen(pts []RibbonPoint, passes int) []RibbonPoint {
	if len(pts) < 3 || passes < 1 {
		return pts
	}
	cur := append([]RibbonPoint(nil), pts...)
	for p := 0; p < passes; p++ {
		next := make([]RibbonPoint, len(cur))
		next[0] = cur[0]
		next[len(cur)-1] = cur[len(cur)-1]
		for i := 1; i < len(cur)-1; i++ {
			next[i] = RibbonPoint{
				X: 0.25*cur[i-1].X + 0.5*cur[i].X + 0.25*cur[i+1].X,
				Y: 0.25*cur[i-1].Y + 0.5*cur[i].Y + 0.25*cur[i+1].Y,
				Z: 0.25*cur[i-1].Z + 0.5*cur[i].Z + 0.25*cur[i+1].Z,
			}
		}
		cur = next
	}
	return cur
}
