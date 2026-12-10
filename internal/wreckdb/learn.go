package wreckdb

import (
	"io/fs"
	"math"
	"strings"
	"sync"
	"time"
)

const (
	// Pile-ups / crashed cars crawl and paint blobs — require real driving speed.
	minSpeed        = 14.0 // km/h
	minMoveMetres   = 1.6  // reject stuck micro-moves between samples
	recentHitWeight = 2
	// Reject samples whose heading fights the bin's established direction.
	maxHeadingDelta = 2.0 // ~115°
	// At junctions / stall paths, keep paint on the stroke — not ear interiors.
	junctionLateral = 7.0
)

// Sample is one competitor sample for progress-binned learning.
type Sample struct {
	X, Y, Z     float64
	Speed       float64
	OnTrack     bool
	Racing      bool
	Progress    float64 // lap progress 0..1
	HasProgress bool
	Heading     float64 // radians, XZ plane
	HasHeading  bool
	Inverted    bool // roof / upside-down
	TiltDeg     float64
	Slot        int
	Updated     time.Time
}

// Info is learn snapshot metadata; Ribbons are solid centerline paths for the map.
type Info struct {
	TrackID      string
	TrackName    string
	Revision     uint64
	BinCount     int
	SessionCount int
	Ribbons      []RibbonPath
}

// Learner builds a progress-binned racing-line ribbon from all racing cars.
type Learner struct {
	mu            sync.Mutex
	db            *DB
	trackID       string
	trackName     string
	bins          []binState
	ribbons       []RibbonPath
	sessionCount  int
	lastRaceEpoch uint64
	epochArmed    bool
	revision      uint64
	dirtyDB       bool
	binsDirty     bool
	pushRibbon    bool
	lastFlush     time.Time
	lastPush      time.Time
	lastRebuild   time.Time
	flushEvery    time.Duration
	rebuildEvery  time.Duration
	lastSlotXZ    map[int][2]float64
	lastSlotBin   map[int]int
	// Spatial trail consensus — survives progress stalls/repeats on any WF2 layout.
	trail     map[cellKey]*trailCell
	trailEdge map[edgeKey]int
	// Soft prior from game track preview PNG (telemetry thickens along skeleton).
	priorFS  fs.FS
	priorDir string
	prior    *priorSkeleton
}

// NewLearner wraps an open DB (db may be nil → memory-only).
func NewLearner(db *DB) *Learner {
	return &Learner{
		db:           db,
		bins:         make([]binState, binCount),
		flushEvery:   20 * time.Second,
		rebuildEvery: 2500 * time.Millisecond,
		lastSlotXZ:   map[int][2]float64{},
		lastSlotBin:  map[int]int{},
		trail:        map[cellKey]*trailCell{},
		trailEdge:    map[edgeKey]int{},
	}
}

// Close flushes and closes the DB.
func (l *Learner) Close() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	_ = l.flushLocked()
	if l.db != nil {
		return l.db.Close()
	}
	return nil
}

func (l *Learner) occupiedBins() int {
	n := 0
	for _, b := range l.bins {
		if b.occupied && b.Hits > 0 {
			n++
		}
	}
	return n
}

func (l *Learner) rebuildLocked() {
	l.ensurePriorFitLocked()
	var priorPts []RibbonPoint
	if l.prior != nil && l.prior.fitted {
		priorPts = l.prior.Pts
	}
	l.ribbons = buildRibbons(l.bins, l.sessionCount, l.trail, l.trailEdge, priorPts)
}

