package wreckdb

import "math"

// publishQuality scores silhouette usefulness for promote-vs-hold.
// Prefers long continuous coverage and few fragments; penalises dual-strip sprawl.
func publishQuality(secs []Section) float64 {
	if len(secs) == 0 {
		return 0
	}
	span := 0.0
	n := 0
	closedN := 0
	hits := 0
	longest := 0.0
	for _, s := range secs {
		if len(s.Points) < 2 {
			continue
		}
		n++
		if s.Closed {
			closedN++
		}
		hits += s.Hits
		ln := polylineLength(s.Points)
		span += ln
		if ln > longest {
			longest = ln
		}
	}
	if n == 0 || span < 1 {
		return 0
	}
	cov := span / (span + 220.0)
	closedBonus := 0.0
	if closedN > 0 {
		closedBonus = 0.18
	} else if n == 1 {
		closedBonus = 0.05
	}
	frag := float64(n - 1)
	if frag < 0 {
		frag = 0
	}
	fragPenalty := math.Min(0.55, frag*0.16)
	// Continuity: longest piece should dominate total span (holes / multi-gap hurt).
	cont := longest / span
	if cont > 1 {
		cont = 1
	}
	hitScore := math.Min(1, float64(hits)/(float64(n)*12+1))
	q := 0.50*cov + 0.20*cont + closedBonus + 0.12*hitScore - fragPenalty
	if q < 0 {
		return 0
	}
	return q
}

// continuityRank: higher = more continuous (closed loop > single open > gapped pieces).
func continuityRank(secs []Section) float64 {
	n := 0
	span := 0.0
	longest := 0.0
	closed := false
	for _, s := range secs {
		if len(s.Points) < 2 {
			continue
		}
		n++
		ln := polylineLength(s.Points)
		span += ln
		if ln > longest {
			longest = ln
		}
		if s.Closed {
			closed = true
		}
	}
	if n == 0 || span < 1 {
		return 0
	}
	r := longest / span
	if closed && n == 1 {
		r += 0.35
	} else if n == 1 {
		r += 0.12
	} else {
		r -= math.Min(0.45, float64(n-1)*0.14)
	}
	if r < 0 {
		return 0
	}
	return r
}

// opensCoverageHoles: true when next leaves meaningful stretches of prev uncovered.
// This is what made sess 7/18 “delete the racing line” look like a promote.
func opensCoverageHoles(prev, next []Section) bool {
	if len(prev) == 0 || len(next) == 0 {
		return false
	}
	const sampleStep = 12.0
	const holeDist = 14.0
	miss, total := 0, 0
	for _, s := range prev {
		if len(s.Points) < 2 {
			continue
		}
		for _, p := range samplePolyline(s.Points, sampleStep) {
			total++
			if nearestSectionDist(next, p.X, p.Z) > holeDist {
				miss++
			}
		}
	}
	if total < 8 {
		return false
	}
	ratio := float64(miss) / float64(total)
	// C: refuse holey promotes sooner (oval missing-arc class).
	if ratio <= 0.08 {
		return false
	}
	// Expanding maps: old short spines can sit "inside" a new loop without being a hole.
	prevLen, nextLen := 0.0, 0.0
	for _, s := range prev {
		prevLen += polylineLength(s.Points)
	}
	for _, s := range next {
		nextLen += polylineLength(s.Points)
	}
	prevCont, nextCont := continuityRank(prev), continuityRank(next)
	// Clear continuity upgrade (short stub → closed loop) is never a hole.
	if nextLen > prevLen*1.15 && nextCont >= prevCont+0.05 {
		return false
	}
	// Mild growth with near-equal continuity — allow a bit more miss on old stub.
	if nextLen > prevLen*1.15 && nextCont >= prevCont-0.02 && ratio <= 0.20 {
		return false
	}
	return true
}

func samplePolyline(pts []RibbonPoint, step float64) []RibbonPoint {
	if len(pts) < 2 || step < 1 {
		return append([]RibbonPoint(nil), pts...)
	}
	out := []RibbonPoint{pts[0]}
	acc := 0.0
	for i := 1; i < len(pts); i++ {
		a, b := pts[i-1], pts[i]
		seg := math.Hypot(b.X-a.X, b.Z-a.Z)
		if seg < 1e-6 {
			continue
		}
		acc += seg
		for acc >= step {
			acc -= step
			t := 1 - acc/seg
			if t < 0 {
				t = 0
			}
			if t > 1 {
				t = 1
			}
			out = append(out, RibbonPoint{X: a.X + (b.X-a.X)*t, Y: a.Y + (b.Y-a.Y)*t, Z: a.Z + (b.Z-a.Z)*t})
		}
	}
	out = append(out, pts[len(pts)-1])
	return out
}

func nearestSectionDist(secs []Section, x, z float64) float64 {
	best := math.MaxFloat64
	for _, s := range secs {
		if len(s.Points) < 2 {
			continue
		}
		// Lateral distance to centreline, then subtract half-width so asphalt fill counts.
		d := nearestDistToPolyline(s.Points, x, z) - s.Width*0.5
		if d < 0 {
			d = 0
		}
		if d < best {
			best = d
		}
	}
	return best
}

