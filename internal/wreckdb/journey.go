package wreckdb

import (
	"math"
	"time"
)

const (
	// Journey discontinuity thresholds (proximity alone never stitches).
	journeyMaxGap   = 2 * time.Second
	journeyTeleport = 35.0 // metres — implausible jump without matching progress step
	journeyMinStep  = 2.5  // decimate samples closer than this
	maxJourneyPts   = 4000 // soft cap per journey
	maxTrackJourneys = 48  // keep recent journeys in memory per track
)

// JourneySample is one point on a continuous drive.
type JourneySample struct {
	T           time.Time
	X, Y, Z     float64
	Speed       float64
	Progress    float64
	HasProgress bool
	Heading     float64
	HasHeading  bool
	VelX        float64
	VelZ        float64
	HasVelocity bool
	Lap         int
	HasLap      bool
	OnTrack     bool
}

// Journey is one continuous per-slot drive (split on teleport / time gap / epoch).
type Journey struct {
	ID      int64
	Slot    int
	Samples []JourneySample
	Closed  bool // ended (discontinuity or epoch)
}

func (j *Journey) last() (JourneySample, bool) {
	if j == nil || len(j.Samples) == 0 {
		return JourneySample{}, false
	}
	return j.Samples[len(j.Samples)-1], true
}

// shouldSplitJourney: true when the new sample must start a new journey.
// Spatial jump alone is not enough if progress advances continuously (figure-8).
func shouldSplitJourney(prev JourneySample, next Sample, now time.Time) bool {
	t := next.Updated
	if t.IsZero() {
		t = now
	}
	if !prev.T.IsZero() && t.Sub(prev.T) > journeyMaxGap {
		return true
	}
	// Lap boundary from LearnBoard — new lap starts a new journey when lap increases.
	if prev.HasLap && next.HasLap && next.Lap > prev.Lap {
		return true
	}
	dist := math.Hypot(next.X-prev.X, next.Z-prev.Z)
	if dist < journeyTeleport {
		return false
	}
	// Velocity-consistent jump (lag spike): use *previous* velocity only —
	// never the jump's own Δ (that always "explains" a teleport).
	if prev.HasVelocity {
		dt := t.Sub(prev.T).Seconds()
		if dt > 0.02 && dt < 2.5 {
			expect := math.Hypot(prev.VelX, prev.VelZ) * dt
			if expect > 4 && dist < expect*2.8 {
				return false
			}
		}
	}
	// Large spatial jump: teleport unless progress also advanced a plausible step.
	if prev.HasProgress && next.HasProgress {
		dp := next.Progress - prev.Progress
		if dp < 0 {
			dp += 1 // lap wrap
		}
		// ~35m on a multi-km lap is a tiny progress step; require some progress change.
		if dp >= 0.002 && dp < 0.25 {
			return false // likely still on-route through a long straight / crossover
		}
	}
	return true
}

func appendJourneySample(j *Journey, s Sample, now time.Time) {
	if j == nil {
		return
	}
	t := s.Updated
	if t.IsZero() {
		t = now
	}
	if last, ok := j.last(); ok {
		if math.Hypot(s.X-last.X, s.Z-last.Z) < journeyMinStep*0.45 {
			// Reinforce last in place.
			n := len(j.Samples) - 1
			j.Samples[n].X = (j.Samples[n].X + s.X) * 0.5
			j.Samples[n].Y = (j.Samples[n].Y + s.Y) * 0.5
			j.Samples[n].Z = (j.Samples[n].Z + s.Z) * 0.5
			j.Samples[n].T = t
			j.Samples[n].Speed = s.Speed
			if s.HasProgress {
				j.Samples[n].Progress = s.Progress
				j.Samples[n].HasProgress = true
			}
			if s.HasHeading {
				j.Samples[n].Heading = s.Heading
				j.Samples[n].HasHeading = true
			}
			if s.HasVelocity {
				j.Samples[n].VelX = s.VelX
				j.Samples[n].VelZ = s.VelZ
				j.Samples[n].HasVelocity = true
			}
			if s.HasLap {
				j.Samples[n].Lap = s.Lap
				j.Samples[n].HasLap = true
			}
			return
		}
	}
	if len(j.Samples) >= maxJourneyPts {
		// Decimate by dropping every other interior point.
		out := j.Samples[:0:0]
		out = append(out, j.Samples[0])
		for i := 1; i < len(j.Samples)-1; i += 2 {
			out = append(out, j.Samples[i])
		}
		out = append(out, j.Samples[len(j.Samples)-1])
		j.Samples = out
	}
	j.Samples = append(j.Samples, JourneySample{
		T: t, X: s.X, Y: s.Y, Z: s.Z, Speed: s.Speed,
		Progress: s.Progress, HasProgress: s.HasProgress,
		Heading: s.Heading, HasHeading: s.HasHeading,
		VelX: s.VelX, VelZ: s.VelZ, HasVelocity: s.HasVelocity,
		Lap: s.Lap, HasLap: s.HasLap,
		OnTrack: s.OnTrack,
	})
}

