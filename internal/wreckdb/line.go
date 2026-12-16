package wreckdb

import "math"

const (
	// Shared geometry scales (finish/spike polish + median step fallback).
	stallPathStep = 5.5
	// Drop vertices that reverse sharply (sawtooth / dual-rail crosstalk).
	spikeTurnMin = 1.85 // ~106°
)

// RibbonPoint is a world-space centerline sample.
type RibbonPoint struct {
	X, Y, Z float64
}

// RibbonPath is one grow-as-driven centerline (open or closed at S/F).
type RibbonPath struct {
	Points []RibbonPoint
	Closed bool
	Width  float64 // full ribbon width in world units
}

// minHitsForSession raises the draw floor with progressive confidence.
// Weak / unreforced bins stay in the DB for later reinforce but don't warp the ribbon.
func minHitsForSession(sessions int) int {
	switch {
	case sessions >= 100:
		return 8
	case sessions >= 50:
		return 5
	case sessions >= 25:
		return 3
	case sessions >= 10:
		return 2
	default:
		return 1
	}
}

func angleDelta(a, b float64) float64 {
	d := a - b
	for d > math.Pi {
		d -= 2 * math.Pi
	}
	for d < -math.Pi {
		d += 2 * math.Pi
	}
	if d < 0 {
		return -d
	}
	return d
}

// smoothCenterline kills lateral micro-wiggles that scallop a stroked ribbon.
func smoothCenterline(pts []RibbonPoint, passes int, closed bool) []RibbonPoint {
	if len(pts) < 3 || passes < 1 {
		return pts
	}
	out := append([]RibbonPoint(nil), pts...)
	n := len(out)
	for p := 0; p < passes; p++ {
		next := make([]RibbonPoint, n)
		for i := 0; i < n; i++ {
			if !closed && (i == 0 || i == n-1) {
				next[i] = out[i]
				continue
			}
			prev := out[(i-1+n)%n]
			cur := out[i]
			nxt := out[(i+1)%n]
			next[i] = RibbonPoint{
				X: 0.25*prev.X + 0.5*cur.X + 0.25*nxt.X,
				Y: cur.Y,
				Z: 0.25*prev.Z + 0.5*cur.Z + 0.25*nxt.Z,
			}
		}
		out = next
	}
	return out
}

// decimateRibbon drops points closer than minDist (always keeps both endpoints).
func decimateRibbon(pts []RibbonPoint, minDist float64) []RibbonPoint {
	if len(pts) < 3 || minDist < 1 {
		return pts
	}
	out := make([]RibbonPoint, 0, len(pts))
	out = append(out, pts[0])
	for i := 1; i < len(pts)-1; i++ {
		prev := out[len(out)-1]
		if math.Hypot(pts[i].X-prev.X, pts[i].Z-prev.Z) >= minDist {
			out = append(out, pts[i])
		}
	}
	last := pts[len(pts)-1]
	if math.Hypot(last.X-out[len(out)-1].X, last.Z-out[len(out)-1].Z) >= minDist*0.35 {
		out = append(out, last)
	} else if len(out) == 1 {
		// Short grow segment after bin-smooth — never collapse to a single point.
		out = append(out, last)
	} else {
		out[len(out)-1] = last
	}
	return out
}

// pathSpanXZ is the diagonal of a polyline bbox.
func pathSpanXZ(path []RibbonPoint) float64 {
	if len(path) < 2 {
		return 0
	}
	minX, maxX := path[0].X, path[0].X
	minZ, maxZ := path[0].Z, path[0].Z
	for _, p := range path[1:] {
		if p.X < minX {
			minX = p.X
		}
		if p.X > maxX {
			maxX = p.X
		}
		if p.Z < minZ {
			minZ = p.Z
		}
		if p.Z > maxZ {
			maxZ = p.Z
		}
	}
	return math.Hypot(maxX-minX, maxZ-minZ)
}

// stitchClosed snaps the seam at S/F so the loop joins cleanly (no jagged overlap).
func stitchClosed(pts []RibbonPoint) []RibbonPoint {
	if len(pts) < 3 {
		return pts
	}
	first, last := pts[0], pts[len(pts)-1]
	stitch := RibbonPoint{
		X: (first.X + last.X) / 2,
		Y: (first.Y + last.Y) / 2,
		Z: (first.Z + last.Z) / 2,
	}
	out := make([]RibbonPoint, len(pts)+1)
	copy(out, pts)
	out[0] = stitch
	out[len(pts)-1] = stitch
	out[len(pts)] = stitch // explicit close for stroke path
	return out
}

// medianPolylineStep is the median segment length of a centerline.
func medianPolylineStep(pts []RibbonPoint) float64 {
	if len(pts) < 2 {
		return stallPathStep
	}
	steps := make([]float64, 0, len(pts)-1)
	for i := 1; i < len(pts); i++ {
		steps = append(steps, math.Hypot(pts[i].X-pts[i-1].X, pts[i].Z-pts[i-1].Z))
	}
	for i := 1; i < len(steps); i++ {
		v := steps[i]
		j := i
		for j > 0 && steps[j-1] > v {
			steps[j] = steps[j-1]
			j--
		}
		steps[j] = v
	}
	return steps[len(steps)/2]
}

