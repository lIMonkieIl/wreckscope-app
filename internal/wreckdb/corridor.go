package wreckdb

import (
	"math"
	"sort"
)

// Proper learn road from current telemetry:
//   journeys → occupancy corridor (asphalt strip) → centreline + dense-core width → ribbons.
// Trails only prove samples exist; width hugs the dense racing core, not outer fence runoff.
// Must work on oval, figure-8, custom — any layout journeys cover. No track-id hacks.
// Product rule (e1): asphalt ⇔ live trail / pack evidence on the racing line — never empty invent.

const (
	occCellSize           = 3.0  // finer than graph cells — keep coverage continuous
	occMinComponent       = 12   // cells
	corridorMaxWidth      = 11.5 // asphalt-strip paint safety (minimap stroke; was 13.5)
	corridorMinWidth      = 2.0  // paint safety only when pack empty
	corridorCoverPad      = 1.06 // light pad — avoid fence-blob inflation (was 1.12)
	corridorLatPercentile = 0.78 // dense racing core (minimap-like; was 0.84)
	corridorLatPercentileHi = 0.84 // session promote still ≪ fence 0.92 (was 0.89)
	corridorLatReject     = 5.5  // metres — drop runoff / outer-fence laterals (was 7)
	corridorCollapseDist  = 5.2  // tight double-strip only; wider pinches open via X-split
	corridorGhostAbsorb   = 14.0 // mean-nearest under this → stacked same-asphalt ghost (was 11; residual dual oval)
	corridorJoinSnap      = 52.0 // lobe↔straight / oval end snaps (was 40; half-oval gaps)
	// Paperclip long arms: end-to-end collinear gaps often exceed join snap.
	corridorCollinearGap = 95.0
	corridorCollinearCos = 0.85 // same-way end tangents (reject opposite parallel)
	// Driven samples farther than this from every section → orphan run (oval gap / lobe).
	corridorOrphanDist = 9.5
	corridorOrphanMinLen = 22.0 // metres of uncovered journey before we force cover (was 35)
	// e1: second pass — racing-line holes just outside fill (not only far orphans).
	corridorOutsideFillDist = 2.0
	corridorOutsideFillMinLen = 12.0
	// Invent-tighten: bridge chords need pack evidence (no grey through empty grass).
	bridgeEvidenceLat  = 6.5  // metres — near chord midpoints
	bridgeEvidenceFrac = 0.50 // fraction of interior chord samples that must see driven hits
	// e2: final silhouette must hug live trails — trim invent, cover dense holes.
	trailHugTrimLat    = 7.0  // centreline vertex without pack within this → drop
	trailHugMinKeepLen = 14.0 // metres — drop trimmed crumbs
	occPaintMaxSeg     = 18.0 // occupancy paintSegment max (no jump-chord invent)
)

type occCell struct {
	X, Y, Z float64
	Hits    int
	key     cellKey
}

func occKey(x, z float64) cellKey {
	return cellKey{
		CX: int(math.Floor(x / occCellSize)),
		CZ: int(math.Floor(z / occCellSize)),
	}
}

// corridorRoad: primary learn emit — asphalt corridor from all journeys.
func corridorRoad(journeys []*Journey, sessions int) []Section {
	usable := filterUsableJourneys(journeys)
	if len(usable) < consensusMinJourneys {
		return nil
	}
	ground, elevated := partitionElevBands(usable)
	primary := ground
	if len(primary) < consensusMinJourneys {
		primary = usable
	}
	out := corridorLayer(primary, sessions)
	if len(elevated) >= consensusMinJourneys && len(ground) >= consensusMinJourneys {
		for _, es := range corridorLayer(elevated, sessions) {
			dup := false
			for _, m := range out {
				if sectionOverlapsCorridor(m.Points, es.Points) && !elevLayerDistinct(m.Points, es.Points) {
					dup = true
					break
				}
			}
			if !dup {
				out = append(out, es)
			}
		}
	}
	// Pack corridor: median spine + dense-core width. Explode bow-ties AFTER stitch
	// so we don't rejoin X arms; elev layers stay separate (no absorb chain).
	// Bridge/fuse/extend after stitch — helpers existed but were unwired (oval gaps).
	samples := samplesFromJourneys(usable)
	out = dedupeOverlappingSections(out)
	out = coverSectionsWithSamples(out, samples, sessions)
	out = alignSectionsToPackMedian(out, samples)
	out = stitchContinuousCorridors(out, corridorJoinSnap, samples)
	out = bridgeCollinearArmGaps(out, corridorCollinearGap, samples)
	out = bridgeOpenSectionJoins(out, corridorJoinSnap)
	out = fuseMultiWayJunctions(out, corridorJoinSnap*0.55)
	out = extendEndsAlongNeighbour(out, 8.0) // soft join: overlap paint at lobe↔straight (harsh join)
	out = stitchContinuousCorridors(out, corridorJoinSnap, samples) // re-merge after snaps
	out = bridgeCollinearArmGaps(out, corridorCollinearGap, samples)
	// Curve gaps: joinSnap only (not 1.25×) + driven evidence veto (invent-tighten).
	// e1: when straight chord is empty, sealAlongDrivenPack follows live trails instead.
	out = bridgeNearEndGaps(out, corridorJoinSnap, samples)
	out = absorbParallelGhostSections(out) // kill dual parallel oval strips
	out = closeNearOpenRings(out, corridorJoinSnap, samples)
	out = explodeSelfCrossingSections(out) // open X / bridge bow-tie → lobes
	out = bridgeCollinearArmGaps(out, corridorCollinearGap, samples)
	out = bridgeNearEndGaps(out, corridorJoinSnap, samples)
	out = absorbParallelGhostSections(out) // again after X-split ghosts
	// Oval missing arcs / Bonebreaker lobes: force cover where cars drove but spine missed.
	out = bridgeOrphanDrivenRuns(out, usable, sessions)
	out = bridgeCollinearArmGaps(out, corridorCollinearGap, samples)
	out = bridgeNearEndGaps(out, corridorJoinSnap, samples)
	out = stitchContinuousCorridors(out, corridorJoinSnap, samples)
	out = closeNearOpenRings(out, corridorJoinSnap, samples) // seal near-closed oval after orphan stitch
	out = extendEndsAlongNeighbour(out, 8.0)
	// D: re-explode any bow-tie that stitch/orphan re-closed; never absorb crossing arms.
	out = explodeSelfCrossingSections(out)
	out = absorbParallelGhostSections(out)
	// e1: after X is stable — emit trail holes just outside fill (no wide re-stitch).
	out = bridgeOutsideFillRuns(out, usable, sessions)
	out = absorbParallelGhostSections(out)
	out = expandWidthToCoverPack(out, samples, sessions)
	// e2: silhouette = trail occupancy. Use ALL journey samples (incl. short trail runs).
	allPack := samplesFromJourneys(journeys)
	if len(allPack) < len(samples) {
		allPack = samples
	}
	out = hugTrailOccupancy(out, allPack, journeys, sessions)
	return out
}

// hugTrailOccupancy: product rule — asphalt only where live trails/pack exist, and
// everywhere dense trails exist. Trim invent chords/spurs; emit cover for holes.
func hugTrailOccupancy(secs []Section, samples []RibbonPoint, journeys []*Journey, sessions int) []Section {
	if len(secs) == 0 || len(samples) < 4 {
		return secs
	}
	out := trimCentrelineToPack(secs, samples)
	// Cover dense trail holes — include short journeys (live trails Monkie sees).
	out = bridgeTrailHoles(out, journeys, samples, sessions)
	out = bridgeNearEndGaps(out, corridorJoinSnap, samples)
	out = absorbParallelGhostSections(out)
	out = expandWidthToCoverPack(out, samples, sessions)
	// Second trim after width/joins — kill any empty mid that reappeared.
	out = trimCentrelineToPack(out, samples)
	out = absorbParallelGhostSections(out)
	out = expandWidthToCoverPack(out, samples, sessions)
	return out
}

// bridgeTrailHoles: emit sections for contiguous trail samples outside asphalt fill.
// Unlike orphan, does not require graphCellSize*8 journey length — short dense
// trail runs still get asphalt (e2 hug).
func bridgeTrailHoles(secs []Section, journeys []*Journey, samples []RibbonPoint, sessions int) []Section {
	if len(samples) < 8 {
		return secs
	}
	out := make([]Section, len(secs))
	copy(out, secs)
	added := 0
	// Prefer journey order (racing-line continuity); fall back to raw pack chain.
	cands := make([]*Journey, 0, len(journeys)+1)
	for _, j := range journeys {
		if j != nil && len(j.Samples) >= 4 {
			cands = append(cands, j)
		}
	}
	for _, j := range cands {
		pts := journeyRibbonDense(j)
		if len(pts) < graphMinSection {
			continue
		}
		for _, run := range orphanDrivenRuns(out, pts, 1.25) {
			if len(run) < graphMinSection || polylineLength(run) < 8 {
				continue
			}
			// Must be backed by pack (live trails) — never invent.
			hit := 0
			for _, p := range run {
				if nearestPriorDist(samples, p.X, p.Z) <= trailHugTrimLat {
					hit++
				}
			}
			if float64(hit)/float64(len(run)) < bridgeEvidenceFrac {
				continue
			}
			run = softSmoothOpen(decimateRibbon(run, 1.2), 1)
			if len(run) < graphMinSection {
				continue
			}
			w := coverEnvelopeWidth(run, run, 8, sessions)
			if w < corridorMinWidth+1 {
				w = 8
			}
			out = append(out, Section{
				Points: run,
				Closed: false,
				Width:  w,
				Hits:   maxInt(4, len(run)/4),
			})
			added++
		}
	}
	if added == 0 {
		return secs
	}
	return out
}

// trimCentrelineToPack: drop centreline vertices with no nearby trail pack; split
// into open arcs. Removes white asphalt through empty grass / invented spurs.
func trimCentrelineToPack(secs []Section, samples []RibbonPoint) []Section {
	if len(secs) == 0 || len(samples) < 4 {
		return secs
	}
	out := make([]Section, 0, len(secs)+2)
	for _, s := range secs {
		parts := splitCentrelineByPack(s.Points, samples, trailHugTrimLat)
		for _, pts := range parts {
			if len(pts) < graphMinSection || polylineLength(pts) < trailHugMinKeepLen {
				continue
			}
			ns := Section{
				Points: pts,
				Closed: false,
				Hits:   s.Hits,
				Width:  s.Width,
			}
			// Re-close only when ends nearly meet AND pack backs the close chord.
			if len(pts) >= 28 {
				a, b := pts[0], pts[len(pts)-1]
				d := math.Hypot(a.X-b.X, a.Z-b.Z)
				canClose := d <= corridorJoinSnap*0.55
				if canClose && d >= 1.5 {
					canClose = chordHasDrivenEvidence(a, b, samples)
					var mid []RibbonPoint
					if canClose {
						mid = bridgePoints(a, b, d)
					} else if m, ok := packPolylineBetween(a, b, samples); ok {
						mid, canClose = m, true
					}
					if canClose && len(mid) > 0 {
						pts = append(append([]RibbonPoint(nil), pts...), mid...)
					}
				}
				if canClose {
					pts = append(pts, pts[0])
					ns.Points = pts
					ns.Closed = true
				}
			}
			out = append(out, ns)
		}
	}
	if len(out) == 0 {
		return secs // never wipe the whole map on a bad pack sample set
	}
	return out
}

// splitCentrelineByPack: maximal runs whose vertices sit near trail pack.
func splitCentrelineByPack(pts []RibbonPoint, samples []RibbonPoint, maxLat float64) [][]RibbonPoint {
	if len(pts) < 2 {
		return nil
	}
	// Drop duplicate close vertex for closed rings.
	if len(pts) >= 3 {
		a, b := pts[0], pts[len(pts)-1]
		if math.Hypot(a.X-b.X, a.Z-b.Z) < 0.5 {
			pts = pts[:len(pts)-1]
		}
	}
	var runs [][]RibbonPoint
	var cur []RibbonPoint
	flush := func() {
		if len(cur) >= graphMinSection {
			runs = append(runs, cur)
		}
		cur = nil
	}
	for _, p := range pts {
		if nearestPriorDist(samples, p.X, p.Z) <= maxLat {
			cur = append(cur, p)
		} else {
			flush()
		}
	}
	flush()
	return runs
}