// SetTrack switches the active track, loading persisted bins. Clear→rebuild on improve.
func (l *Learner) SetTrack(trackID, trackName string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	trackID = trimID(trackID)
	if trackID == "" || trackID == l.trackID {
		if trackName != "" {
			l.trackName = trackName
		}
		return
	}
	_ = l.flushLocked()
	l.trackID = trackID
	l.trackName = trackName
	l.bins = make([]binState, binCount)
	l.ribbons = nil
	l.sessionCount = 1
	l.lastRaceEpoch = 0
	l.epochArmed = false
	l.pushRibbon = true
	l.lastSlotXZ = map[int][2]float64{}
	l.lastSlotBin = map[int]int{}
	l.trail = map[cellKey]*trailCell{}
	l.trailEdge = map[edgeKey]int{}
	l.loadPriorLocked(trackID)
	if l.db != nil {
		if meta, err := l.db.LoadTrack(trackID); err == nil {
			if meta.SessionCount > 0 {
				l.sessionCount = meta.SessionCount
			}
			if meta.Name != "" && trackName == "" {
				l.trackName = meta.Name
			}
		}
		if loaded, err := l.db.LoadBins(trackID); err == nil {
			for _, b := range loaded {
				if b.Bin < 0 || b.Bin >= binCount || b.Hits < 1 {
					continue
				}
				l.bins[b.Bin] = binState{
					X: b.X, Y: b.Y, Z: b.Z,
					Heading: b.Heading, Hits: b.Hits, LastHit: b.LastHit,
					HasHead: true, occupied: true,
					Path: append([]RibbonPoint(nil), b.Path...),
				}
			}
		}
	}
	l.rebuildLocked()
	l.dirtyDB = l.occupiedBins() > 0
	l.revision++
}

