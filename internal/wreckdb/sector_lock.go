package wreckdb

import "math"

// solidSectorPath builds a lock-worthy centreline from published sections.
// Rejects fragmented multi-strip joins; prefers a closed (or near-closed) loop.
func solidSectorPath(secs []Section) (pts []RibbonPoint, width float64, closed bool, ok bool) {
	parts := make([]Section, 0, len(secs))
	for _, s := range secs {
		if len(s.Points) < 2 || polylineLength(s.Points) < 2 {
			continue
		}
		parts = append(parts, s)
	}
	if len(parts) == 0 {
		return nil, 0, false, false
	}
	// Too many pieces → mid-straight dual/fragment; wait for absorb.
	if len(parts) >= 3 {
		return nil, 0, false, false
	}
	if len(parts) == 2 {
		a, b := parts[0], parts[1]
		gap := sectionEndGap(a.Points, b.Points)
		// Parallel ghosts sit close sideways but ends don't form one loop.
		if gap > 55 {
			return nil, 0, false, false
		}
	}

	chain, width := stitchSectionsCentreline(parts)
	if len(chain) < 16 {
		return nil, 0, false, false
	}
	openLen := polylineLength(chain)
	if openLen < 150 {
		return nil, 0, false, false
	}
	gap := math.Hypot(
		chain[0].X-chain[len(chain)-1].X,
		chain[0].Z-chain[len(chain)-1].Z,
	)
	maxGap := math.Min(100, math.Max(25, openLen*0.12))
	closed = openLen > 50 && gap <= maxGap
	// Open fragment (long gap) is not solid enough to freeze sectors.
	if !closed && gap > math.Min(80, openLen*0.08) {
		return nil, 0, false, false
	}
	return chain, width, closed, true
}

func sectionEndGap(a, b []RibbonPoint) float64 {
	if len(a) < 2 || len(b) < 2 {
		return math.MaxFloat64
	}
	a0, a1 := a[0], a[len(a)-1]
	b0, b1 := b[0], b[len(b)-1]
	best := math.Hypot(a1.X-b0.X, a1.Z-b0.Z)
	for _, d := range []float64{
		math.Hypot(a1.X-b1.X, a1.Z-b1.Z),
		math.Hypot(a0.X-b1.X, a0.Z-b1.Z),
		math.Hypot(a0.X-b0.X, a0.Z-b0.Z),
	} {
		if d < best {
			best = d
		}
	}
	return best
}

func stitchSectionsCentreline(parts []Section) ([]RibbonPoint, float64) {
	type arm struct {
		pts []RibbonPoint
		w   float64
		len float64
	}
	arms := make([]arm, 0, len(parts))
	for _, s := range parts {
		arms = append(arms, arm{
			pts: append([]RibbonPoint(nil), s.Points...),
			w:   math.Max(3.5, s.Width),
			len: polylineLength(s.Points),
		})
	}
	// Longest seed, greedy end-stitch (mirrors UI pathFromRibbons).
	for i := 1; i < len(arms); i++ {
		if arms[i].len > arms[0].len {
			arms[0], arms[i] = arms[i], arms[0]
		}
	}
	chain := arms[0].pts
	width := arms[0].w
	unused := arms[1:]
	for len(unused) > 0 {
		head, tail := chain[0], chain[len(chain)-1]
		bestI, bestDist := 0, math.MaxFloat64
		bestRev, bestPre := false, false
		for i, u := range unused {
			a0, a1 := u.pts[0], u.pts[len(u.pts)-1]
			cands := []struct {
				d            float64
				rev, pre     bool
			}{
				{math.Hypot(tail.X-a0.X, tail.Z-a0.Z), false, false},
				{math.Hypot(tail.X-a1.X, tail.Z-a1.Z), true, false},
				{math.Hypot(head.X-a1.X, head.Z-a1.Z), false, true},
				{math.Hypot(head.X-a0.X, head.Z-a0.Z), true, true},
			}
			for _, c := range cands {
				if c.d < bestDist {
					bestDist, bestI = c.d, i
					bestRev, bestPre = c.rev, c.pre
				}
			}
		}
		next := unused[bestI]
		unused = append(unused[:bestI], unused[bestI+1:]...)
		pts := next.pts
		if bestRev {
			pts = reverseRibbonPoints(pts)
		}
		if bestPre {
			chain = append(pts, chain...)
		} else {
			chain = append(chain, pts...)
		}
		if next.w > width {
			width = next.w
		}
	}
	return dedupeRibbonJoins(chain), width
}