// chordHasDrivenEvidence: true when the open chord a→b is backed by pack samples
// (occupancy / live-trail evidence). Empty grass/void → false — do not invent asphalt.
func chordHasDrivenEvidence(a, b RibbonPoint, samples []RibbonPoint) bool {
	gap := math.Hypot(a.X-b.X, a.Z-b.Z)
	if gap < 1.5 {
		return true // trivial touch — no invented span
	}
	if len(samples) < 4 {
		return false
	}
	n := int(gap/occCellSize) + 1
	if n < 3 {
		n = 3
	}
	if n > 28 {
		n = 28
	}
	hit, total := 0, 0
	for i := 1; i < n; i++ { // skip endpoints (already on section ends)
		t := float64(i) / float64(n)
		x := a.X*(1-t) + b.X*t
		z := a.Z*(1-t) + b.Z*t
		total++
		if nearestPriorDist(samples, x, z) <= bridgeEvidenceLat {
			hit++
		}
	}
	if total == 0 {
		return false
	}
	return float64(hit)/float64(total) >= bridgeEvidenceFrac
}

// packPolylineBetween: mid centreline from live trail/pack samples between a and b.
// Used when the straight chord is empty but cars drove a curve/arc through the gap.
// Empty void → false (invent-tighten preserved).
func packPolylineBetween(a, b RibbonPoint, samples []RibbonPoint) ([]RibbonPoint, bool) {
	gap := math.Hypot(a.X-b.X, a.Z-b.Z)
	if gap < 3 || gap > corridorCollinearGap {
		return nil, false
	}
	if len(samples) < 8 {
		return nil, false
	}
	abx, abz := b.X-a.X, b.Z-a.Z
	abulge := math.Max(bridgeEvidenceLat*1.25, gap*0.40)
	type hit struct {
		t float64
		p RibbonPoint
	}
	hits := make([]hit, 0, 32)
	for _, p := range samples {
		t := ((p.X-a.X)*abx + (p.Z-a.Z)*abz) / (gap * gap)
		if t < 0.04 || t > 0.96 {
			continue
		}
		px := a.X + abx*t
		pz := a.Z + abz*t
		if math.Hypot(p.X-px, p.Z-pz) > abulge {
			continue
		}
		hits = append(hits, hit{t: t, p: p})
	}
	if len(hits) < 4 {
		return nil, false
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].t < hits[j].t })
	nBins := int(gap/occCellSize) + 1
	if nBins < 4 {
		nBins = 4
	}
	if nBins > 28 {
		nBins = 28
	}
	filled := make([]bool, nBins)
	for _, h := range hits {
		bi := int(h.t * float64(nBins))
		if bi < 0 {
			bi = 0
		}
		if bi >= nBins {
			bi = nBins - 1
		}
		filled[bi] = true
	}
	nFill := 0
	for _, f := range filled {
		if f {
			nFill++
		}
	}
	if float64(nFill)/float64(nBins) < bridgeEvidenceFrac {
		return nil, false
	}
	out := make([]RibbonPoint, 0, len(hits))
	lastT := -1.0
	for _, h := range hits {
		if len(out) > 0 && h.t-lastT < 0.04 {
			continue
		}
		out = append(out, h.p)
		lastT = h.t
	}
	if len(out) < 3 {
		return nil, false
	}
	return softSmoothOpen(decimateRibbon(out, 1.5), 1), true
}

// bridgeNearEndGaps joins open sections whose ends sit within maxGap even when
// tangents are slightly curved (oval smoke gaps). Never merges crossing arms.
// samples gates invent — empty chords are refused.
func bridgeNearEndGaps(secs []Section, maxGap float64, samples []RibbonPoint) []Section {
	if len(secs) < 2 || maxGap < 1 {
		return secs
	}
	out := make([]Section, len(secs))
	for i := range secs {
		out[i] = secs[i]
		out[i].Points = append([]RibbonPoint(nil), secs[i].Points...)
	}
	changed := true
	for changed {
		changed = false
		for i := 0; i < len(out); i++ {
			if out[i].Closed || len(out[i].Points) < 2 {
				continue
			}
			for j := i + 1; j < len(out); j++ {
				if out[j].Closed || len(out[j].Points) < 2 {
					continue
				}
				if elevLayerDistinct(out[i].Points, out[j].Points) {
					continue
				}
				if sectionsAreCrossingArms(out[i].Points, out[j].Points) {
					continue
				}
				if joined, ok := tryCollinearEndJoin(out[i].Points, out[j].Points, maxGap, samples); ok {
					out[i].Points = softSmoothOpen(joined, 1)
				} else {
					joined, ok := joinNearestEndsWithBridge(out[i].Points, out[j].Points, maxGap, samples)
					if !ok {
						continue
					}
					out[i].Points = softSmoothOpen(joined, 1)
				}
				out[i].Closed = false
				if out[j].Hits > out[i].Hits {
					out[i].Hits = out[j].Hits
				}
				if out[j].Width > out[i].Width {
					out[i].Width = out[j].Width
				}
				out = append(out[:j], out[j+1:]...)
				changed = true
				break
			}
			if changed {
				break
			}
		}
	}
	return out
}

// joinNearestEndsWithBridge connects two open polylines at their closest end pair
// when the gap is within maxGap (curve-friendly; weaker than collinear gate).
// Refuses chords without driven evidence (Bonebreaker empty horizontals).
func joinNearestEndsWithBridge(a, b []RibbonPoint, maxGap float64, samples []RibbonPoint) ([]RibbonPoint, bool) {
	if len(a) < 2 || len(b) < 2 || maxGap < 1 {
		return nil, false
	}
	type cand struct {
		pts []RibbonPoint
		gap float64
	}
	var best *cand
	consider := func(left, right []RibbonPoint) {
		if len(left) < 2 || len(right) < 2 {
			return
		}
		la, rb := left[len(left)-1], right[0]
		gap := math.Hypot(la.X-rb.X, la.Z-rb.Z)
		if gap > maxGap || gap < 0.35 {
			return
		}
		// Reject large lateral jump (opposite oval arm / dual strip).
		lt := endTangent(left, false)
		midX := (la.X + rb.X) * 0.5
		midZ := (la.Z + rb.Z) * 0.5
		along := (midX-la.X)*lt.x + (midZ-la.Z)*lt.z
		lat := math.Hypot(midX-la.X-lt.x*along, midZ-la.Z-lt.z*along)
		if lat > 10.0 {
			return
		}
		var mid []RibbonPoint
		if chordHasDrivenEvidence(la, rb, samples) {
			mid = bridgePoints(la, rb, gap)
		} else {
			// e1: straight chord empty — follow live trail pack through the gap.
			var ok bool
			mid, ok = packPolylineBetween(la, rb, samples)
			if !ok {
				return
			}
		}
		bridged := append(append([]RibbonPoint(nil), left...), mid...)
		bridged = append(bridged, right...)
		if best == nil || gap < best.gap {
			best = &cand{pts: bridged, gap: gap}
		}
	}
	consider(a, b)
	consider(a, reverseRibbonCopy(b))
	consider(reverseRibbonCopy(a), b)
	consider(reverseRibbonCopy(a), reverseRibbonCopy(b))
	consider(b, a)
	consider(b, reverseRibbonCopy(a))
	consider(reverseRibbonCopy(b), a)
	consider(reverseRibbonCopy(b), reverseRibbonCopy(a))
	if best == nil {
		return nil, false
	}
	return dedupeRibbonJoins(best.pts), true
}

// closeNearOpenRings: simple ovals whose ends nearly meet → closed (no X).
// Dense pack often leaves a small end-gap that stitch alone won't seal.
// e1: non-trivial close needs trail/pack evidence (no empty last→first invent).
func closeNearOpenRings(secs []Section, maxGap float64, samples []RibbonPoint) []Section {
	if maxGap < 1 {
		return secs
	}
	out := make([]Section, len(secs))
	copy(out, secs)
	for i := range out {
		if out[i].Closed || len(out[i].Points) < 28 {
			continue
		}
		if corridorHasCrossover(out[i].Points) {
			continue
		}
		a := out[i].Points[0]
		b := out[i].Points[len(out[i].Points)-1]
		d := math.Hypot(a.X-b.X, a.Z-b.Z)
		if d > maxGap {
			continue
		}
		pts := append([]RibbonPoint(nil), out[i].Points...)
		if d > 1.5 {
			var mid []RibbonPoint
			if chordHasDrivenEvidence(a, b, samples) {
				mid = bridgePoints(a, b, d)
			} else {
				var ok bool
				mid, ok = packPolylineBetween(a, b, samples)
				if !ok {
					continue // refuse invent close across empty grass
				}
			}
			if len(mid) > 0 {
				pts = append(pts, mid...)
			}
		}
		pts = append(pts, pts[0])
		out[i].Points = pts
		out[i].Closed = true
	}
	return out
}

// stitchContinuousCorridors: merge open sections whose ends meet into one road
// so the centre doesn't split into detached segments on zoom.
// samples veto empty invent chords.
func stitchContinuousCorridors(secs []Section, joinDist float64, samples []RibbonPoint) []Section {
	if len(secs) < 2 {
		return secs
	}
	if joinDist < 1 {
		joinDist = corridorJoinSnap
	}
	out := make([]Section, len(secs))
	for i := range secs {
		out[i] = secs[i]
		out[i].Points = append([]RibbonPoint(nil), secs[i].Points...)
	}
	changed := true
	for changed {
		changed = false
		for i := 0; i < len(out); i++ {
			if out[i].Closed || len(out[i].Points) < 2 {
				continue
			}
			for j := i + 1; j < len(out); j++ {
				if out[j].Closed || len(out[j].Points) < 2 {
					continue
				}
				if elevLayerDistinct(out[i].Points, out[j].Points) {
					continue
				}
				// D: never stitch/collinear-rejoin X / opposite lobes (undoes explode).
				if sectionsAreCrossingArms(out[i].Points, out[j].Points) {
					continue
				}
				// Prefer collinear end-bridge (inserts mid points) when ends nearly meet.
				if joined, ok := tryCollinearEndJoin(out[i].Points, out[j].Points, joinDist, samples); ok {
					out[i].Points = softSmoothOpen(joined, 1)
					out[i].Closed = false
					if out[j].Hits > out[i].Hits {
						out[i].Hits = out[j].Hits
					}
					if out[j].Width > out[i].Width {
						out[i].Width = out[j].Width
					}
					out = append(out[:j], out[j+1:]...)
					changed = true
					break
				}
				endGap := nearestEndGap(out[i].Points, out[j].Points)
				if endGap > joinDist {
					continue
				}
				// Non-trivial gap needs driven evidence (no empty concatenate invent).
				if endGap >= 1.5 && !endsHaveDrivenEvidence(out[i].Points, out[j].Points, samples) {
					continue
				}
				joined := concatenateNearPolylines(out[i].Points, out[j].Points, joinDist)
				// Only accept if we actually connected (length ≈ sum) or ends were near.
				li, lj := polylineLength(out[i].Points), polylineLength(out[j].Points)
				if polylineLength(joined) < (li+lj)*0.85 {
					continue
				}
				out[i].Points = softSmoothOpen(joined, 1)
				out[i].Closed = false
				if out[j].Hits > out[i].Hits {
					out[i].Hits = out[j].Hits
				}
				if out[j].Width > out[i].Width {
					out[i].Width = out[j].Width
				}
				out = append(out[:j], out[j+1:]...)
				changed = true
				break
			}
			if changed {
				break
			}
		}
	}
	return out
}

// endsHaveDrivenEvidence: closest end-pair chord has pack hits.
func endsHaveDrivenEvidence(a, b []RibbonPoint, samples []RibbonPoint) bool {
	if len(a) < 1 || len(b) < 1 {
		return false
	}
	bestGap := math.MaxFloat64
	var ba, bb RibbonPoint
	for _, ea := range []RibbonPoint{a[0], a[len(a)-1]} {
		for _, eb := range []RibbonPoint{b[0], b[len(b)-1]} {
			d := math.Hypot(ea.X-eb.X, ea.Z-eb.Z)
			if d < bestGap {
				bestGap = d
				ba, bb = ea, eb
			}
		}
	}
	return chordHasDrivenEvidence(ba, bb, samples)
}

// nearestEndGap is the smallest end-to-end distance across orientations.
func nearestEndGap(a, b []RibbonPoint) float64 {
	if len(a) < 1 || len(b) < 1 {
		return math.MaxFloat64
	}
	endsA := [2]RibbonPoint{a[0], a[len(a)-1]}
	endsB := [2]RibbonPoint{b[0], b[len(b)-1]}
	best := math.MaxFloat64
	for _, ea := range endsA {
		for _, eb := range endsB {
			d := math.Hypot(ea.X-eb.X, ea.Z-eb.Z)
			if d < best {
				best = d
			}
		}
	}
	return best
}