// NoteRaceEpoch bumps progressive session_count once per race epoch.
func (l *Learner) NoteRaceEpoch(epoch uint64) {
	if l == nil || l.trackID == "" || epoch == 0 {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.epochArmed {
		l.lastRaceEpoch = epoch
		l.epochArmed = true
		return
	}
	if epoch == l.lastRaceEpoch {
		return
	}
	l.lastRaceEpoch = epoch
	l.sessionCount++
	if l.sessionCount < 1 {
		l.sessionCount = 1
	}
	for i := range l.bins {
		if !l.bins[i].occupied {
			continue
		}
		l.bins[i].Hits = (l.bins[i].Hits * 2) / 3
		if l.bins[i].Hits < 1 {
			l.bins[i] = binState{}
		}
	}
	l.rebuildLocked()
	l.dirtyDB = true
	l.pushRibbon = true
	l.revision++
	if l.db != nil {
		_ = l.db.SetSessionCount(l.trackID, l.sessionCount)
	}
}

// Ingest merges full-field racing samples into progress bins, then rebuilds ribbons.
func (l *Learner) Ingest(samples []Sample, now time.Time) {
	if l == nil || l.trackID == "" || len(samples) == 0 {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	changed := false
	nowUnix := now.Unix()
	for _, s := range samples {
		if !s.Racing || !s.OnTrack || s.Speed < minSpeed {
			continue
		}
		// Roof / heavy tilt — wrecked paint, not racing line.
		if s.Inverted || s.TiltDeg >= 55 {
			continue
		}
		if !s.Updated.IsZero() && now.Sub(s.Updated) > 2*time.Second {
			continue
		}
		heading := s.Heading
		hasHead := s.HasHeading
		var prevXZ *[2]float64
		moved := 0.0
		if prev, ok := l.lastSlotXZ[s.Slot]; ok {
			dx, dz := s.X-prev[0], s.Z-prev[1]
			moved = math.Hypot(dx, dz)
			if moved >= 0.75 {
				heading = math.Atan2(dx, dz)
				hasHead = true
			}
			prevCopy := prev
			prevXZ = &prevCopy
		}
		// Stuck / pile-up micro-moves: update pose memory only, never paint.
		if prevXZ != nil && moved < minMoveMetres {
			l.lastSlotXZ[s.Slot] = [2]float64{s.X, s.Z}
			continue
		}
		// Trail graph is optional topology aid — never mark bins dirty (was thrashing rebuilds).
		_ = reinforceTrail(l.trail, l.trailEdge, prevXZ, s.X, s.Y, s.Z, s.Progress, s.HasProgress, nowUnix)

		if !s.HasProgress {
			l.lastSlotXZ[s.Slot] = [2]float64{s.X, s.Z}
			continue
		}
		bi := progressBin(s.Progress)
		stall := false
		if prevBin, ok := l.lastSlotBin[s.Slot]; ok {
			// Progress jumps through hairpins: seed skipped bins along this car's path.
			if bridgeSkippedBins(l.bins, prevBin, bi, s, heading, hasHead, nowUnix) {
				changed = true
			}
			// Same progress bin but car still moving → out-and-back / hairpin stall.
			if prevBin == bi {
				if prev, okXZ := l.lastSlotXZ[s.Slot]; okXZ {
					if math.Hypot(s.X-prev[0], s.Z-prev[1]) >= stallPathStep*0.55 {
						stall = true
					}
				}
			}
		}
		l.lastSlotBin[s.Slot] = bi
		l.lastSlotXZ[s.Slot] = [2]float64{s.X, s.Z}
		if absorbSample(&l.bins[bi], s.X, s.Y, s.Z, heading, hasHead, nowUnix, stall) {
			changed = true
		}
	}

	if changed {
		l.dirtyDB = true
		l.binsDirty = true
	}
	// Debounce expensive ribbon rebuild — never on every telemetry frame.
	// rebuildEvery<=0 forces rebuild whenever dirty (tests).
	due := l.binsDirty && (l.rebuildEvery <= 0 || l.lastRebuild.IsZero() || now.Sub(l.lastRebuild) >= l.rebuildEvery)
	if due {
		l.rebuildLocked()
		l.lastRebuild = now
		l.binsDirty = false
		l.revision++
		l.pushRibbon = true
	}
	if l.dirtyDB && (l.lastFlush.IsZero() || now.Sub(l.lastFlush) >= l.flushEvery) {
		_ = l.flushLocked()
	}
}

// Flush clears previous geometry and writes bins (source of truth).
func (l *Learner) Flush() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.flushLocked()
}

func (l *Learner) flushLocked() error {
	if l.db == nil || !l.dirtyDB || l.trackID == "" {
		l.dirtyDB = false
		return nil
	}
	// Persist bins only — do not rebuild ribbons here (debounced on ingest).
	if l.binsDirty {
		l.rebuildLocked()
		l.binsDirty = false
		l.lastRebuild = time.Now()
		l.revision++
		l.pushRibbon = true
	}
	bins := make([]BinRecord, 0, binCount)
	for i, b := range l.bins {
		if !b.occupied || b.Hits < 1 {
			continue
		}
		bins = append(bins, BinRecord{
			Bin: i, X: b.X, Y: b.Y, Z: b.Z,
			Hits: b.Hits, Heading: b.Heading, LastHit: b.LastHit,
			Path: append([]RibbonPoint(nil), b.Path...),
		})
	}
	// Cells cleared — ribbon polygons are derived live; bins are durable.
	if err := l.db.ReplaceTrackGeometry(l.trackID, l.trackName, bins, nil, l.sessionCount); err != nil {
		return err
	}
	l.dirtyDB = false
	l.lastFlush = time.Now()
	return nil
}

// Snapshot returns offset-polygon ribbons for the map (hit bins only, grow-as-driven).
func (l *Learner) Snapshot() Info {
	if l == nil {
		return Info{}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	info := Info{
		TrackID:      l.trackID,
		TrackName:    l.trackName,
		Revision:     l.revision,
		BinCount:     l.occupiedBins(),
		SessionCount: l.sessionCount,
	}
	// Do not periodically re-push ribbons — that forced UI rebuilds and JSON bloat.
	if l.pushRibbon {
		info.Ribbons = make([]RibbonPath, len(l.ribbons))
		for i, r := range l.ribbons {
			info.Ribbons[i] = RibbonPath{
				Closed: r.Closed,
				Width:  r.Width,
				Points: append([]RibbonPoint(nil), r.Points...),
			}
		}
		l.pushRibbon = false
		l.lastPush = time.Now()
	}
	return info
}

func trimID(s string) string {
	return strings.TrimSpace(s)
}

// absorbSample merges one world sample into a progress bin with heading + lateral gates.
// stall=true: same lapProgress bin while still moving (hairpin) — extend path, allow turning.
func absorbSample(b *binState, x, y, z, heading float64, hasHead bool, nowUnix int64, stall bool) bool {
	if b.occupied && b.HasHead && hasHead && !stall {
		if angleDelta(b.Heading, heading) > maxHeadingDelta {
			return false
		}
	}
	if b.occupied && b.HasHead && b.Hits >= 4 && !stall {
		if lateralOffset(b.X, b.Z, b.Heading, x, z) > maxLateralForHits(b.Hits) {
			return false
		}
	}
	// Junction / ear: thicken along the stroke or extend the tip — never fill interiors.
	if b.occupied && len(b.Path) >= 2 {
		dPoly := distToPolylineXZ(b.Path, x, z)
		last := b.Path[len(b.Path)-1]
		dEnd := math.Hypot(last.X-x, last.Z-z)
		tipReach := stallPathStep * 1.55
		if tipReach < junctionLateral {
			tipReach = junctionLateral
		}
		if dPoly > junctionLateral && dEnd > tipReach {
			return false
		}
	}
	if !b.occupied {
		*b = binState{
			X: x, Y: y, Z: z,
			Heading: heading, HasHead: hasHead,
			Hits: recentHitWeight, LastHit: nowUnix, occupied: true,
		}
		return true
	}

	dist := math.Hypot(x-b.X, z-b.Z)
	if stall || dist >= stallPathStep {
		appendStallPath(b, x, y, z)
	}

	// Weak centroid pull when spatially far so the chord doesn't erase the loop.
	w := float64(recentHitWeight)
	if dist >= stallPathStep || stall {
		w = 0.35
	}
	total := float64(b.Hits) + w
	b.X = (b.X*float64(b.Hits) + x*w) / total
	b.Y = (b.Y*float64(b.Hits) + y*w) / total
	b.Z = (b.Z*float64(b.Hits) + z*w) / total
	b.Hits += recentHitWeight
	b.LastHit = nowUnix
	if hasHead {
		if stall {
			b.Heading, b.HasHead = blendHeading(b.Heading, b.HasHead, heading, w*2)
		} else {
			b.Heading, b.HasHead = blendHeading(b.Heading, b.HasHead, heading, w)
		}
	}
	return true
}

func distToPolylineXZ(path []RibbonPoint, x, z float64) float64 {
	if len(path) == 0 {
		return math.MaxFloat64
	}
	if len(path) == 1 {
		return math.Hypot(path[0].X-x, path[0].Z-z)
	}
	best := math.MaxFloat64
	for i := 0; i < len(path)-1; i++ {
		d := distToSegmentXZ(path[i].X, path[i].Z, path[i+1].X, path[i+1].Z, x, z)
		if d < best {
			best = d
		}
	}
	return best
}

func distToSegmentXZ(ax, az, bx, bz, px, pz float64) float64 {
	dx, dz := bx-ax, bz-az
	len2 := dx*dx + dz*dz
	if len2 < 1e-9 {
		return math.Hypot(px-ax, pz-az)
	}
	t := ((px-ax)*dx + (pz-az)*dz) / len2
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	return math.Hypot(px-(ax+t*dx), pz-(az+t*dz))
}

// bridgeSkippedBins fills short progress gaps when a car jumps bins (hairpin / stall telemetry).
func bridgeSkippedBins(bins []binState, from, to int, s Sample, heading float64, hasHead bool, nowUnix int64) bool {
	if from < 0 || to < 0 || from >= binCount || to >= binCount || from == to {
		return false
	}
	// Forward along progress (including wrap near S/F).
	delta := to - from
	if delta < 0 {
		delta += binCount
	}
	if delta <= 1 || delta > maxHoleBridge {
		return false
	}
	// Lerp from previous bin center toward this sample through skipped progress bins.
	if !bins[from].occupied {
		return false
	}
	ax, ay, az := bins[from].X, bins[from].Y, bins[from].Z
	changed := false
	for step := 1; step < delta; step++ {
		i := (from + step) % binCount
		t := float64(step) / float64(delta)
		x := ax*(1-t) + s.X*t
		y := ay*(1-t) + s.Y*t
		z := az*(1-t) + s.Z*t
		h := heading
		hh := hasHead
		if bins[from].HasHead && hasHead {
			h, hh = blendHeading(bins[from].Heading, true, heading, float64(step))
		}
		if absorbSample(&bins[i], x, y, z, h, hh, nowUnix, false) {
			changed = true
		}
	}
	return changed
}