func decimateJourneySamples(samples []JourneySample, minDist float64) []JourneySample {
	if len(samples) < 2 || minDist < 0.5 {
		return samples
	}
	out := make([]JourneySample, 0, len(samples))
	out = append(out, samples[0])
	for i := 1; i < len(samples)-1; i++ {
		prev := out[len(out)-1]
		if math.Hypot(samples[i].X-prev.X, samples[i].Z-prev.Z) >= minDist {
			out = append(out, samples[i])
		}
	}
	last := samples[len(samples)-1]
	if math.Hypot(last.X-out[len(out)-1].X, last.Z-out[len(out)-1].Z) >= minDist*0.4 {
		out = append(out, last)
	} else {
		out[len(out)-1] = last
	}
	return out
}

const (
	journeyHygieneMinSamples = 6
	journeyHygieneMinLen     = 36.0 // metres — drop telemetry crumbs
	journeyDupMeanDist       = 10.0 // near-duplicate corridor mean nearest
	journeyHygieneMaxPerSlot = 6    // diversify long grids across slots
)

// pruneJourneysHygiene drops crumbs and near-duplicate corridors while preserving order
// (oldest → newest). Keeps the longer / denser journey when two cover the same asphalt.
// Also caps per-slot count so one bot can't monopolise the store on long grids.
func pruneJourneysHygiene(journeys []*Journey) []*Journey {
	if len(journeys) == 0 {
		return journeys
	}
	kept := make([]*Journey, 0, len(journeys))
	slotN := map[int]int{}
	for _, j := range journeys {
		if j == nil || len(j.Samples) < journeyHygieneMinSamples {
			continue
		}
		pts := decimateJourneySamples(j.Samples, journeyMinStep)
		if len(pts) < journeyHygieneMinSamples || journeyLength(pts) < journeyHygieneMinLen {
			continue
		}
		dupIdx := -1
		for i, k := range kept {
			if journeyNearDuplicate(j, k) {
				dupIdx = i
				break
			}
		}
		if dupIdx >= 0 {
			if journeyCoverageScore(j) >= journeyCoverageScore(kept[dupIdx]) {
				old := kept[dupIdx]
				slotN[old.Slot]--
				kept[dupIdx] = j
				slotN[j.Slot]++
			}
			continue
		}
		if slotN[j.Slot] >= journeyHygieneMaxPerSlot {
			// Replace weakest same-slot journey if this one is denser.
			weak := -1
			weakScore := math.MaxFloat64
			for i, k := range kept {
				if k.Slot != j.Slot {
					continue
				}
				sc := journeyCoverageScore(k)
				if sc < weakScore {
					weakScore = sc
					weak = i
				}
			}
			if weak >= 0 && journeyCoverageScore(j) > weakScore {
				kept[weak] = j
			}
			continue
		}
		kept = append(kept, j)
		slotN[j.Slot]++
	}
	return kept
}

func journeyCoverageScore(j *Journey) float64 {
	if j == nil {
		return 0
	}
	pts := decimateJourneySamples(j.Samples, journeyMinStep)
	return journeyLength(pts) + float64(len(pts))*0.5
}

func journeyNearDuplicate(a, b *Journey) bool {
	if a == nil || b == nil {
		return false
	}
	pa := journeyRibbon(a)
	pb := journeyRibbon(b)
	if len(pa) < 4 || len(pb) < 4 {
		return false
	}
	return meanNearestDist(pa, pb) < journeyDupMeanDist && meanNearestDist(pb, pa) < journeyDupMeanDist
}

func journeyRibbon(j *Journey) []RibbonPoint {
	pts := decimateJourneySamples(j.Samples, journeyMinStep*1.2)
	out := make([]RibbonPoint, 0, len(pts))
	for _, s := range pts {
		out = append(out, RibbonPoint{X: s.X, Y: s.Y, Z: s.Z})
	}
	return out
}