// expandWidthToCoverPack: remeasure to dense-core asphalt strip (not expand-to-fence).
// Always applies coverEnvelopeWidth so outer-exit fan / runoff cannot stick a fat prior.
func expandWidthToCoverPack(secs []Section, samples []RibbonPoint, sessions int) []Section {
	if len(secs) == 0 || len(samples) == 0 {
		return secs
	}
	out := make([]Section, len(secs))
	copy(out, secs)
	for i := range out {
		if len(out[i].Points) < 2 {
			continue
		}
		near := filterSamplesSameElev(out[i].Points, samplesNearSection(out[i].Points, samples, corridorLatReject))
		if len(near) < 4 {
			near = filterSamplesSameElev(out[i].Points, samples)
		}
		out[i].Width = coverEnvelopeWidth(out[i].Points, near, out[i].Width, sessions)
	}
	return out
}

// asphaltLatPercentile: start dense-core; nudge up with sessions (never back to fence p92).
func asphaltLatPercentile(sessions int) float64 {
	p := corridorLatPercentile
	if sessions >= 10 {
		return corridorLatPercentileHi
	}
	if sessions >= 5 {
		return (corridorLatPercentile + corridorLatPercentileHi) * 0.5 // ~0.815
	}
	if sessions >= 3 {
		return corridorLatPercentile + 0.02
	}
	return p
}

// extendEndsAlongNeighbour: after a T-snap, push the open end a few metres along
// the neighbour body so paint disks overlap at lobe↔straight corners (kills
// ghost-outline gaps when endpoints touch but approach angle leaves a hole).
func extendEndsAlongNeighbour(secs []Section, along float64) []Section {
	if len(secs) < 2 || along < 1 {
		return secs
	}
	out := make([]Section, len(secs))
	for i := range secs {
		out[i] = secs[i]
		if len(secs[i].Points) > 0 {
			out[i].Points = append([]RibbonPoint(nil), secs[i].Points...)
		}
	}
	for i := range out {
		if out[i].Closed || len(out[i].Points) < 2 {
			continue
		}
		var head, tail *RibbonPoint
		for _, end := range []int{0, len(out[i].Points) - 1} {
			p := out[i].Points[end]
			bestD := along + 4
			bestJ := -1
			for j := range out {
				if i == j || len(out[j].Points) < 2 {
					continue
				}
				if elevLayerDistinct(out[i].Points, out[j].Points) {
					continue
				}
				_, d := nearestPointOnPolyline(out[j].Points, p.X, p.Z)
				if d < bestD {
					bestD = d
					bestJ = j
				}
			}
			if bestJ < 0 || bestD > 1.5 {
				continue // not seated on a neighbour
			}
			q := walkAlongPolyline(out[bestJ].Points, p.X, p.Z, along)
			q.Y = p.Y
			qp := q
			if end == 0 {
				head = &qp
			} else {
				tail = &qp
			}
		}
		if head != nil {
			out[i].Points = append([]RibbonPoint{*head}, out[i].Points...)
		}
		if tail != nil {
			out[i].Points = append(out[i].Points, *tail)
		}
	}
	return out
}

// walkAlongPolyline: from the nearest point to (x,z), step ~dist along the path
// (prefer the farther-from-end direction so we push into the body).
func walkAlongPolyline(pts []RibbonPoint, x, z, dist float64) RibbonPoint {
	if len(pts) == 0 {
		return RibbonPoint{X: x, Z: z}
	}
	bestI := 0
	bestD := math.MaxFloat64
	for i, p := range pts {
		d := math.Hypot(p.X-x, p.Z-z)
		if d < bestD {
			bestD = d
			bestI = i
		}
	}
	// Prefer walking toward the midpoint of the neighbour (into the body).
	dir := 1
	if bestI > len(pts)/2 {
		dir = -1
	}
	travelled := 0.0
	cur := pts[bestI]
	for i := bestI; i+dir >= 0 && i+dir < len(pts); i += dir {
		nxt := pts[i+dir]
		seg := math.Hypot(nxt.X-cur.X, nxt.Z-cur.Z)
		if travelled+seg >= dist {
			t := (dist - travelled) / seg
			if t < 0 {
				t = 0
			}
			if t > 1 {
				t = 1
			}
			return RibbonPoint{
				X: cur.X*(1-t) + nxt.X*t,
				Y: cur.Y*(1-t) + nxt.Y*t,
				Z: cur.Z*(1-t) + nxt.Z*t,
			}
		}
		travelled += seg
		cur = nxt
	}
	return cur
}

// fuseMultiWayJunctions: cluster open ends within snap dist onto one shared XZ
// so lobe↔straight↔lobe meets as one junction (kills ghost outline gaps).
func fuseMultiWayJunctions(secs []Section, dist float64) []Section {
	if len(secs) < 2 || dist < 1 {
		return secs
	}
	type endRef struct{ si, pi int }
	var ends []endRef
	for i, s := range secs {
		if s.Closed || len(s.Points) < 2 {
			continue
		}
		ends = append(ends, endRef{i, 0}, endRef{i, len(s.Points) - 1})
	}
	if len(ends) < 2 {
		return secs
	}
	used := make([]bool, len(ends))
	for i := 0; i < len(ends); i++ {
		if used[i] {
			continue
		}
		cluster := []int{i}
		used[i] = true
		pi := secs[ends[i].si].Points[ends[i].pi]
		for j := i + 1; j < len(ends); j++ {
			if used[j] || ends[j].si == ends[i].si {
				continue
			}
			if elevLayerDistinct(secs[ends[i].si].Points, secs[ends[j].si].Points) {
				continue
			}
			pj := secs[ends[j].si].Points[ends[j].pi]
			if math.Hypot(pi.X-pj.X, pi.Z-pj.Z) > dist {
				continue
			}
			cluster = append(cluster, j)
			used[j] = true
		}
		if len(cluster) < 2 {
			continue
		}
		var sx, sz float64
		for _, ci := range cluster {
			p := secs[ends[ci].si].Points[ends[ci].pi]
			sx += p.X
			sz += p.Z
		}
		n := float64(len(cluster))
		mx, mz := sx/n, sz/n
		for _, ci := range cluster {
			e := ends[ci]
			y := secs[e.si].Points[e.pi].Y
			secs[e.si].Points[e.pi] = RibbonPoint{X: mx, Y: y, Z: mz}
		}
	}
	return secs
}

// explodeSelfCrossingSections: bow-tie / pinched ribbons → open arcs (iterate).
// D: prefer materializeSectionsFromSpine (neck + X split) before force-cut.
func explodeSelfCrossingSections(secs []Section) []Section {
	if len(secs) == 0 {
		return secs
	}
	cur := secs
	for pass := 0; pass < 5; pass++ {
		var next []Section
		stillXO := false
		for _, s := range cur {
			if len(s.Points) < graphMinSection {
				continue
			}
			w := s.Width
			if w < corridorMinWidth {
				w = corridorMinWidth
			}
			// Closed anti-parallel pinch must open even when splitAtCrossovers is shy.
			pinchedClosed := s.Closed && closedAntiParallelPinch(s.Points)
			hasXO := corridorHasCrossover(s.Points)
			// Closed Gerono/bow-tie often only shows junctions under circular sep —
			// open-mode corridorHasCrossover is shy; try materialize first.
			if !hasXO && !pinchedClosed {
				if s.Closed {
					mats := materializeSectionsFromSpine(s.Points, w, s.Hits, true)
					if len(mats) >= 2 {
						stillXO = true
						for _, m := range mats {
							if len(m.Points) < graphMinSection {
								continue
							}
							m.Closed = false // open arcs share the X; never leave a closed bow-tie
							if m.Width < w {
								m.Width = w
							}
							next = append(next, m)
						}
						continue
					}
				}
				next = append(next, s)
				continue
			}
			stillXO = true
			// Prefer proper X materialize (shared junction nodes) over crude force-cut.
			mats := materializeSectionsFromSpine(s.Points, w, s.Hits, s.Closed)
			if len(mats) >= 2 {
				for _, m := range mats {
					if len(m.Points) < graphMinSection {
						continue
					}
					m.Closed = false // open arcs share the X; never leave a closed bow-tie
					if m.Width < w {
						m.Width = w
					}
					next = append(next, m)
				}
				continue
			}
			parts := splitSectionOpenX(s.Points)
			if len(parts) < 2 {
				s.Closed = false
				next = append(next, s)
				continue
			}
			for _, arc := range parts {
				if len(arc) < graphMinSection {
					continue
				}
				next = append(next, Section{Points: arc, Closed: false, Hits: s.Hits, Width: w})
			}
		}
		if len(next) == 0 {
			return cur
		}
		cur = next
		if !stillXO {
			break
		}
	}
	// Final: never leave Closed=true on a self-cross.
	for i := range cur {
		if corridorHasCrossover(cur[i].Points) {
			cur[i].Closed = false
		}
	}
	return cur
}

func splitSectionOpenX(pts []RibbonPoint) [][]RibbonPoint {
	arcs, junctions := splitAtCrossovers(pts, false)
	arcs = mergeShortCorridorArcs(arcs, junctions)
	if len(junctions) > 0 && len(arcs) >= 2 {
		var out [][]RibbonPoint
		for _, arc := range arcs {
			if len(arc) < graphMinSection {
				continue
			}
			arc = snapArcToJunctions(arc, junctions)
			out = append(out, arc)
		}
		if len(out) >= 2 {
			return out
		}
	}
	a, b := forceCutAtClosestApproach(pts)
	var out [][]RibbonPoint
	if len(a) >= graphMinSection {
		out = append(out, a)
	}
	if len(b) >= graphMinSection {
		out = append(out, b)
	}
	return out
}

// forceCutAtClosestApproach: cut at the best mid-path self-meet (not open-path end seam).
func forceCutAtClosestApproach(pts []RibbonPoint) (a, b []RibbonPoint) {
	n := len(pts)
	if n < 24 {
		return pts, nil
	}
	tans := polylineTangents(pts)
	bestI, bestJ := -1, -1
	bestScore := -1.0
	minSep := crossoverMinSep
	if minSep < 8 {
		minSep = 8
	}
	endGuard := minSep
	if endGuard < 8 {
		endGuard = 8
	}
	for i := endGuard; i < n-endGuard; i++ {
		for j := i + minSep; j < n-endGuard; j++ {
			d := math.Hypot(pts[i].X-pts[j].X, pts[i].Z-pts[j].Z)
			if d > crossoverDist*1.25 {
				continue
			}
			// Need real length on both sides of the cut (true X), not a lap-end kiss.
			sideA := j - i
			sideB := n - sideA
			if sideA < n/5 || sideB < n/5 {
				continue
			}
			dot := tans[i][0]*tans[j][0] + tans[i][1]*tans[j][1]
			// Prefer tight + more perpendicular meets.
			score := (crossoverDist - d + 1) * (1.05 - math.Abs(dot))
			if score > bestScore {
				bestScore = score
				bestI, bestJ = i, j
			}
		}
	}
	if bestI < 0 {
		return pts, nil
	}
	mid := RibbonPoint{
		X: (pts[bestI].X + pts[bestJ].X) * 0.5,
		Y: (pts[bestI].Y + pts[bestJ].Y) * 0.5,
		Z: (pts[bestI].Z + pts[bestJ].Z) * 0.5,
	}
	// Between visits = one lobe loop; outside = the crossing corridor.
	lobe := append([]RibbonPoint{mid}, pts[bestI:bestJ+1]...)
	lobe = append(lobe, mid)
	rest := append([]RibbonPoint{mid}, pts[bestJ:]...)
	rest = append(rest, pts[:bestI+1]...)
	rest = append(rest, mid)
	rest = softSmoothOpen(decimateRibbon(rest, 1.5), 2)
	lobe = softSmoothOpen(decimateRibbon(lobe, 1.5), 2)
	// Recurse once if a piece still pinches.
	if corridorHasCrossover(rest) && len(rest) >= 32 {
		r1, r2 := forceCutAtClosestApproach(rest)
		if len(r2) >= graphMinSection {
			// Prefer the longer non-crossing piece as primary return; caller takes both.
			if !corridorHasCrossover(r1) {
				rest = r1
				if corridorHasCrossover(lobe) {
					lobe = r2
				}
			} else if !corridorHasCrossover(r2) {
				rest = r2
			}
		}
	}
	if corridorHasCrossover(lobe) && len(lobe) >= 32 {
		l1, l2 := forceCutAtClosestApproach(lobe)
		if len(l1) >= graphMinSection && !corridorHasCrossover(l1) {
			lobe = l1
		} else if len(l2) >= graphMinSection && !corridorHasCrossover(l2) {
			lobe = l2
		}
	}
	return rest, lobe
}

