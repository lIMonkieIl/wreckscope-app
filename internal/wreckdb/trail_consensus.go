package wreckdb

// trailConsensusRoad delegates to corridorRoad — kept as a named entry for older tests.
// Proper architecture: journeys → occupancy corridor → centreline + envelope → ribbons.
func trailConsensusRoad(journeys []*Journey, sessions int) []Section {
	return corridorRoad(journeys, sessions)
}

// journeyRibbonDense: journey samples at ~trail stroke density.
func journeyRibbonDense(j *Journey) []RibbonPoint {
	if j == nil {
		return nil
	}
	pts := decimateJourneySamples(j.Samples, 1.6)
	out := make([]RibbonPoint, 0, len(pts))
	for _, s := range pts {
		out = append(out, RibbonPoint{X: s.X, Y: s.Y, Z: s.Z})
	}
	return out
}

// spliceTrailCoverage kept for unit tests that assert hole-fill behaviour.
func spliceTrailCoverage(scaffold, trail []RibbonPoint) []RibbonPoint {
	if len(scaffold) < 2 || len(trail) < 2 {
		return scaffold
	}
	out := append([]RibbonPoint(nil), scaffold...)
	for _, p := range trail {
		d := nearestPriorDist(out, p.X, p.Z)
		if d < gapFillDist*0.55 {
			continue
		}
		if d > gapFillMax {
			continue
		}
		out = insertPointNearSpine(out, p)
	}
	if len(out) < graphMinSection {
		return scaffold
	}
	return out
}