func nearestDistToPolyline(pts []RibbonPoint, x, z float64) float64 {
	best := math.MaxFloat64
	for i := 1; i < len(pts); i++ {
		a, b := pts[i-1], pts[i]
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
		if d < best {
			best = d
		}
	}
	return best
}

// drivenCoverFraction: share of journey samples sitting under section asphalt.
func drivenCoverFraction(secs []Section, samples []RibbonPoint) float64 {
	if len(secs) == 0 || len(samples) == 0 {
		return 0
	}
	hit := 0
	for _, p := range samples {
		if nearestSectionDist(secs, p.X, p.Z) <= 1.5 {
			hit++
		}
	}
	return float64(hit) / float64(len(samples))
}

// drivenCoverClearlyBetter: next fills meaningful orphan driven asphalt without
// opening holes in last-good (Bonebreaker top-right / novel lobe class).
func drivenCoverClearlyBetter(prev, next []Section, samples []RibbonPoint) bool {
	if len(samples) < 24 || len(next) == 0 {
		return false
	}
	if opensCoverageHoles(prev, next) {
		return false
	}
	cp := drivenCoverFraction(prev, samples)
	cn := drivenCoverFraction(next, samples)
	if cn < cp+0.05 {
		return false
	}
	// Don't accept a cover gain that shatters continuity badly —
	// unless D multi-lobe / figure-8 bbox growth explains the fragment count.
	if continuityRank(next) < continuityRank(prev)-0.12 && !multiLobeCoverageUpgrade(prev, next) {
		return false
	}
	return true
}

// sectionUnionBBoxSpan: diagonal of union XZ bbox — detects new opposite lobe.
func sectionUnionBBoxSpan(secs []Section) float64 {
	minX, maxX := math.MaxFloat64, -math.MaxFloat64
	minZ, maxZ := math.MaxFloat64, -math.MaxFloat64
	any := false
	for _, s := range secs {
		for _, p := range s.Points {
			any = true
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
	}
	if !any {
		return 0
	}
	return math.Hypot(maxX-minX, maxZ-minZ)
}

// multiLobeCoverageUpgrade: D figure-8 explode is more fragmented by design.
// Still promote when centreline + bbox grow a lot and last-good isn't holed.
func multiLobeCoverageUpgrade(prev, next []Section) bool {
	if len(prev) == 0 || len(next) == 0 {
		return false
	}
	if opensCoverageHoles(prev, next) {
		return false
	}
	prevLen, nextLen := 0.0, 0.0
	for _, s := range prev {
		prevLen += polylineLength(s.Points)
	}
	for _, s := range next {
		nextLen += polylineLength(s.Points)
	}
	if prevLen < 40 || nextLen <= prevLen*1.25 {
		return false
	}
	prevSpan := sectionUnionBBoxSpan(prev)
	nextSpan := sectionUnionBBoxSpan(next)
	if prevSpan > 1 && nextSpan > prevSpan*1.30 {
		return true
	}
	// Exploded X: more pieces but much longer total asphalt.
	if len(next) > len(prev) && nextLen > prevLen*1.40 {
		return true
	}
	return false
}

// publishClearlyBetter: promote better ASAP; hold only against worse.
// Hard rule: never promote a more-gapped / holey map over a continuous last-good.
func publishClearlyBetter(prev, next []Section, sessions int) bool {
	if len(prev) == 0 {
		return true
	}
	if len(next) == 0 {
		return false
	}
	_ = sessions // progressive trust is elsewhere; display promote is quality-only.

	prevCont := continuityRank(prev)
	nextCont := continuityRank(next)
	prevLen, nextLen := 0.0, 0.0
	for _, s := range prev {
		prevLen += polylineLength(s.Points)
	}
	for _, s := range next {
		nextLen += polylineLength(s.Points)
	}
	holey := opensCoverageHoles(prev, next)
	lobeUp := multiLobeCoverageUpgrade(prev, next)
	// Never promote more-gapped / fragmented over a continuous last-good.
	// Dual-strip sprawl can be longer in total span — length alone must not win.
	// Exception: real multi-lobe / figure-8 growth (D).
	if nextCont < prevCont-0.06 && !lobeUp {
		return false
	}
	if holey {
		return false
	}
	// Prefer continuous last-good over a more fragmented candidate (dual/gap sprawl).
	if prevCont >= 0.85 && nextCont < prevCont-0.04 && len(next) > len(prev) && !lobeUp {
		return false
	}
	if lobeUp {
		return true
	}

	qp := publishQuality(prev)
	qn := publishQuality(next)
	// Promote as soon as clearly better (small epsilon avoids float thrash).
	if qn > qp+0.025 {
		return true
	}
	// Major coverage growth with equal-or-better continuity (new lobe / close the loop).
	if prevLen > 60 && nextLen > prevLen*1.18 && nextCont >= prevCont-0.02 {
		return true
	}
	return false
}

func cloneSections(secs []Section) []Section {
	if len(secs) == 0 {
		return nil
	}
	out := make([]Section, len(secs))
	for i := range secs {
		out[i] = Section{
			Points: append([]RibbonPoint(nil), secs[i].Points...),
			Closed: secs[i].Closed,
			Hits:   secs[i].Hits,
			Width:  secs[i].Width,
		}
	}
	return out
}