func reverseRibbonPoints(pts []RibbonPoint) []RibbonPoint {
	out := make([]RibbonPoint, len(pts))
	for i := range pts {
		out[len(pts)-1-i] = pts[i]
	}
	return out
}

func dedupeRibbonJoins(pts []RibbonPoint) []RibbonPoint {
	if len(pts) < 2 {
		return pts
	}
	out := []RibbonPoint{pts[0]}
	for i := 1; i < len(pts); i++ {
		prev := out[len(out)-1]
		if math.Hypot(pts[i].X-prev.X, pts[i].Z-prev.Z) > 0.35 {
			out = append(out, pts[i])
		}
	}
	if len(out) >= 2 {
		return out
	}
	return pts
}

// solidPathFromJourneys picks a long near-closed journey as sector lock path
// when published ribbons are still fragmented.
func solidPathFromJourneys(closedJ []*Journey, active map[int]*Journey) ([]RibbonPoint, float64, bool, bool) {
	bestPts := []RibbonPoint(nil)
	bestLen := 0.0
	consider := func(j *Journey) {
		if j == nil || len(j.Samples) < 24 {
			return
		}
		pts := make([]RibbonPoint, 0, len(j.Samples))
		for _, s := range j.Samples {
			pts = append(pts, RibbonPoint{X: s.X, Y: s.Y, Z: s.Z})
		}
		pts = dedupeRibbonJoins(pts)
		if len(pts) < 16 {
			return
		}
		openLen := polylineLength(pts)
		if openLen < 150 {
			return
		}
		gap := math.Hypot(pts[0].X-pts[len(pts)-1].X, pts[0].Z-pts[len(pts)-1].Z)
		if gap > math.Min(80, openLen*0.08) {
			return
		}
		if openLen > bestLen {
			bestLen = openLen
			bestPts = pts
		}
	}
	for _, j := range closedJ {
		consider(j)
	}
	for _, j := range active {
		consider(j)
	}
	if len(bestPts) < 16 {
		return nil, 0, false, false
	}
	return bestPts, 8, true, true
}

// nearestArcOnPath returns arc-length of closest point on path to (x,z).
// When hasHeading, prefer segments whose tangent aligns with travel (paperclip:
// reject the opposite parallel straight).
func nearestArcOnPath(pts []RibbonPoint, closed bool, x, z float64) float64 {
	return nearestArcOnPathHeading(pts, closed, x, z, 0, false)
}

func nearestArcOnPathHeading(pts []RibbonPoint, closed bool, x, z, heading float64, hasHeading bool) float64 {
	if len(pts) < 2 {
		return 0
	}
	bestScore := math.MaxFloat64
	bestArc := 0.0
	arc := 0.0
	hx, hz := math.Sin(heading), math.Cos(heading)
	segCount := len(pts) - 1
	if closed && len(pts) > 2 {
		segCount = len(pts)
	}
	for i := 0; i < segCount; i++ {
		a := pts[i]
		b := pts[(i+1)%len(pts)]
		abx, abz := b.X-a.X, b.Z-a.Z
		seg := math.Hypot(abx, abz)
		if seg < 1e-6 {
			continue
		}
		t := ((x-a.X)*abx + (z-a.Z)*abz) / (seg * seg)
		if t < 0 {
			t = 0
		} else if t > 1 {
			t = 1
		}
		px, pz := a.X+abx*t, a.Z+abz*t
		d := math.Hypot(x-px, z-pz)
		score := d
		if hasHeading {
			tx, tz := abx/seg, abz/seg
			dot := tx*hx + tz*hz
			if dot < 0 {
				score += 45 // opposite strand / anti-parallel
			} else {
				score += (1 - dot) * 10
			}
		}
		if score < bestScore {
			bestScore = score
			bestArc = arc + seg*t
		}
		if i < len(pts)-1 {
			arc += seg
		}
	}
	total := polylineLength(pts)
	if closed && len(pts) > 2 {
		total += math.Hypot(pts[0].X-pts[len(pts)-1].X, pts[0].Z-pts[len(pts)-1].Z)
	}
	if total > 0 {
		bestArc = math.Mod(bestArc, total)
		if bestArc < 0 {
			bestArc += total
		}
	}
	return bestArc
}