func samplesFromJourneys(journeys []*Journey) []RibbonPoint {
	var samples []RibbonPoint
	for _, j := range journeys {
		if j == nil {
			continue
		}
		for _, s := range decimateJourneySamples(j.Samples, 1.6) {
			samples = append(samples, RibbonPoint{X: s.X, Y: s.Y, Z: s.Z})
		}
	}
	return samples
}

func corridorLayer(usable []*Journey, sessions int) []Section {
	cells, samples := buildOccupancy(usable)
	if len(cells) < occMinComponent {
		return nil
	}
	comps := occupancyComponents(cells)
	var out []Section
	for _, comp := range comps {
		if len(comp) < occMinComponent {
			continue
		}
		compSamples := samplesInComponent(samples, comp)
		if len(compSamples) < graphMinSection {
			continue
		}
		// One continuous pack corridor per component: grow a journey spine until
		// it covers the full driven extent (incl. novel lobes like top-right).
		spine := packCoveringSpine(usable, comp, compSamples)
		if len(spine) < graphMinSection {
			continue
		}
		if !corridorHasCrossover(spine) {
			spine = collapseAntiParallelCorridors(spine, corridorCollapseDist)
		}
		spine = softSmoothOpen(removeSpikes(spine, false), 2)
		spine = softSmoothOpen(spine, 1)
		spine = decimateRibbon(spine, 1.0)
		if len(spine) < graphMinSection {
			continue
		}
		center, width, closed, hits := corridorGeometry(spine, compSamples, sessions)
		if len(center) < graphMinSection {
			continue
		}
		// Full component pack extents — not a skinny owned subset.
		width = coverEnvelopeWidth(center, compSamples, width, sessions)
		for _, sec := range corridorEmitSections(center, width, hits, closed, compSamples, sessions) {
			if len(sec.Points) < graphMinSection {
				continue
			}
			out = append(out, sec)
		}
	}
	return out
}

// packCoveringSpine: best journey through the component, then concatenate other
// journeys that still cover uncovered pack (missing lobes) into one continuous path.
func packCoveringSpine(journeys []*Journey, comp []cellKey, pack []RibbonPoint) []RibbonPoint {
	spines := corridorSpines(journeys, comp, pack, 4)
	if len(spines) == 0 {
		return nil
	}
	spine := append([]RibbonPoint(nil), spines[0]...)
	// Extra passes + lower hit floor: left-return / novel lobes after several laps
	// were left outside when outside≪pack/12 or bestHit<4.
	for pass := 0; pass < 6; pass++ {
		outside := packOutsideSpine(spine, pack, 10)
		if len(outside) < 6 {
			break
		}
		best := -1
		bestHit := 0
		for i := 1; i < len(spines); i++ {
			hit := 0
			for _, p := range outside {
				if nearestPriorDist(spines[i], p.X, p.Z) <= 10 {
					hit++
				}
			}
			if hit > bestHit {
				bestHit = hit
				best = i
			}
		}
		if best < 0 || bestHit < 3 {
			// Fall back: any usable journey covering outside pack.
			bestHit = 0
			var bestPts []RibbonPoint
			in := map[cellKey]bool{}
			for _, k := range comp {
				in[k] = true
			}
			for _, j := range journeys {
				pts := journeyRibbonDense(j)
				filtered := make([]RibbonPoint, 0, len(pts))
				for _, p := range pts {
					if in[occKey(p.X, p.Z)] {
						filtered = append(filtered, p)
					}
				}
				if len(filtered) < graphMinSection {
					continue
				}
				hit := 0
				for _, p := range outside {
					if nearestPriorDist(filtered, p.X, p.Z) <= 10 {
						hit++
					}
				}
				if hit > bestHit {
					bestHit = hit
					bestPts = filtered
				}
			}
			if bestHit < 3 || len(bestPts) < graphMinSection {
				break
			}
			spine = concatenateAlongTrailEvidence(spine, bestPts, corridorJoinSnap, pack)
			continue
		}
		spine = concatenateAlongTrailEvidence(spine, spines[best], corridorJoinSnap, pack)
	}
	// Leftover outside pack: order by nearest-neighbour along journeys and append.
	outside := packOutsideSpine(spine, pack, 10)
	if len(outside) >= 8 {
		extra := journeyPathCoveringPack(journeys, outside, 12)
		if len(extra) >= graphMinSection {
			spine = concatenateAlongTrailEvidence(spine, extra, corridorJoinSnap*1.6, pack)
		}
	}
	return spine
}

// concatenateAlongTrailEvidence: join spines only when the end gap has trail/pack
// evidence (straight or pack-path). Far empty jumps are refused — no invent chord.
func concatenateAlongTrailEvidence(a, b []RibbonPoint, maxJoin float64, samples []RibbonPoint) []RibbonPoint {
	if len(a) < 2 {
		return b
	}
	if len(b) < 2 {
		return a
	}
	endsA := [2]RibbonPoint{a[0], a[len(a)-1]}
	endsB := [2]RibbonPoint{b[0], b[len(b)-1]}
	type mode struct {
		gap       float64
		revB, pre bool
		ea, eb    RibbonPoint
	}
	best := mode{gap: maxJoin + 1}
	try := func(gap float64, rB, pr bool, x, y RibbonPoint) {
		if gap < best.gap {
			best = mode{gap: gap, revB: rB, pre: pr, ea: x, eb: y}
		}
	}
	try(math.Hypot(endsA[1].X-endsB[0].X, endsA[1].Z-endsB[0].Z), false, false, endsA[1], endsB[0])
	try(math.Hypot(endsA[1].X-endsB[1].X, endsA[1].Z-endsB[1].Z), true, false, endsA[1], endsB[1])
	try(math.Hypot(endsA[0].X-endsB[1].X, endsA[0].Z-endsB[1].Z), false, true, endsA[0], endsB[1])
	try(math.Hypot(endsA[0].X-endsB[0].X, endsA[0].Z-endsB[0].Z), true, true, endsA[0], endsB[0])
	if best.gap > maxJoin {
		// No near join — keep a; orphan/outside-fill will cover b's trails separately.
		return a
	}
	bb := append([]RibbonPoint(nil), b...)
	if best.revB {
		bb = reverseRibbon(bb)
	}
	var mid []RibbonPoint
	if best.gap >= 1.5 {
		if chordHasDrivenEvidence(best.ea, best.eb, samples) {
			mid = bridgePoints(best.ea, best.eb, best.gap)
		} else {
			var ok bool
			mid, ok = packPolylineBetween(best.ea, best.eb, samples)
			if !ok {
				return a
			}
		}
	}
	if best.pre {
		if len(mid) > 0 {
			return append(append(bb, mid...), a...)
		}
		return append(bb, a...)
	}
	out := append([]RibbonPoint(nil), a...)
	out = append(out, mid...)
	return append(out, bb...)
}

// journeyPathCoveringPack: densest journey subsequence that hits orphan pack cells.
func journeyPathCoveringPack(journeys []*Journey, pack []RibbonPoint, hitDist float64) []RibbonPoint {
	if len(pack) < 4 || len(journeys) == 0 {
		return nil
	}
	bestHit := 0
	var best []RibbonPoint
	for _, j := range journeys {
		pts := journeyRibbonDense(j)
		if len(pts) < graphMinSection {
			continue
		}
		// Keep points near orphan pack; drop long covered gaps mid-run by taking densest window.
		var kept []RibbonPoint
		for _, p := range pts {
			if nearestPriorDist(pack, p.X, p.Z) <= hitDist {
				kept = append(kept, p)
			}
		}
		if len(kept) < graphMinSection {
			continue
		}
		hit := 0
		for _, p := range pack {
			if nearestPriorDist(kept, p.X, p.Z) <= hitDist {
				hit++
			}
		}
		if hit > bestHit {
			bestHit = hit
			best = kept
		}
	}
	if bestHit < 4 || len(best) < graphMinSection {
		return nil
	}
	return softSmoothOpen(decimateRibbon(best, 1.2), 1)
}

func packOutsideSpine(spine, pack []RibbonPoint, dist float64) []RibbonPoint {
	if len(spine) < 2 {
		return pack
	}
	var out []RibbonPoint
	for _, p := range pack {
		if nearestPriorDist(spine, p.X, p.Z) > dist {
			out = append(out, p)
		}
	}
	return out
}

// concatenateNearPolylines: join b onto a at the closest end-pair so novel lobes
// become one continuous road (no second ghost ribbon).
func concatenateNearPolylines(a, b []RibbonPoint, maxJoin float64) []RibbonPoint {
	if len(a) < 2 {
		return b
	}
	if len(b) < 2 {
		return a
	}
	type cand struct {
		dist float64
		mode int // 0 a+b, 1 a+rev(b), 2 rev(a)+b → normalize to a then b
		revB bool
		pre  bool // b before a
	}
	endsA := [2]RibbonPoint{a[0], a[len(a)-1]}
	endsB := [2]RibbonPoint{b[0], b[len(b)-1]}
	best := cand{dist: maxJoin + 1}
	// a-end → b-start
	d := math.Hypot(endsA[1].X-endsB[0].X, endsA[1].Z-endsB[0].Z)
	if d < best.dist {
		best = cand{dist: d, revB: false, pre: false}
	}
	// a-end → b-end (reverse b)
	d = math.Hypot(endsA[1].X-endsB[1].X, endsA[1].Z-endsB[1].Z)
	if d < best.dist {
		best = cand{dist: d, revB: true, pre: false}
	}
	// a-start → b-end (b then a)
	d = math.Hypot(endsA[0].X-endsB[1].X, endsA[0].Z-endsB[1].Z)
	if d < best.dist {
		best = cand{dist: d, revB: false, pre: true}
	}
	// a-start → b-start (rev b then a)
	d = math.Hypot(endsA[0].X-endsB[0].X, endsA[0].Z-endsB[0].Z)
	if d < best.dist {
		best = cand{dist: d, revB: true, pre: true}
	}
	if best.dist > maxJoin {
		// Far lobe: still append — continuous corridor must include driven extent.
		bb := append([]RibbonPoint(nil), b...)
		if best.revB {
			bb = reverseRibbon(bb)
		}
		return append(append([]RibbonPoint(nil), a...), bb...)
	}
	bb := append([]RibbonPoint(nil), b...)
	if best.revB {
		bb = reverseRibbon(bb)
	}
	if best.pre {
		return append(bb, a...)
	}
	return append(append([]RibbonPoint(nil), a...), bb...)
}

func reverseRibbon(pts []RibbonPoint) []RibbonPoint {
	out := make([]RibbonPoint, len(pts))
	for i := range pts {
		out[len(pts)-1-i] = pts[i]
	}
	return out
}

// corridorEmitSections: one continuous pack corridor (median spine + pack width).
// X-split happens later in corridorRoad (after stitch) so lobes aren't rejoined.
func corridorEmitSections(center []RibbonPoint, width float64, hits int, closed bool, samples []RibbonPoint, sessions int) []Section {
	sec := polishCorridorSection(Section{Points: center, Closed: closed, Hits: hits, Width: width}, samples, sessions)
	if len(sec.Points) < graphMinSection {
		return nil
	}
	near := filterSamplesSameElev(sec.Points, samplesNearSection(sec.Points, samples, corridorLatReject))
	sec.Width = coverEnvelopeWidth(sec.Points, near, sec.Width, sessions)
	return []Section{sec}
}

// mergeShortCorridorArcs: fold tiny neck fragments into neighbours so X-split
// keeps full lobes instead of dropping sub-min arcs.
func mergeShortCorridorArcs(arcs [][]RibbonPoint, junctions []RibbonPoint) [][]RibbonPoint {
	if len(arcs) <= 2 {
		return arcs
	}
	minKeep := graphMinSection * 2
	changed := true
	for changed {
		changed = false
		var next [][]RibbonPoint
		i := 0
		for i < len(arcs) {
			a := arcs[i]
			if len(a) < minKeep && len(next) > 0 {
				prev := next[len(next)-1]
				next[len(next)-1] = append(prev[:len(prev):len(prev)], a[1:]...)
				changed = true
				i++
				continue
			}
			if len(a) < minKeep && i+1 < len(arcs) {
				merged := append(append([]RibbonPoint(nil), a...), arcs[i+1][1:]...)
				next = append(next, merged)
				changed = true
				i += 2
				continue
			}
			next = append(next, a)
			i++
		}
		arcs = next
	}
	_ = junctions
	return arcs
}

