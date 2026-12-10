package wreckdb

import (
	"math"
	"strings"
	"sync"
	"time"
)

const (
	minSpeed        = 3.0 // km/h
	recentHitWeight = 2
	// Reject samples whose heading fights the bin's established direction.
	maxHeadingDelta = 2.0 // ~115°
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
	pushRibbon    bool
	lastFlush     time.Time
	lastPush      time.Time
	lastRebuild   time.Time
	flushEvery    time.Duration
	rebuildEvery  time.Duration
	lastSlotXZ    map[int][2]float64
}

// NewLearner wraps an open DB (db may be nil → memory-only).
func NewLearner(db *DB) *Learner {
	return &Learner{
		db:           db,
		bins:         make([]binState, binCount),
		flushEvery:   5 * time.Second,
		rebuildEvery: 1500 * time.Millisecond,
		lastSlotXZ:   map[int][2]float64{},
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
	l.ribbons = buildRibbons(l.bins, l.sessionCount)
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
		if !s.Racing || !s.OnTrack || s.Speed <= minSpeed {
			continue
		}
		if !s.Updated.IsZero() && now.Sub(s.Updated) > 2*time.Second {
			continue
		}
		heading := s.Heading
		hasHead := s.HasHeading
		if prev, ok := l.lastSlotXZ[s.Slot]; ok {
			dx, dz := s.X-prev[0], s.Z-prev[1]
			if math.Hypot(dx, dz) >= 0.75 {
				heading = math.Atan2(dx, dz)
				hasHead = true
			}
		}
		l.lastSlotXZ[s.Slot] = [2]float64{s.X, s.Z}

		if !s.HasProgress {
			continue
		}
		bi := progressBin(s.Progress)
		b := l.bins[bi]
		if b.occupied && b.HasHead && hasHead {
			if angleDelta(b.Heading, heading) > maxHeadingDelta {
				continue
			}
		}
		w := float64(recentHitWeight)
		if !b.occupied {
			l.bins[bi] = binState{
				X: s.X, Y: s.Y, Z: s.Z,
				Heading: heading, HasHead: hasHead,
				Hits: recentHitWeight, LastHit: nowUnix, occupied: true,
			}
			changed = true
			continue
		}
		total := float64(b.Hits) + w
		b.X = (b.X*float64(b.Hits) + s.X*w) / total
		b.Y = (b.Y*float64(b.Hits) + s.Y*w) / total
		b.Z = (b.Z*float64(b.Hits) + s.Z*w) / total
		b.Hits += recentHitWeight
		b.LastHit = nowUnix
		if hasHead {
			b.Heading, b.HasHead = blendHeading(b.Heading, b.HasHead, heading, w)
		}
		l.bins[bi] = b
		changed = true
	}

	rebuild := changed || l.lastRebuild.IsZero() || now.Sub(l.lastRebuild) >= l.rebuildEvery
	if rebuild {
		l.rebuildLocked()
		l.lastRebuild = now
		if changed {
			l.revision++
			l.dirtyDB = true
			l.pushRibbon = true
		} else if len(l.ribbons) > 0 {
			l.pushRibbon = true
			l.revision++
		}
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
	l.rebuildLocked()
	bins := make([]BinRecord, 0, binCount)
	for i, b := range l.bins {
		if !b.occupied || b.Hits < 1 {
			continue
		}
		bins = append(bins, BinRecord{
			Bin: i, X: b.X, Y: b.Y, Z: b.Z,
			Hits: b.Hits, Heading: b.Heading, LastHit: b.LastHit,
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
	if !l.pushRibbon && len(l.ribbons) > 0 &&
		(l.lastPush.IsZero() || time.Since(l.lastPush) >= 30*time.Second) {
		l.pushRibbon = true
	}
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