// removeSpikes drops vertices that reverse sharply (progress-bin dual-rail / crosstalk).
func removeSpikes(pts []RibbonPoint, closed bool) []RibbonPoint {
	if len(pts) < 4 {
		return pts
	}
	out := append([]RibbonPoint(nil), pts...)
	changed := true
	for pass := 0; pass < 4 && changed; pass++ {
		changed = false
		n := len(out)
		if n < 4 {
			break
		}
		next := make([]RibbonPoint, 0, n)
		for i := 0; i < n; i++ {
			if !closed && (i == 0 || i == n-1) {
				next = append(next, out[i])
				continue
			}
			prev := out[(i-1+n)%n]
			cur := out[i]
			nxt := out[(i+1)%n]
			d0 := math.Atan2(cur.X-prev.X, cur.Z-prev.Z)
			d1 := math.Atan2(nxt.X-cur.X, nxt.Z-cur.Z)
			legA := math.Hypot(cur.X-prev.X, cur.Z-prev.Z)
			legB := math.Hypot(nxt.X-cur.X, nxt.Z-cur.Z)
			// Sharp reverse on short legs → sawtooth tooth; drop the peak.
			if angleDelta(d0, d1) >= spikeTurnMin && legA < stallPathStep*3 && legB < stallPathStep*3 {
				changed = true
				continue
			}
			next = append(next, cur)
		}
		if len(next) < 2 {
			break
		}
		out = next
	}
	return out
}

func polylineLength(pts []RibbonPoint) float64 {
	n := 0.0
	for i := 1; i < len(pts); i++ {
		n += math.Hypot(pts[i].X-pts[i-1].X, pts[i].Z-pts[i-1].Z)
	}
	return n
}

func finishCenterline(pts []RibbonPoint, closed bool) []RibbonPoint {
	if len(pts) < 2 {
		return pts
	}
	span := pathSpanXZ(pts)
	chord := math.Hypot(pts[len(pts)-1].X-pts[0].X, pts[len(pts)-1].Z-pts[0].Z)
	// Loopy / hairpin geometry: light smooth so tips aren't collapsed into the chord.
	if !closed && span > chord*1.35 && span >= stallPathStep*3 {
		pts = decimateRibbon(pts, 4)
		pts = smoothCenterline(pts, 1, false)
		pts = removeSpikes(pts, false)
		return pts
	}
	// Keep sparse — dense points + thick paint = rectangular stamp caterpillar.
	med := medianPolylineStep(pts)
	sparse := 8.0
	if med > 0 && med < sparse {
		sparse = med * 1.35
		if sparse < 3 {
			sparse = 3
		}
	}
	// Short grow tips: don't over-decimate into a 2-point stub.
	if len(pts) < 10 {
		sparse = math.Min(sparse, 3.5)
	}
	orig := pts
	pts = decimateRibbon(pts, sparse)
	pts = smoothCenterline(pts, 3, closed)
	pts = removeSpikes(pts, closed)
	pts = smoothCenterline(pts, 2, closed)
	pts = decimateRibbon(pts, math.Max(sparse*0.85, 3))
	if len(pts) < 3 && len(orig) >= 3 {
		// Guarantee a drawable polyline (not a 2-pt rectangle stamp).
		mid := orig[len(orig)/2]
		pts = []RibbonPoint{orig[0], mid, orig[len(orig)-1]}
	}
	if closed {
		pts = stitchClosed(pts)
	}
	return pts
}

// splitTeleports splits only when spatial jump AND progress-bin gap (empty progress).
// Adjacent progress bins with a large XZ step (figure-8 crossover) stay connected.
func splitTeleports(pts []RibbonPoint, binIdx []int, maxJump float64, maxBinGap int) [][]RibbonPoint {
	if len(pts) < 2 {
		if len(pts) == 0 {
			return nil
		}
		return [][]RibbonPoint{pts}
	}
	if len(binIdx) != len(pts) {
		// Fallback: progress unknown — do not spatial-split (avoids bow-tie truncate).
		return [][]RibbonPoint{pts}
	}
	if maxBinGap < 1 {
		maxBinGap = 1
	}
	var segs [][]RibbonPoint
	cur := []RibbonPoint{pts[0]}
	for i := 1; i < len(pts); i++ {
		spatial := math.Hypot(pts[i].X-pts[i-1].X, pts[i].Z-pts[i-1].Z)
		gap := binIdx[i] - binIdx[i-1]
		if gap < 0 {
			gap = -gap
		}
		teleport := spatial > maxJump && gap > maxBinGap
		if teleport {
			if len(cur) >= 2 {
				segs = append(segs, cur)
			}
			cur = []RibbonPoint{pts[i]}
			continue
		}
		cur = append(cur, pts[i])
	}
	if len(cur) >= 2 {
		segs = append(segs, cur)
	}
	return segs
}