func sectionsSpanXZ(secs []Section) float64 {
	minX, maxX := math.MaxFloat64, -math.MaxFloat64
	minZ, maxZ := math.MaxFloat64, -math.MaxFloat64
	any := false
	for _, sec := range secs {
		for _, p := range sec.Points {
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

// absorbParallelGhostSections: drop stacked same-asphalt strokes. Keeps arms that
// cross (open X) or sit on distinct elev bands. Prefer longer / higher-hit ribbon.
func absorbParallelGhostSections(secs []Section) []Section {
	if len(secs) <= 1 {
		return secs
	}
	ordered := append([]Section(nil), secs...)
	// Prefer open + longer — closed ghost rings must not win over bridgeable arms.
	for i := 0; i < len(ordered); i++ {
		for j := i + 1; j < len(ordered); j++ {
			swap := false
			if ordered[i].Closed && !ordered[j].Closed {
				swap = true
			} else if ordered[i].Closed == ordered[j].Closed &&
				polylineLength(ordered[j].Points) > polylineLength(ordered[i].Points) {
				swap = true
			}
			if swap {
				ordered[i], ordered[j] = ordered[j], ordered[i]
			}
		}
	}
	kept := make([]Section, 0, len(ordered))
	for _, s := range ordered {
		if len(s.Points) < graphMinSection {
			continue
		}
		absorbed := false
		for i := range kept {
			if elevLayerDistinct(kept[i].Points, s.Points) {
				continue
			}
			if sectionsAreCrossingArms(kept[i].Points, s.Points) {
				continue
			}
			if !sectionsAreParallelGhost(kept[i], s) {
				continue
			}
			// Prefer replacing a kept closed ring with a real open arm — never
			// swap a full lobe for an outside-fill crumb (e1 figure-8 fail).
			keepLen := polylineLength(kept[i].Points)
			sLen := polylineLength(s.Points)
			if kept[i].Closed && !s.Closed && sLen >= keepLen*0.55 {
				s.Hits = maxInt(s.Hits, kept[i].Hits)
				if kept[i].Width > s.Width {
					s.Width = kept[i].Width
				}
				kept[i] = s
				absorbed = true
				break
			}
			// Always keep the longer centreline when absorbing ghosts.
			if sLen > keepLen*1.05 {
				s.Hits = maxInt(s.Hits, kept[i].Hits)
				if kept[i].Width > s.Width {
					s.Width = kept[i].Width
				}
				kept[i] = s
			} else {
				if s.Hits > kept[i].Hits {
					kept[i].Hits = s.Hits
				}
				if s.Width > kept[i].Width {
					kept[i].Width = s.Width
				}
			}
			absorbed = true
			break
		}
		if !absorbed {
			kept = append(kept, s)
		}
	}
	return kept
}

func sectionsAreParallelGhost(a, b Section) bool {
	if len(a.Points) < 2 || len(b.Points) < 2 {
		return false
	}
	// D: never treat open-X / opposite lobes as parallel ghosts.
	if sectionsAreCrossingArms(a.Points, b.Points) {
		return false
	}
	ca, cb := sectionCentroid(a.Points), sectionCentroid(b.Points)
	centDist := math.Hypot(ca.X-cb.X, ca.Z-cb.Z)
	thresh := a.Width
	if b.Width > thresh {
		thresh = b.Width
	}
	thresh = thresh*1.1 + 3.0
	if thresh < corridorGhostAbsorb {
		thresh = corridorGhostAbsorb
	}
	coverAB := sectionCoverFraction(a.Points, b.Points, thresh)
	coverBA := sectionCoverFraction(b.Points, a.Points, thresh)
	// Far centroids = distinct lobes — only absorb if mutual cover is high (true dual strip).
	if centDist > 70 && coverAB < 0.55 && coverBA < 0.55 {
		return false
	}
	// Looser cover — residual dual ovals often sit at ~45–55% mutual after half-shift.
	coverFrac := 0.42
	dAB := meanNearestDist(a.Points, b.Points)
	dBA := meanNearestDist(b.Points, a.Points)
	if dAB <= thresh && coverAB >= coverFrac {
		return true
	}
	if dBA <= thresh && coverBA >= coverFrac {
		return true
	}
	// Both mean-nearest under ghost band → stacked same asphalt even if cover is patchy.
	// Skip when centroids are far (neck-only proximity on a figure-8).
	if centDist <= 70 && dAB <= corridorGhostAbsorb*1.15 && dBA <= corridorGhostAbsorb*1.15 {
		return true
	}
	// Short fragment on the SAME arm only — opposite-lobe centroids must survive.
	la, lb := polylineLength(a.Points), polylineLength(b.Points)
	sameArm := centDist <= 80
	if sameArm && la > 1 && lb > 1 {
		shortNear := (la < lb*0.55 && dBA <= thresh*1.75) || (lb < la*0.55 && dAB <= thresh*1.75)
		if shortNear {
			return true
		}
	}
	// Closed ring duplicating an open arm on the same side — can't bridge joins.
	if sameArm && a.Closed != b.Closed {
		closeD := dAB
		if dBA < closeD {
			closeD = dBA
		}
		if closeD <= 36 && (coverAB >= 0.35 || coverBA >= 0.35) {
			return true
		}
	}
	return sectionOverlapsCorridor(a.Points, b.Points)
}

func sectionCentroid(pts []RibbonPoint) RibbonPoint {
	if len(pts) == 0 {
		return RibbonPoint{}
	}
	var sx, sy, sz float64
	for _, p := range pts {
		sx += p.X
		sy += p.Y
		sz += p.Z
	}
	n := float64(len(pts))
	return RibbonPoint{X: sx / n, Y: sy / n, Z: sz / n}
}

func sectionCoverFraction(main, other []RibbonPoint, dist float64) float64 {
	if len(other) == 0 {
		return 1
	}
	if len(main) < 2 {
		return 0
	}
	near := 0
	for _, p := range other {
		if nearestPriorDist(main, p.X, p.Z) <= dist {
			near++
		}
	}
	return float64(near) / float64(len(other))
}

// sectionsAreCrossingArms: true when paths meet with near-perpendicular tangents
// (open X) — must not absorb or near-end-bridge into one ribbon.
func sectionsAreCrossingArms(a, b []RibbonPoint) bool {
	if len(a) < 3 || len(b) < 3 {
		return false
	}
	ta := polylineTangents(a)
	tb := polylineTangents(b)
	meets := 0
	cross := 0
	wideMeet := 0
	wideCross := 0
	stepA := maxInt(1, len(a)/40)
	stepB := maxInt(1, len(b)/40)
	for i := 0; i < len(a); i += stepA {
		for j := 0; j < len(b); j += stepB {
			d := math.Hypot(a[i].X-b[j].X, a[i].Z-b[j].Z)
			dot := ta[i][0]*tb[j][0] + ta[i][1]*tb[j][1]
			perp := math.Abs(dot) < crossoverAlignDot
			if d <= crossoverShallowDist {
				meets++
				if perp {
					cross++
				}
			}
			// D: slightly wider window for Bonebreaker X arms that kiss outside shallow dist.
			if d <= crossoverDist*0.85 {
				wideMeet++
				if perp {
					wideCross++
				}
			}
		}
	}
	if meets >= 2 && cross*2 >= meets {
		return true
	}
	// Distinct lobes with at least one clear perpendicular meet.
	ca, cb := sectionCentroid(a), sectionCentroid(b)
	centDist := math.Hypot(ca.X-cb.X, ca.Z-cb.Z)
	if centDist > 35 && wideMeet >= 1 && wideCross >= 1 {
		return true
	}
	// D: post-explode figure-8 lobes share ONE junction cluster; body cover ≈ 0.
	// Collinear end-join would undo the X-split — refuse. Oval half-arcs meet at
	// TWO distant gap sites (end diameter large) and must still be allowed to seal.
	if centDist > 40 && endsShareSingleJunctionCluster(a, b) {
		thresh := 12.0
		cover := sectionCoverFraction(a, b, thresh)
		if c2 := sectionCoverFraction(b, a, thresh); c2 > cover {
			cover = c2
		}
		if cover < 0.30 {
			return true
		}
	}
	return false
}

// endsShareSingleJunctionCluster: all four open ends sit in one tight ball (X/neck).
func endsShareSingleJunctionCluster(a, b []RibbonPoint) bool {
	if len(a) < 2 || len(b) < 2 {
		return false
	}
	ends := [4]RibbonPoint{a[0], a[len(a)-1], b[0], b[len(b)-1]}
	maxD := 0.0
	minAB := math.MaxFloat64
	for i := 0; i < 4; i++ {
		for j := i + 1; j < 4; j++ {
			d := math.Hypot(ends[i].X-ends[j].X, ends[i].Z-ends[j].Z)
			if d > maxD {
				maxD = d
			}
		}
	}
	for _, ea := range []RibbonPoint{a[0], a[len(a)-1]} {
		for _, eb := range []RibbonPoint{b[0], b[len(b)-1]} {
			d := math.Hypot(ea.X-eb.X, ea.Z-eb.Z)
			if d < minAB {
				minAB = d
			}
		}
	}
	// One cluster: ends pairwise close, and at least one A↔B pair near.
	return maxD <= crossoverDist*2.0 && minAB <= crossoverDist*1.5
}

func corridorPackOutside(secs []Section, samples []RibbonPoint) int {
	outside := 0
	for _, p := range samples {
		best := math.MaxFloat64
		half := corridorMinWidth * 0.5
		for _, sec := range secs {
			if len(sec.Points) < 2 {
				continue
			}
			_, d := nearestPriorOnSegment(sec.Points, p.X, p.Z)
			if d < best {
				best = d
				half = sec.Width * 0.5
			}
		}
		if best > half+1.0 {
			outside++
		}
	}
	return outside
}

// polishCorridorSection: dense centreline hugging the trail pack on lobes.
// Heavy multi-pass smooth chord-cut curves (smoke4 00:04–06) — prefer pack nudge
// + light smooth with dense verts.
func polishCorridorSection(s Section, samples []RibbonPoint, sessions int) Section {
	if len(s.Points) < 3 {
		return s
	}
	pts := s.Points
	// Same-asphalt double-strip only — never collapse an X / separate lobe pair.
	if !corridorHasCrossover(pts) {
		pts = collapseAntiParallelCorridors(pts, corridorCollapseDist)
	}
	pts = softenSharpCorners(pts, s.Closed)
	pts = softSmoothOpen(removeSpikes(pts, s.Closed), 2)
	pts = softSmoothOpen(pts, 2)
	// Dense verts for rounded lobes — 1.4m chords cut inner curves.
	pts = decimateRibbon(pts, 0.95)
	if s.Closed && len(pts) >= 3 {
		pts[len(pts)-1] = pts[0]
	}
	// Re-seat onto pack median — spine must sit on trails, not chord shortcuts.
	near := filterSamplesSameElev(pts, samplesNearSection(pts, samples, corridorLatReject))
	pts = nudgeCenterToPack(pts, near)
	pts = nudgeCenterToPack(pts, near)
	pts = softSmoothOpen(pts, 1)
	pts = decimateRibbon(pts, 0.95)
	if s.Closed && len(pts) >= 3 {
		pts[len(pts)-1] = pts[0]
	}
	s.Points = pts
	near = filterSamplesSameElev(s.Points, samplesNearSection(s.Points, samples, corridorLatReject))
	ref := softSmoothOpen(append([]RibbonPoint(nil), s.Points...), 2)
	s.Width = coverEnvelopeWidth(ref, near, 0, sessions)
	return s
}

func samplesNearSection(center []RibbonPoint, samples []RibbonPoint, maxDist float64) []RibbonPoint {
	if len(center) < 2 || len(samples) == 0 {
		return nil
	}
	out := make([]RibbonPoint, 0, len(samples)/2+4)
	for _, p := range samples {
		_, d := nearestPriorOnSegment(center, p.X, p.Z)
		if d <= maxDist {
			out = append(out, p)
		}
	}
	return out
}

// samplesOwnedBySection: nearer to this section than any other — stops crossover
// neighbours from inflating every ribbon to maxWidth.
func samplesOwnedBySection(secs []Section, idx int, samples []RibbonPoint) []RibbonPoint {
	if idx < 0 || idx >= len(secs) || len(secs[idx].Points) < 2 {
		return nil
	}
	out := make([]RibbonPoint, 0, len(samples)/len(secs)+4)
	for _, p := range samples {
		bestI := -1
		bestD := math.MaxFloat64
		for i := range secs {
			if len(secs[i].Points) < 2 {
				continue
			}
			_, d := nearestPriorOnSegment(secs[i].Points, p.X, p.Z)
			if d < bestD {
				bestD = d
				bestI = i
			}
		}
		if bestI == idx && bestD <= corridorLatReject {
			out = append(out, p)
		}
	}
	return out
}

// coverSectionsWithSamples: nudge centreline toward owned pack; width from dense laterals.
// Avoids mass sample-insert (that made jagged sausages that didn't match trail bone).
func coverSectionsWithSamples(secs []Section, samples []RibbonPoint, sessions int) []Section {
	if len(secs) == 0 || len(samples) == 0 {
		return secs
	}
	out := make([]Section, len(secs))
	copy(out, secs)
	for i := range out {
		if len(out[i].Points) < graphMinSection {
			continue
		}
		near := samplesOwnedBySection(out, i, samples)
		if len(near) < 4 {
			near = samplesNearSection(out[i].Points, samples, corridorLatReject)
		}
		near = filterSamplesSameElev(out[i].Points, near)
		packW := coverEnvelopeWidth(out[i].Points, near, out[i].Width, sessions)
		out[i].Points = nudgeCenterToPack(out[i].Points, near)
		out[i].Points = nudgeCenterToPack(out[i].Points, near)
		out[i].Points = softSmoothOpen(removeSpikes(out[i].Points, out[i].Closed), 3)
		out[i].Points = softSmoothOpen(out[i].Points, 2)
		out[i].Points = decimateRibbon(out[i].Points, 1.5)
		if out[i].Closed && len(out[i].Points) >= 3 {
			out[i].Points[len(out[i].Points)-1] = out[i].Points[0]
		}
		near = samplesOwnedBySection(out, i, samples)
		if len(near) < 4 {
			near = samplesNearSection(out[i].Points, samples, corridorLatReject)
		}
		near = filterSamplesSameElev(out[i].Points, near)
		ref := softSmoothOpen(append([]RibbonPoint(nil), out[i].Points...), 5)
		w := coverEnvelopeWidth(ref, near, packW, sessions)
		if packW > w {
			w = packW
		}
		out[i].Width = w
	}
	return out
}

// nudgeCenterToPack: move each vertex only along its local normal toward the
// median signed lateral of nearby pack samples. Euclidean "pull to cloud median"
// weaves the polyline through parallel trails and collapses measured width.
func nudgeCenterToPack(center []RibbonPoint, pack []RibbonPoint) []RibbonPoint {
	if len(center) < 3 || len(pack) < 4 {
		return center
	}
	out := append([]RibbonPoint(nil), center...)
	n := len(out)
	secY := medianPolylineY(out)
	for i := range out {
		// Local tangent from neighbours (closed ring uses wrap).
		i0, i1 := i-1, i+1
		if i0 < 0 {
			i0 = n - 2
			if i0 < 0 {
				i0 = 0
			}
		}
		if i1 >= n {
			i1 = 1
			if i1 >= n {
				i1 = n - 1
			}
		}
		tx, tz := out[i1].X-out[i0].X, out[i1].Z-out[i0].Z
		tl := math.Hypot(tx, tz)
		if tl < 1e-6 {
			continue
		}
		tx, tz = tx/tl, tz/tl
		nx, nz := -tz, tx // left normal
		var lats, ys []float64
		for _, p := range pack {
			if math.Abs(p.Y-secY) > elevSepMetres*0.55 {
				continue
			}
			dx, dz := p.X-out[i].X, p.Z-out[i].Z
			if math.Hypot(dx, dz) > corridorLatReject {
				continue
			}
			// Along-track gate — ignore pack from distant progress on a tight oval.
			along := dx*tx + dz*tz
			if math.Abs(along) > corridorLatReject {
				continue
			}
			lats = append(lats, dx*nx+dz*nz)
			ys = append(ys, p.Y)
		}
		if len(lats) < 3 {
			continue
		}
		med := medianFloat(lats)
		if math.Abs(med) < 0.08 || math.Abs(med) > corridorLatReject {
			continue
		}
		// Full median pull onto pack — spine must sit where the trails are.
		t := 0.9
		out[i].X += nx * med * t
		out[i].Z += nz * med * t
		if len(ys) >= 3 {
			out[i].Y = medianFloat(ys)
		}
	}
	return out
}

// filterSamplesSameElev: keep pack on this section's elev band (overpass-safe).
func filterSamplesSameElev(sec []RibbonPoint, samples []RibbonPoint) []RibbonPoint {
	if len(sec) == 0 || len(samples) == 0 {
		return samples
	}
	sy := medianPolylineY(sec)
	out := make([]RibbonPoint, 0, len(samples))
	for _, p := range samples {
		if math.Abs(p.Y-sy) <= elevSepMetres*0.45 {
			out = append(out, p)
		}
	}
	if len(out) < 4 {
		return samples
	}
	return out
}

func buildOccupancy(journeys []*Journey) (map[cellKey]*occCell, []RibbonPoint) {
	cells := map[cellKey]*occCell{}
	var samples []RibbonPoint
	for _, j := range journeys {
		if j == nil {
			continue
		}
		pts := decimateJourneySamples(j.Samples, 1.6)
		var prev *RibbonPoint
		for _, s := range pts {
			p := RibbonPoint{X: s.X, Y: s.Y, Z: s.Z}
			samples = append(samples, p)
			k := occKey(p.X, p.Z)
			c := cells[k]
			if c == nil {
				cells[k] = &occCell{X: p.X, Y: p.Y, Z: p.Z, Hits: 1, key: k}
			} else {
				w := float64(c.Hits)
				c.X = (c.X*w + p.X) / (w + 1)
				c.Y = (c.Y*w + p.Y) / (w + 1)
				c.Z = (c.Z*w + p.Z) / (w + 1)
				c.Hits++
			}
			// Paint cells along short segments only — long jumps invent occupancy chords.
			if prev != nil {
				seg := math.Hypot(p.X-prev.X, p.Z-prev.Z)
				if seg <= occPaintMaxSeg {
					paintSegment(cells, *prev, p)
				}
			}
			prev = &p
		}
	}
	return cells, samples
}

func paintSegment(cells map[cellKey]*occCell, a, b RibbonPoint) {
	dist := math.Hypot(b.X-a.X, b.Z-a.Z)
	if dist < 0.5 || dist > occPaintMaxSeg {
		return
	}
	steps := int(dist/occCellSize) + 1
	if steps > 40 {
		steps = 40
	}
	for i := 1; i < steps; i++ {
		t := float64(i) / float64(steps)
		p := RibbonPoint{
			X: a.X*(1-t) + b.X*t,
			Y: a.Y*(1-t) + b.Y*t,
			Z: a.Z*(1-t) + b.Z*t,
		}
		k := occKey(p.X, p.Z)
		if cells[k] == nil {
			cells[k] = &occCell{X: p.X, Y: p.Y, Z: p.Z, Hits: 1, key: k}
		}
	}
}

func occupancyComponents(cells map[cellKey]*occCell) [][]cellKey {
	seen := map[cellKey]bool{}
	var comps [][]cellKey
	nbr := [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}, {-1, -1}, {-1, 1}, {1, -1}, {1, 1}}
	keys := make([]cellKey, 0, len(cells))
	for k := range cells {
		keys = append(keys, k)
	}
	for i := 0; i < len(keys); i++ {
		for j := i + 1; j < len(keys); j++ {
			if cellKeyLess(keys[j], keys[i]) {
				keys[i], keys[j] = keys[j], keys[i]
			}
		}
	}
	for _, start := range keys {
		if seen[start] {
			continue
		}
		var stack []cellKey
		var comp []cellKey
		stack = append(stack, start)
		seen[start] = true
		for len(stack) > 0 {
			k := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			comp = append(comp, k)
			for _, d := range nbr {
				nk := cellKey{CX: k.CX + d[0], CZ: k.CZ + d[1]}
				if seen[nk] || cells[nk] == nil {
					continue
				}
				seen[nk] = true
				stack = append(stack, nk)
			}
		}
		comps = append(comps, comp)
	}
	return comps
}

func samplesInComponent(samples []RibbonPoint, comp []cellKey) []RibbonPoint {
	in := map[cellKey]bool{}
	for _, k := range comp {
		in[k] = true
	}
	out := make([]RibbonPoint, 0, len(samples))
	for _, p := range samples {
		if in[occKey(p.X, p.Z)] {
			out = append(out, p)
		}
	}
	return out
}

// corridorSpine: single best journey spine (extent × length) through the component.
func corridorSpine(journeys []*Journey, comp []cellKey, compSamples []RibbonPoint) []RibbonPoint {
	spines := corridorSpines(journeys, comp, compSamples, 1)
	if len(spines) == 0 {
		return nil
	}
	return spines[0]
}

// corridorSpines: up to maxN diverse journey paths. Greedy — each next spine must
// cover pack samples the previous ones missed (bone lobes no single car visits).
func corridorSpines(journeys []*Journey, comp []cellKey, compSamples []RibbonPoint, maxN int) [][]RibbonPoint {
	if maxN < 1 {
		maxN = 1
	}
	in := map[cellKey]bool{}
	for _, k := range comp {
		in[k] = true
	}
	packMinX, packMaxX := 0.0, 0.0
	packMinZ, packMaxZ := 0.0, 0.0
	if n := len(compSamples); n > 0 {
		packMinX, packMaxX = compSamples[0].X, compSamples[0].X
		packMinZ, packMaxZ = compSamples[0].Z, compSamples[0].Z
		for _, p := range compSamples[1:] {
			if p.X < packMinX {
				packMinX = p.X
			}
			if p.X > packMaxX {
				packMaxX = p.X
			}
			if p.Z < packMinZ {
				packMinZ = p.Z
			}
			if p.Z > packMaxZ {
				packMaxZ = p.Z
			}
		}
	}
	packDX := packMaxX - packMinX
	packDZ := packMaxZ - packMinZ
	if packDX < 1 {
		packDX = 1
	}
	if packDZ < 1 {
		packDZ = 1
	}
	type cand struct {
		pts   []RibbonPoint
		score float64
	}
	var cands []cand
	for _, j := range journeys {
		pts := journeyRibbonDense(j)
		filtered := make([]RibbonPoint, 0, len(pts))
		for _, p := range pts {
			if in[occKey(p.X, p.Z)] {
				filtered = append(filtered, p)
			}
		}
		if len(filtered) < graphMinSection {
			continue
		}
		l := polylineLength(filtered)
		jMinX, jMaxX := filtered[0].X, filtered[0].X
		jMinZ, jMaxZ := filtered[0].Z, filtered[0].Z
		for _, p := range filtered[1:] {
			if p.X < jMinX {
				jMinX = p.X
			}
			if p.X > jMaxX {
				jMaxX = p.X
			}
			if p.Z < jMinZ {
				jMinZ = p.Z
			}
			if p.Z > jMaxZ {
				jMaxZ = p.Z
			}
		}
		xFrac := (jMaxX - jMinX) / packDX
		zFrac := (jMaxZ - jMinZ) / packDZ
		if xFrac > 1 {
			xFrac = 1
		}
		if zFrac > 1 {
			zFrac = 1
		}
		extent := 0.5 * (xFrac + zFrac)
		cands = append(cands, cand{pts: filtered, score: l * (0.2 + 0.8*extent)})
	}
	for i := 0; i < len(cands); i++ {
		for j := i + 1; j < len(cands); j++ {
			if cands[j].score > cands[i].score {
				cands[i], cands[j] = cands[j], cands[i]
			}
		}
	}
	var out [][]RibbonPoint
	var covered [][]RibbonPoint
	for _, c := range cands {
		if len(out) >= maxN {
			break
		}
		novel := 0
		for _, p := range compSamples {
			if nearestPriorDist(c.pts, p.X, p.Z) > 10 {
				continue
			}
			miss := true
			for _, prev := range covered {
				if nearestPriorDist(prev, p.X, p.Z) <= 10 {
					miss = false
					break
				}
			}
			if miss {
				novel++
			}
		}
		if len(out) > 0 && novel < len(compSamples)/25 {
			continue // too similar to spines we already kept
		}
		// Never insert parallel pack into the journey spine — that weaves ±pack
		// laterals into a self-crossing bow-tie (smoke4 lobe chords / thrash).
		// Missing lobes come from novel secondary spines below.
		spine := append([]RibbonPoint(nil), c.pts...)
		if len(spine) < graphMinSection {
			continue
		}
		out = append(out, spine)
		covered = append(covered, spine)
	}
	if len(out) == 0 {
		if chain := chainOccupancy(comp, nil); len(chain) >= graphMinSection {
			out = append(out, chain)
		}
	}
	return out
}

func chainOccupancy(comp []cellKey, cells map[cellKey]*occCell) []RibbonPoint {
	if len(comp) == 0 {
		return nil
	}
	// Greedy NN chain from an endpoint-like cell (fewest occupied neighbours).
	set := map[cellKey]bool{}
	for _, k := range comp {
		set[k] = true
	}
	nbr := [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}}
	start := comp[0]
	bestDeg := 99
	for _, k := range comp {
		deg := 0
		for _, d := range nbr {
			if set[cellKey{CX: k.CX + d[0], CZ: k.CZ + d[1]}] {
				deg++
			}
		}
		if deg < bestDeg || (deg == bestDeg && cellKeyLess(k, start)) {
			bestDeg = deg
			start = k
		}
	}
	used := map[cellKey]bool{start: true}
	path := []cellKey{start}
	cur := start
	for step := 0; step < len(comp)+2; step++ {
		best := cellKey{}
		bestD := math.MaxFloat64
		found := false
		cx := (float64(cur.CX) + 0.5) * occCellSize
		cz := (float64(cur.CZ) + 0.5) * occCellSize
		for _, k := range comp {
			if used[k] {
				continue
			}
			kx := (float64(k.CX) + 0.5) * occCellSize
			kz := (float64(k.CZ) + 0.5) * occCellSize
			d := math.Hypot(kx-cx, kz-cz)
			if d > occCellSize*2.5 {
				continue
			}
			if !found || d < bestD || (d == bestD && cellKeyLess(k, best)) {
				bestD = d
				best = k
				found = true
			}
		}
		if !found {
			break
		}
		used[best] = true
		path = append(path, best)
		cur = best
	}
	out := make([]RibbonPoint, 0, len(path))
	for _, k := range path {
		if cells != nil {
			if c := cells[k]; c != nil {
				out = append(out, RibbonPoint{X: c.X, Y: c.Y, Z: c.Z})
				continue
			}
		}
		out = append(out, RibbonPoint{
			X: (float64(k.CX) + 0.5) * occCellSize,
			Z: (float64(k.CZ) + 0.5) * occCellSize,
		})
	}
	return out
}

func corridorGeometry(spine []RibbonPoint, samples []RibbonPoint, sessions int) ([]RibbonPoint, float64, bool, int) {
	// Dense bins — smoother lobes; still preserve crossover topology for X-split.
	nBins := minInt(maxInt(len(spine), 120), 320)
	resampled := resamplePolyline(spine, nBins)
	type binAcc struct {
		xs, zs, ys []float64
		lats       []float64
	}
	bins := make([]binAcc, len(resampled))
	hits := 0
	for _, p := range samples {
		idx, lat, ok := projectToPolyline(resampled, p.X, p.Z)
		if !ok {
			continue
		}
		// Only same-ribbon pack — crossing traffic must not average into this bin.
		if math.Abs(lat) > corridorLatReject {
			continue
		}
		bins[idx].xs = append(bins[idx].xs, p.X)
		bins[idx].zs = append(bins[idx].zs, p.Z)
		bins[idx].ys = append(bins[idx].ys, p.Y)
		bins[idx].lats = append(bins[idx].lats, lat)
		hits++
	}
	center := make([]RibbonPoint, 0, len(resampled))
	var absLats []float64
	for i := range bins {
		if len(bins[i].xs) == 0 {
			center = append(center, resampled[i])
			continue
		}
		for _, lat := range bins[i].lats {
			absLats = append(absLats, math.Abs(lat))
		}
		// Median of the driven pack (inner/wider racing line). At crossover bins
		// keep the denser lateral mode so both arms don't collapse into a blob.
		xs, zs, ys := packModeCoords(bins[i].xs, bins[i].zs, bins[i].ys, bins[i].lats)
		cx := medianFloat(xs)
		cz := medianFloat(zs)
		cy := medianFloat(ys)
		center = append(center, RibbonPoint{X: cx, Y: cy, Z: cz})
	}
	// Light smooth before X-split — heavy smooth chord-cuts lobes (smoke4 jagged).
	// Per-arc polish reseats onto pack median after split.
	if corridorHasCrossover(center) {
		center = softSmoothOpen(removeSpikes(center, false), 1)
		center = decimateRibbon(center, 1.2)
	} else {
		center = softSmoothOpen(removeSpikes(center, false), 2)
		center = softSmoothOpen(center, 1)
		center = decimateRibbon(center, 1.0)
	}

	// Seed only — emit/polish recomputes from each section's owned pack.
	width := 0.0
	if len(absLats) >= 8 {
		width = percentileFloat(absLats, asphaltLatPercentile(sessions)) * 2 * corridorCoverPad
	}
	width = clampCorridorWidth(width)

	closed := false
	hasXO := corridorHasCrossover(center)
	if len(center) >= 28 {
		d := math.Hypot(center[0].X-center[len(center)-1].X, center[0].Z-center[len(center)-1].Z)
		med := medianPolylineStep(center)
		// Close only simple rings — never close a self-crossing bone/figure-8.
		if !hasXO && d <= med*2.5 && d <= occCellSize*4 {
			closed = true
			if len(center) >= 3 {
				center[len(center)-1] = center[0]
			}
		}
	}
	if hits < len(center) {
		hits = len(center)
	}
	return center, width, closed, hits
}

func absLatsOf(lats []float64) []float64 {
	out := make([]float64, len(lats))
	for i, v := range lats {
		out[i] = math.Abs(v)
	}
	return out
}

func corridorHasCrossover(pts []RibbonPoint) bool {
	_, junc := splitAtCrossovers(pts, false)
	return len(junc) > 0
}

// closedAntiParallelPinch: closed ribbon revisits itself anti-parallel within shallow
// dist — paints as stacked ghost tubes; force open-X cut.
func closedAntiParallelPinch(pts []RibbonPoint) bool {
	n := len(pts)
	if n < 32 {
		return false
	}
	tans := polylineTangents(pts)
	guard := crossoverMinSep
	if guard < 8 {
		guard = 8
	}
	for i := guard; i < n-guard; i++ {
		for j := i + crossoverMinSep; j < n-guard; j++ {
			d := math.Hypot(pts[i].X-pts[j].X, pts[i].Z-pts[j].Z)
			if d > crossoverShallowDist {
				continue
			}
			dot := tans[i][0]*tans[j][0] + tans[i][1]*tans[j][1]
			if dot > -crossoverAlignDot {
				continue // need clear anti-parallel
			}
			mid := RibbonPoint{
				X: (pts[i].X + pts[j].X) * 0.5,
				Y: (pts[i].Y + pts[j].Y) * 0.5,
				Z: (pts[i].Z + pts[j].Z) * 0.5,
			}
			if hasLobeExcursion(pts, i, j, mid, true) {
				return true
			}
		}
	}
	return false
}

// coverEnvelopeWidth: per-section width from dense-core laterals (percentile).
// Asphalt strip: ignore runoff beyond corridorLatReject; session nudge toward strip not fence.
func coverEnvelopeWidth(center []RibbonPoint, samples []RibbonPoint, fallback float64, sessions int) float64 {
	if len(center) < 2 {
		return clampCorridorWidth(fallback)
	}
	dists := make([]float64, 0, len(samples))
	for _, p := range samples {
		_, d := nearestPriorOnSegment(center, p.X, p.Z)
		if d > corridorLatReject {
			continue
		}
		dists = append(dists, d)
	}
	if len(dists) == 0 {
		return clampCorridorWidth(fallback)
	}
	// Prefer mid-laterals so on-spine zeros don't collapse width to min;
	// still ignore runoff beyond corridorLatReject (already filtered).
	mids := make([]float64, 0, len(dists))
	for _, d := range dists {
		if d >= 0.45 {
			mids = append(mids, d)
		}
	}
	use := dists
	if len(mids) >= 6 {
		use = mids
	}
	p := percentileFloat(use, asphaltLatPercentile(sessions))
	return clampCorridorWidth(p * 2 * corridorCoverPad)
}

// packModeCoords: median inputs for one ribbon. If laterals are bimodal (open X),
// keep the denser mode so opposite-arm traffic doesn't pull the centreline off pack.
// Far outliers (beyond reject) never vote or join a mode.
func packModeCoords(xs, zs, ys, lats []float64) (ox, oz, oy []float64) {
	n := len(lats)
	if n == 0 || n != len(xs) || n != len(zs) {
		return xs, zs, ys
	}
	type hit struct{ i int; lat float64 }
	var in []hit
	for i, lat := range lats {
		if math.Abs(lat) > corridorLatReject {
			continue
		}
		in = append(in, hit{i, lat})
	}
	if len(in) < 2 {
		return xs, zs, ys
	}
	neg, pos := 0, 0
	for _, h := range in {
		if h.lat < -0.15 {
			neg++
		} else if h.lat > 0.15 {
			pos++
		}
	}
	// Unimodal / balanced — full in-reject pack median (racing line through middle).
	useAll := neg == 0 || pos == 0 || math.Abs(float64(neg-pos)) < float64(len(in))*0.25
	wantNeg := neg > pos
	ox = make([]float64, 0, len(in))
	oz = make([]float64, 0, len(in))
	oy = make([]float64, 0, len(in))
	for _, h := range in {
		if !useAll {
			if wantNeg && h.lat > 0.4 {
				continue
			}
			if !wantNeg && h.lat < -0.4 {
				continue
			}
		}
		ox = append(ox, xs[h.i])
		oz = append(oz, zs[h.i])
		if h.i < len(ys) {
			oy = append(oy, ys[h.i])
		}
	}
	if len(ox) < 2 {
		return xs, zs, ys
	}
	return ox, oz, oy
}

// alignSectionsToPackMedian: final pass — each vertex → pack median lateral.
func alignSectionsToPackMedian(secs []Section, samples []RibbonPoint) []Section {
	if len(secs) == 0 || len(samples) == 0 {
		return secs
	}
	out := make([]Section, len(secs))
	copy(out, secs)
	for i := range out {
		if len(out[i].Points) < graphMinSection {
			continue
		}
		near := samplesOwnedBySection(out, i, samples)
		if len(near) < 4 {
			near = samplesNearSection(out[i].Points, samples, corridorLatReject)
		}
		near = filterSamplesSameElev(out[i].Points, near)
		out[i].Points = nudgeCenterToPack(out[i].Points, near)
		out[i].Points = nudgeCenterToPack(out[i].Points, near)
		out[i].Points = softSmoothOpen(removeSpikes(out[i].Points, out[i].Closed), 3)
		out[i].Points = softSmoothOpen(out[i].Points, 2)
		if out[i].Closed && len(out[i].Points) >= 3 {
			out[i].Points[len(out[i].Points)-1] = out[i].Points[0]
		}
	}
	return out
}

// openClosedNearJoins: a closed lobe next to an open end can't fuse — rotate the
// ring so the seam sits at the junction and mark it open for bridge/union.
func openClosedNearJoins(secs []Section, dist float64) []Section {
	if len(secs) < 2 || dist < 1 {
		return secs
	}
	out := make([]Section, len(secs))
	copy(out, secs)
	type endRef struct {
		si int
		p  RibbonPoint
	}
	var ends []endRef
	for i, s := range out {
		if s.Closed || len(s.Points) < 2 {
			continue
		}
		ends = append(ends, endRef{i, s.Points[0]}, endRef{i, s.Points[len(s.Points)-1]})
	}
	for i := range out {
		if !out[i].Closed || len(out[i].Points) < graphMinSection {
			continue
		}
		bestD := dist
		bestIdx := -1
		for _, e := range ends {
			if e.si == i {
				continue
			}
			if elevLayerDistinct(out[i].Points, out[e.si].Points) {
				continue
			}
			_, d := nearestPointOnPolyline(out[i].Points, e.p.X, e.p.Z)
			if d < bestD {
				bestD = d
				bestIdx = 0
				bestV := math.MaxFloat64
				for k, p := range out[i].Points {
					vd := math.Hypot(p.X-e.p.X, p.Z-e.p.Z)
					if vd < bestV {
						bestV = vd
						bestIdx = k
					}
				}
			}
		}
		if bestIdx < 0 {
			continue
		}
		pts := out[i].Points
		// Drop duplicate close point if present.
		if len(pts) >= 2 && math.Hypot(pts[0].X-pts[len(pts)-1].X, pts[0].Z-pts[len(pts)-1].Z) < 0.5 {
			pts = pts[:len(pts)-1]
		}
		if bestIdx >= len(pts) {
			bestIdx = 0
		}
		rot := append([]RibbonPoint(nil), pts[bestIdx:]...)
		rot = append(rot, pts[:bestIdx]...)
		out[i].Points = rot
		out[i].Closed = false
	}
	return out
}

// bridgeCollinearArmGaps merges open fragments that are end-to-end on the same
// heading (paperclip long straights). Does NOT join opposite parallels.
// samples veto empty invent chords.
func bridgeCollinearArmGaps(secs []Section, maxGap float64, samples []RibbonPoint) []Section {
	if len(secs) < 2 || maxGap < 1 {
		return secs
	}
	out := make([]Section, len(secs))
	for i := range secs {
		out[i] = secs[i]
		out[i].Points = append([]RibbonPoint(nil), secs[i].Points...)
	}
	changed := true
	for changed {
		changed = false
		for i := 0; i < len(out); i++ {
			if out[i].Closed || len(out[i].Points) < 2 {
				continue
			}
			for j := i + 1; j < len(out); j++ {
				if out[j].Closed || len(out[j].Points) < 2 {
					continue
				}
				if elevLayerDistinct(out[i].Points, out[j].Points) {
					continue
				}
				// D: collinear join must not glue exploded figure-8 lobes back together.
				if sectionsAreCrossingArms(out[i].Points, out[j].Points) {
					continue
				}
				joined, ok := tryCollinearEndJoin(out[i].Points, out[j].Points, maxGap, samples)
				if !ok {
					continue
				}
				out[i].Points = softSmoothOpen(joined, 1)
				out[i].Closed = false
				if out[j].Hits > out[i].Hits {
					out[i].Hits = out[j].Hits
				}
				if out[j].Width > out[i].Width {
					out[i].Width = out[j].Width
				}
				out = append(out[:j], out[j+1:]...)
				changed = true
				break
			}
			if changed {
				break
			}
		}
	}
	return out
}

func tryCollinearEndJoin(a, b []RibbonPoint, maxGap float64, samples []RibbonPoint) ([]RibbonPoint, bool) {
	type cand struct {
		pts  []RibbonPoint
		gap  float64
		cos  float64
	}
	var best *cand
	consider := func(left, right []RibbonPoint) {
		if len(left) < 2 || len(right) < 2 {
			return
		}
		lt := endTangent(left, false)  // outbound at tail
		rh := endTangent(right, true)  // inbound at head (direction along right)
		la, rb := left[len(left)-1], right[0]
		gap := math.Hypot(la.X-rb.X, la.Z-rb.Z)
		if gap > maxGap || gap < 0.5 {
			return
		}
		cos := lt.x*rh.x + lt.z*rh.z
		if cos < corridorCollinearCos {
			return
		}
		// Lateral offset: reject parallel opposite strand (paperclip other side).
		midX := (la.X + rb.X) * 0.5
		midZ := (la.Z + rb.Z) * 0.5
		along := (midX-la.X)*lt.x + (midZ-la.Z)*lt.z
		lat := math.Hypot(midX-la.X-lt.x*along, midZ-la.Z-lt.z*along)
		// Allow up to ~asphalt half-width so mild exit drift still seals the arm.
		if lat > 8.0 {
			return
		}
		var mid []RibbonPoint
		if chordHasDrivenEvidence(la, rb, samples) {
			mid = bridgePoints(la, rb, gap)
		} else {
			var ok bool
			mid, ok = packPolylineBetween(la, rb, samples)
			if !ok {
				return
			}
		}
		bridged := append(append([]RibbonPoint(nil), left...), mid...)
		bridged = append(bridged, right...)
		if best == nil || gap < best.gap || (math.Abs(gap-best.gap) < 1 && cos > best.cos) {
			best = &cand{pts: bridged, gap: gap, cos: cos}
		}
	}
	// left.tail → right.head (and reverse orientations).
	consider(a, b)
	consider(a, reverseRibbonCopy(b))
	consider(reverseRibbonCopy(a), b)
	consider(reverseRibbonCopy(a), reverseRibbonCopy(b))
	consider(b, a)
	consider(b, reverseRibbonCopy(a))
	consider(reverseRibbonCopy(b), a)
	consider(reverseRibbonCopy(b), reverseRibbonCopy(a))
	if best == nil {
		return nil, false
	}
	return dedupeRibbonJoins(best.pts), true
}

type xzDir struct{ x, z float64 }

func endTangent(pts []RibbonPoint, atHead bool) xzDir {
	if len(pts) < 2 {
		return xzDir{1, 0}
	}
	var a, b RibbonPoint
	if atHead {
		a, b = pts[0], pts[minInt(3, len(pts)-1)]
	} else {
		a, b = pts[maxInt(0, len(pts)-4)], pts[len(pts)-1]
	}
	dx, dz := b.X-a.X, b.Z-a.Z
	n := math.Hypot(dx, dz)
	if n < 1e-6 {
		return xzDir{1, 0}
	}
	return xzDir{dx / n, dz / n}
}

func bridgePoints(a, b RibbonPoint, gap float64) []RibbonPoint {
	n := int(gap / 8)
	if n < 1 {
		return nil
	}
	if n > 8 {
		n = 8
	}
	out := make([]RibbonPoint, 0, n)
	for i := 1; i <= n; i++ {
		t := float64(i) / float64(n+1)
		out = append(out, RibbonPoint{
			X: a.X*(1-t) + b.X*t,
			Y: a.Y*(1-t) + b.Y*t,
			Z: a.Z*(1-t) + b.Z*t,
		})
	}
	return out
}

func reverseRibbonCopy(pts []RibbonPoint) []RibbonPoint {
	out := make([]RibbonPoint, len(pts))
	for i := range pts {
		out[len(pts)-1-i] = pts[i]
	}
	return out
}

// bridgeOpenSectionJoins: extend/snap open ends into nearby section bodies so
// lobe↔straight junctions don't leave ghost gaps. Never bridge elev layers.
// No post-smooth here — smoothing a snap-target body after another end landed on
// it re-opens the join (ghost outline gaps).
func bridgeOpenSectionJoins(secs []Section, dist float64) []Section {
	if len(secs) < 2 || dist < 1 {
		return secs
	}
	out := make([]Section, len(secs))
	for i := range secs {
		out[i] = secs[i]
		if len(secs[i].Points) > 0 {
			out[i].Points = append([]RibbonPoint(nil), secs[i].Points...)
		}
	}
	// Two passes: snap+blend, then re-snap ends only (targets may have moved).
	for pass := 0; pass < 2; pass++ {
		for i := range out {
			if out[i].Closed || len(out[i].Points) < 2 {
				continue
			}
			for _, end := range []int{0, len(out[i].Points) - 1} {
				p := out[i].Points[end]
				bestD := dist
				best := RibbonPoint{}
				bestJ := -1
				for j := range out {
					if i == j || len(out[j].Points) < 2 {
						continue
					}
					if elevLayerDistinct(out[i].Points, out[j].Points) {
						continue
					}
					q, d := nearestPointOnPolyline(out[j].Points, p.X, p.Z)
					if d < bestD {
						bestD = d
						best = q
						bestJ = j
					}
				}
				if bestJ < 0 {
					continue
				}
				best.Y = p.Y
				out[i].Points[end] = best
				if pass > 0 {
					continue // second pass: ends only
				}
				blend := 8
				if end == 0 {
					for k := 1; k <= blend && k < len(out[i].Points)-1; k++ {
						t := float64(k) / float64(blend+1)
						out[i].Points[k] = lerpRibbonXZ(best, out[i].Points[k], t)
					}
				} else {
					n := len(out[i].Points)
					for k := 1; k <= blend && k < n-1; k++ {
						idx := n - 1 - k
						t := float64(k) / float64(blend+1)
						out[i].Points[idx] = lerpRibbonXZ(best, out[i].Points[idx], t)
					}
				}
			}
		}
	}
	return out
}

func lerpRibbonXZ(target, cur RibbonPoint, t float64) RibbonPoint {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	return RibbonPoint{
		X: target.X*(1-t) + cur.X*t,
		Y: cur.Y, // preserve elev band
		Z: target.Z*(1-t) + cur.Z*t,
	}
}

func clampCorridorWidth(w float64) float64 {
	if w <= 0 {
		return corridorMinWidth // paint safety when pack empty
	}
	if w < corridorMinWidth {
		return corridorMinWidth
	}
	if w > corridorMaxWidth {
		return corridorMaxWidth
	}
	return w
}

// ensureDrivenCover: after blend/prior, restore dense-core width under owned pack
// and force-cover orphan driven runs (Bonebreaker top-right class).
func ensureDrivenCover(secs []Section, journeys []*Journey) []Section {
	pack := samplesFromJourneys(journeys)
	secs = coverSectionsWithSamples(secs, pack, 1)
	secs = bridgeOrphanDrivenRuns(secs, journeys, 1)
	secs = bridgeOutsideFillRuns(secs, journeys, 1)
	secs = bridgeCollinearArmGaps(secs, corridorCollinearGap, pack)
	return secs
}

// bridgeOrphanDrivenRuns finds contiguous journey stretches that sit outside every
// section and either stitches them onto nearest ends or emits a new open section.
func bridgeOrphanDrivenRuns(secs []Section, journeys []*Journey, sessions int) []Section {
	return bridgeDrivenRunsAt(secs, journeys, sessions, corridorOrphanDist, corridorOrphanMinLen, true)
}

// bridgeOutsideFillRuns: e1 — racing-line holes just outside asphalt fill (trails
// present). Emit-only (no wide stitch) so figure-8 explode arms are not re-glued.
func bridgeOutsideFillRuns(secs []Section, journeys []*Journey, sessions int) []Section {
	return bridgeDrivenRunsAt(secs, journeys, sessions, corridorOutsideFillDist, corridorOutsideFillMinLen, false)
}

func bridgeDrivenRunsAt(secs []Section, journeys []*Journey, sessions int, outsideDist, minLen float64, allowStitch bool) []Section {
	usable := filterUsableJourneys(journeys)
	if len(usable) == 0 {
		return secs
	}
	out := make([]Section, len(secs))
	copy(out, secs)
	added := 0
	pack := samplesFromJourneys(usable)
	for _, j := range usable {
		pts := journeyRibbonDense(j)
		if len(pts) < graphMinSection {
			continue
		}
		for _, run := range orphanDrivenRuns(out, pts, outsideDist) {
			if polylineLength(run) < minLen || len(run) < graphMinSection {
				continue
			}
			run = softSmoothOpen(decimateRibbon(run, 1.2), 1)
			if len(run) < graphMinSection {
				continue
			}
			stitched := false
			if allowStitch {
				// Prefer stitching onto an existing open end (same lobe continuity).
				for i := range out {
					if out[i].Closed || len(out[i].Points) < 2 {
						continue
					}
					if elevLayerDistinct(out[i].Points, run) {
						continue
					}
					if sectionsAreCrossingArms(out[i].Points, run) {
						continue
					}
					joined, ok := tryCollinearEndJoin(out[i].Points, run, corridorCollinearGap, pack)
					if !ok {
						// Wider snap for novel lobe ↔ main body.
						joined, ok = tryCollinearEndJoin(out[i].Points, run, corridorJoinSnap*1.8, pack)
					}
					if !ok {
						joined, ok = joinNearestEndsWithBridge(out[i].Points, run, corridorJoinSnap*1.8, pack)
					}
					if !ok {
						continue
					}
					out[i].Points = softSmoothOpen(joined, 1)
					stitched = true
					break
				}
			}
			if stitched {
				added++
				continue
			}
			w := coverEnvelopeWidth(run, run, 8, sessions)
			if w < corridorMinWidth+1 {
				w = 8
			}
			out = append(out, Section{
				Points: run,
				Closed: false,
				Width:  w,
				Hits:   maxInt(4, len(run)/4),
			})
			added++
		}
	}
	if added == 0 {
		return secs
	}
	return out
}

// orphanDrivenRuns: maximal contiguous subsequences whose points are far from every section.
// outsideDist is metres beyond asphalt fill (nearestSectionDist already subtracts half-width).
func orphanDrivenRuns(secs []Section, pts []RibbonPoint, orphanDist float64) [][]RibbonPoint {
	if len(pts) < 2 {
		return nil
	}
	var runs [][]RibbonPoint
	var cur []RibbonPoint
	flush := func() {
		if len(cur) >= graphMinSection {
			runs = append(runs, cur)
		}
		cur = nil
	}
	for _, p := range pts {
		if nearestSectionDist(secs, p.X, p.Z) > orphanDist {
			cur = append(cur, p)
		} else {
			flush()
		}
	}
	flush()
	return runs
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
