package wreckdb

import "math"

// After this many sessions, map display only promotes when clearly better.
const settleSessionFloor = 8

// publishQuality scores silhouette usefulness for promote-vs-hold (0..~1.5).
// Prefers long continuous coverage and few fragments; penalises dual-strip sprawl.
func publishQuality(secs []Section) float64 {
	if len(secs) == 0 {
		return 0
	}
	span := 0.0
	n := 0
	closedN := 0
	hits := 0
	for _, s := range secs {
		if len(s.Points) < 2 {
			continue
		}
		n++
		if s.Closed {
			closedN++
		}
		hits += s.Hits
		span += polylineLength(s.Points)
	}
	if n == 0 || span < 1 {
		return 0
	}
	cov := span / (span + 220.0)
	closedBonus := 0.0
	if closedN > 0 {
		closedBonus = 0.18
	} else if n == 1 {
		// Single open arm still better than a spray of stubs.
		closedBonus = 0.05
	}
	// Fragmentation: each extra piece after the first hurts (dual parallel strips).
	frag := float64(n - 1)
	if frag < 0 {
		frag = 0
	}
	fragPenalty := math.Min(0.55, frag*0.16)
	hitScore := math.Min(1, float64(hits)/(float64(n)*12+1))
	q := 0.62*cov + closedBonus + 0.15*hitScore - fragPenalty
	if q < 0 {
		return 0
	}
	return q
}

// publishClearlyBetter decides whether candidate may replace last-good display.
// Early sessions: allow rewrites unless clearly worse. After settleSessionFloor:
// only promote when clearly better (target: ~8–10 sessions then stop thrashing).
func publishClearlyBetter(prev, next []Section, sessions int) bool {
	if len(prev) == 0 {
		return true
	}
	if len(next) == 0 {
		return false
	}
	qp := publishQuality(prev)
	qn := publishQuality(next)
	if sessions < 1 {
		sessions = 1
	}
	if sessions < settleSessionFloor {
		// Hold last-good when candidate is clearly worse (e.g. dual-strip explosion).
		if qn < qp-0.06 {
			return false
		}
		return true
	}
	// Settled: require a clear quality lift, or major coverage growth (layout change).
	prevLen := 0.0
	nextLen := 0.0
	for _, s := range prev {
		prevLen += polylineLength(s.Points)
	}
	for _, s := range next {
		nextLen += polylineLength(s.Points)
	}
	if prevLen > 80 && nextLen > prevLen*1.22 {
		return true // new lobe / return path
	}
	return qn > qp+0.08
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
