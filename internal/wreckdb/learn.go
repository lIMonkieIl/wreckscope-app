package wreckdb

import (
	"context"
	"io/fs"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	minSpeed        = 14.0 // km/h
	minMoveMetres   = 1.6
	recentHitWeight = 2
)

// Sample is one competitor sample for journey learning.
type Sample struct {
	X, Y, Z     float64
	Speed       float64
	OnTrack     bool
	Racing      bool
	Progress    float64
	HasProgress bool
	Heading     float64
	HasHeading  bool
	VelX        float64 // world XZ velocity from motion Δ (m/s)
	VelZ        float64
	HasVelocity bool
	Lap         int
	HasLap      bool
	Inverted    bool
	TiltDeg     float64
	Slot        int
	Updated     time.Time
	// SurfaceType: player-only CarTire surface (RE SurfaceType). Pack bots omit HasSurface.
	SurfaceType byte
	HasSurface  bool
}

// surfaceRacingLike: player-only asphalt/dirt strip vs runoff/wall (RE SurfaceType).
// TrackStatus NORMAL is not asphalt — foliage/water/slowdown must not widen the ribbon.
func surfaceRacingLike(st byte) bool {
	switch st {
	case 0x1, // SURFACE_TYPE_NOCONTACT
		0x9, // WATER
		0xa, // METAL (often barriers)
		0xb, // WOOD
		0xe, // FOLIAGE
		0xf: // SLOWDOWN
		return false
	default:
		return true // DEFAULT/TARMAC/CONCRETE/GRAVEL/DIRT/MUD/RUMBLE/SAND/ROCKS/SNOW…
	}
}

// Info is learn snapshot metadata; Ribbons are section centreline paths for the map.
type Info struct {
	TrackID        string // learn/store key (LearnStoreID); may be id#slug(name)
	GameTrackID    string // raw Session.trackId from telemetry
	TrackName      string
	PreviewAssetID string // track-previews basename (no .png)
	Revision       uint64
	BinCount       int // section vertex count (UI/compat; was progress-bin count)
	SessionCount   int
	Confidence     float64 // 0..1 progressive confidence (bake gate)
	Ribbons        []RibbonPath
	// Bake: tintable white-mask PNG as data URL + world bounds (pushed when new).
	BakeReady   bool
	BakeDataURL string
	BakeMinX    float64
	BakeMaxX    float64
	BakeMinZ    float64
	BakeMaxZ    float64
	BakeCount   int // kept bake rows for this track (0 or 1 today)
	// Durable sector lock (per LearnStoreID) — survives races; empty until known.
	SectorLocked       bool
	SectorHasFinish    bool // finish known; path may still be waiting for solid geom
	SectorFinishX      float64
	SectorFinishZ      float64
	SectorFinishHead   float64
	SectorPath         []RibbonPoint
	SectorPathWidth    float64
	SectorPathClosed   bool
	SectorOriginOffset float64
}

// Learner v2: journeys → section graph → geometry → ribbons.
// Old progress-bin buildRibbons emit is benched (unused).
type Learner struct {
	mu             sync.Mutex
	db             *DB
	trackID        string // learn/store key = LearnStoreID(gameTrackID, trackName)
	gameTrackID    string // raw Session.trackId
	trackName      string
	previewAssetID string // PNG basename for prior + UI preview
	ribbons        []RibbonPath
	sections       []Section // latest learn candidate (may advance without map push)
	display        []Section // last-good published silhouette
	journeys       []*Journey
	active         map[int]*Journey // slot → open journey
	sessionCount   int
	lastRaceEpoch  uint64
	epochArmed     bool
	revision       uint64
	ackedRevision  uint64 // UI-held geometry rev; Snapshot omits ribbons while equal
	dirtyDB        bool
	geomDirty      bool
	pushRibbon     bool
	lastFlush      time.Time
	lastRebuild    time.Time
	flushEvery     time.Duration
	rebuildEvery   time.Duration
	lastSlotXZ     map[int][2]float64
	lastLap        map[int]int // slot → last seen lap (finish capture)
	nextJourneyID  int64
	// Durable sectors (LearnStoreID) — finish + solid path; not cleared on raceEpoch.
	sectorLocked     bool
	sectorFinishX    float64
	sectorFinishZ    float64
	sectorFinishHead float64
	sectorHasFinish  bool
	sectorPath       []RibbonPoint
	sectorPathWidth  float64
	sectorPathClosed bool
	sectorOriginOff  float64
	// Bake publish (background; Snapshot pushes data URL once).
	bakeMeta    *BakeMeta
	bakeDataURL string
	bakeCount   int // kept bake rows for this track (from DB / restore)
	pushBake    bool
	bakeGen     uint64 // cancels stale bake goroutines
	// Soft prior (optional snap after geometry).
	priorFS  fs.FS
	priorDir string
	prior    *priorSkeleton
	// Pipeline B: background corridor rebuild (never on snapshot/UI path).
	rebuildGen    uint64
	workerOnce    sync.Once
	workerStarted atomic.Bool
}

// NewLearner wraps an open DB (db may be nil → memory-only).
func NewLearner(db *DB) *Learner {
	return &Learner{
		db:           db,
		flushEvery:   30 * time.Second,
		// Pipeline B cadence — rarer publish = fewer UI silhouette swaps (Monkie rare hitch).
		rebuildEvery: 4 * time.Second,
		lastSlotXZ:   map[int][2]float64{},
		lastLap:      map[int]int{},
		active:       map[int]*Journey{},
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

func (l *Learner) rebuildLocked() {
	all := l.collectJourneysLocked()
	l.ensurePriorFitFromJourneys(all)
	priorPts := l.priorPtsLocked()
	prev := l.sections
	if len(l.display) > 0 {
		prev = l.display
	}
	built := computeSections(all, prev, l.sessionCount, priorPts)
	if len(built) == 0 {
		if len(l.display) > 0 {
			l.ribbons = sectionsToRibbons(l.display)
		} else if len(l.sections) > 0 {
			l.ribbons = sectionsToRibbons(l.sections)
		}
		return
	}
	l.applyBuiltSectionsLocked(built)
}

func (l *Learner) collectJourneysLocked() []*Journey {
	// Hygiene runs on trim/epoch only — rebuild must not drop short closed
	// journeys (teleport stubs) that tests and discontinuity bookkeeping need.
	all := make([]*Journey, 0, len(l.journeys)+len(l.active)+4)
	all = append(all, l.journeys...)
	for _, j := range l.active {
		if j != nil && len(j.Samples) >= 2 {
			all = append(all, j)
		}
	}
	return all
}

func (l *Learner) priorPtsLocked() []RibbonPoint {
	if l.prior == nil || !l.prior.fitted || !l.prior.validated {
		return nil
	}
	return append([]RibbonPoint(nil), l.prior.Pts...)
}

// computeSections: heavy corridor work — safe to run without the learner lock.
// priorPts must be copied under lock before calling.
func computeSections(all []*Journey, prev []Section, sessionCount int, priorPts []RibbonPoint) []Section {
	built := buildSectionsFromJourneys(all, sessionCount)
	if len(built) == 0 {
		return nil
	}
	// Progressive beauty: reinforce prior-race geometry where new consensus agrees.
	built = blendSectionsProgressive(prev, built, sessionCount)
	blend := priorSnapBlendForSessions(sessionCount)
	for i := range built {
		built[i].Points = snapRibbonToPriorWeighted(built[i].Points, priorPts, blend)
	}
	// Cover is mandatory AFTER any blend/prior warp — otherwise outer driven
	// lines fall outside the fill (2129 hard fail).
	return ensureDrivenCover(built, all)
}

// sectionsGeomStable: true when next is only a refine of prev — do not bump
// revision / push ribbons. Thresholds are intentionally loose so mid-race
// corridor rebuilds (~rebuildEvery) do not thrash the live map silhouette.
// Length growth (new lobe / left return) is never "stable" — coverage must publish.
func sectionsGeomStable(prev, next []Section) bool {
	if len(prev) != len(next) {
		return false
	}
	if len(next) == 0 {
		return true
	}
	const maxMean = 8.0
	const maxWidth = 2.5
	used := make([]bool, len(prev))
	for i := range next {
		best, bestD := -1, math.MaxFloat64
		for j := range prev {
			if used[j] || len(prev[j].Points) < 2 || len(next[i].Points) < 2 {
				continue
			}
			d := meanNearestDist(next[i].Points, prev[j].Points)
			if d < bestD {
				bestD = d
				best = j
			}
		}
		if best < 0 || bestD > maxMean {
			return false
		}
		if math.Abs(prev[best].Width-next[i].Width) > maxWidth {
			return false
		}
		if meanNearestDist(prev[best].Points, next[i].Points) > maxMean*1.25 {
			return false
		}
		// Incomplete map fix: growing centreline (new return/lobe) must publish.
		prevLen := polylineLength(prev[best].Points)
		nextLen := polylineLength(next[i].Points)
		if prevLen > 40 && nextLen > prevLen*1.12 {
			return false
		}
		used[best] = true
	}
	return true
}

// applyBuiltSectionsLocked updates the learn candidate always; map ribbons only
// when the candidate is a first paint, a meaningful refine past geomStable, and
// clearly better than last-good (stricter after settleSessionFloor sessions).
func (l *Learner) applyBuiltSectionsLocked(built []Section) bool {
	if len(built) == 0 {
		return false
	}
	baseline := l.display
	if len(baseline) == 0 {
		baseline = l.sections
	}
	if len(baseline) > 0 && sectionsGeomStable(baseline, built) {
		l.sections = built
		l.maybeLockSectorPathLocked()
		return false
	}
	if len(baseline) > 0 && !publishClearlyBetter(baseline, built, l.sessionCount) {
		// Hold last-good display; keep learning on the candidate.
		l.sections = built
		l.maybeLockSectorPathLocked()
		return false
	}
	return l.promoteDisplayLocked(built)
}

func (l *Learner) promoteDisplayLocked(built []Section) bool {
	l.sections = built
	l.display = cloneSections(built)
	l.ribbons = sectionsToRibbons(l.display)
	l.revision++
	l.pushRibbon = true
	l.dirtyDB = true
	l.savePublishLocked("")
	l.maybeEnqueueBakeLocked()
	l.maybeLockSectorPathLocked()
	return true
}

func (l *Learner) savePublishLocked(note string) {
	if l.db == nil || l.trackID == "" {
		return
	}
	src := l.display
	if len(src) == 0 {
		src = l.sections
	}
	if len(src) == 0 {
		return
	}
	recs := make([]SectionRecord, 0, len(src))
	for _, s := range src {
		if len(s.Points) < 2 {
			continue
		}
		recs = append(recs, SectionRecord{
			Points: append([]RibbonPoint(nil), s.Points...),
			Closed: s.Closed,
			Hits:   s.Hits,
			Width:  s.Width,
		})
	}
	if len(recs) == 0 {
		return
	}
	_, _ = l.db.SaveTrackPublish(l.trackID, l.revision, recs, note)
}

func sectionsToRibbons(sections []Section) []RibbonPath {
	// One ribbon per learned section — no open-X arc split for paint.
	// Splitting + per-arc edges left internal seams at merges (smoke9); Monkie
	// wants one blended silhouette (crossover as shape, not painted lanes).
	out := make([]RibbonPath, 0, len(sections))
	for _, s := range sections {
		if len(s.Points) < 2 {
			continue
		}
		out = append(out, RibbonPath{
			Points: append([]RibbonPoint(nil), s.Points...),
			Closed: s.Closed,
			Width:  s.Width,
		})
	}
	return out
}

func (l *Learner) ensurePriorFitFromJourneys(journeys []*Journey) {
	if l.prior == nil || l.prior.fitted || len(l.prior.pix) < 24 {
		return
	}
	var world []RibbonPoint
	for _, j := range journeys {
		if j == nil {
			continue
		}
		for _, s := range j.Samples {
			world = append(world, RibbonPoint{X: s.X, Y: s.Y, Z: s.Z})
			if len(world) > 200 {
				break
			}
		}
		if len(world) > 200 {
			break
		}
	}
	if len(world) < priorMinWorldPts {
		return
	}
	fitted := fitPriorToWorld(l.prior.pix, world)
	if len(fitted) < 24 {
		return
	}
	ordered := orderSkeletonPolyline(fitted)
	score := priorAlignmentScore(ordered, journeys)
	l.prior.Pts = ordered
	l.prior.fitted = true
	// Quality gate: refuse snap when journeys sit far from the fitted PNG skeleton.
	l.prior.validated = score <= priorMaxMeanDist
}

// SetTrack switches the active layout. Store key is LearnStoreID(trackID, trackName)
// so colliding Session.trackId values (e.g. Moorfield Race vs Crash) do not mix.
// Sticky: once a store key is chosen for a gameTrackID, mid-session name fill-in
// must not remint (sess 2→1 / wipe). Real layout changes (Race↔Crash) still remint.
func (l *Learner) SetTrack(trackID, trackName string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	rawID := trimID(trackID)
	if rawID == "" {
		return
	}
	name := strings.TrimSpace(trackName)
	if name == "" && rawID == l.gameTrackID {
		name = l.trackName
	}
	storeID, remint := stickyLearnStoreID(l.trackID, l.gameTrackID, l.trackName, rawID, name)
	if storeID == "" {
		return
	}
	if !remint {
		if name != "" {
			l.trackName = name
		}
		l.gameTrackID = rawID
		nextPreview := PreviewAssetID(rawID, name, l.priorHasLocked)
		if nextPreview != l.previewAssetID {
			// Preview asset changed without store switch — keep journeys, refresh prior only.
			l.loadPriorLocked(rawID, name)
			l.revision++
			l.pushRibbon = true
		}
		return
	}
	_ = l.flushLocked()
	l.trackID = storeID
	l.gameTrackID = rawID
	l.trackName = name
	l.ribbons = nil
	l.sections = nil
	l.display = nil
	l.journeys = nil
	l.active = map[int]*Journey{}
	l.sessionCount = 1
	l.lastRaceEpoch = 0
	l.epochArmed = false
	l.ackedRevision = 0
	l.pushRibbon = true
	l.geomDirty = false
	l.rebuildGen++ // cancel in-flight pipeline B rebuild
	l.lastSlotXZ = map[int][2]float64{}
	l.lastLap = map[int]int{}
	l.nextJourneyID = 1
	l.bakeMeta = nil
	l.bakeDataURL = ""
	l.bakeCount = 0
	l.pushBake = false
	l.bakeGen++
	l.clearSectorStateLocked()
	l.loadPriorLocked(rawID, name)
	if l.db != nil {
		if meta, err := l.db.LoadTrack(storeID); err == nil {
			if meta.SessionCount > 0 {
				l.sessionCount = meta.SessionCount
			}
			if meta.Name != "" && name == "" {
				l.trackName = meta.Name
			}
		}
		if loaded, err := l.db.LoadJourneys(storeID); err == nil && len(loaded) > 0 {
			l.journeys = loaded
			l.trimJourneysLocked()
			maxID := int64(0)
			for _, j := range l.journeys {
				if j != nil && j.ID > maxID {
					maxID = j.ID
				}
			}
			l.nextJourneyID = maxID
		}
		if loaded, err := l.db.LoadSections(storeID); err == nil && len(loaded) > 0 {
			l.sections = make([]Section, 0, len(loaded))
			for _, s := range loaded {
				l.sections = append(l.sections, Section{
					Points: append([]RibbonPoint(nil), s.Points...),
					Closed: s.Closed,
					Hits:   s.Hits,
					Width:  s.Width,
				})
			}
			l.display = cloneSections(l.sections)
			l.ribbons = sectionsToRibbons(l.display)
		}
		l.loadSectorAnchorLocked(storeID)
		// Rebuild from persisted journeys when present (sections are display cache).
		if len(l.journeys) > 0 {
			l.rebuildLocked()
		}
		l.maybeRestoreBakeLocked()
	}
	l.dirtyDB = len(l.sections) > 0 || len(l.journeys) > 0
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
	// Close open journeys — new race starts fresh continuous drives.
	for slot, j := range l.active {
		if j != nil && len(j.Samples) >= 2 {
			j.Closed = true
			l.journeys = append(l.journeys, j)
		}
		delete(l.active, slot)
	}
	l.trimJourneysLocked()
	// Stronger progressive decay: halve hits, drop weak sections below session floor.
	floor := minHitsForSession(l.sessionCount)
	kept := l.sections[:0]
	for i := range l.sections {
		l.sections[i].Hits = l.sections[i].Hits / 2
		if l.sections[i].Hits >= floor && len(l.sections[i].Points) >= 2 {
			kept = append(kept, l.sections[i])
		}
	}
	l.sections = kept
	// Prefer recent journeys: drop oldest third when over half the cap after a new race.
	if len(l.journeys) > maxTrackJourneys/2 {
		drop := len(l.journeys) / 3
		if drop > 0 && drop < len(l.journeys) {
			l.journeys = l.journeys[drop:]
		}
	}
	// Never push decayed geom onto the map — last-good display stays until a
	// clearly better rebuild promotes (holes at sess 7/18 came from epoch rewrite).
	l.geomDirty = true
	l.rebuildGen++ // cancel in-flight rebuild
	l.lastRebuild = time.Time{} // due on next worker tick
	l.dirtyDB = true
	// Unit tests (no StartWorker): sync rebuild once. Production: StartWorker owns it.
	if !l.workerStarted.Load() {
		all := l.collectJourneysLocked()
		l.ensurePriorFitFromJourneys(all)
		priorPts := l.priorPtsLocked()
		prev := cloneSections(l.display)
		if len(prev) == 0 {
			prev = cloneSections(l.sections)
		}
		session := l.sessionCount
		track := l.trackID
		l.geomDirty = false
		l.lastRebuild = time.Now()
		l.mu.Unlock()
		built := computeSections(all, prev, session, priorPts)
		l.mu.Lock()
		if l.trackID == track {
			l.applyBuiltSectionsLocked(built)
		}
		_ = l.flushLocked()
	}
}

func (l *Learner) trimJourneysLocked() {
	// Hygiene only under pressure — every-ingest prune ate short teleport stubs.
	if len(l.journeys) > maxTrackJourneys/2 {
		l.journeys = pruneJourneysHygiene(l.journeys)
	}
	if len(l.journeys) <= maxTrackJourneys {
		return
	}
	l.journeys = l.journeys[len(l.journeys)-maxTrackJourneys:]
}

// Ingest appends samples onto per-slot journeys only (pipeline B).
// Never runs corridor rebuild here — that blocked emit/snapshot ~2–3s.
func (l *Learner) Ingest(samples []Sample, now time.Time) {
	if l == nil || l.trackID == "" || len(samples) == 0 {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	changed := false
	for _, s := range samples {
		if !s.Racing || !s.OnTrack || s.Speed < minSpeed {
			continue
		}
		// Player-only surface gate (bots have no tire surface in UDP).
		if s.HasSurface && !surfaceRacingLike(s.SurfaceType) {
			continue
		}
		if s.Inverted || s.TiltDeg >= 55 {
			continue
		}
		if !s.Updated.IsZero() && now.Sub(s.Updated) > 2*time.Second {
			continue
		}
		heading := s.Heading
		hasHead := s.HasHeading
		if prev, ok := l.lastSlotXZ[s.Slot]; ok {
			dx, dz := s.X-prev[0], s.Z-prev[1]
			moved := math.Hypot(dx, dz)
			if moved < minMoveMetres {
				l.lastSlotXZ[s.Slot] = [2]float64{s.X, s.Z}
				continue
			}
			if moved >= 0.75 {
				heading = math.Atan2(dx, dz)
				hasHead = true
			}
			dt := 0.25
			if !s.Updated.IsZero() {
				if j := l.active[s.Slot]; j != nil {
					if last, ok := j.last(); ok && !last.T.IsZero() {
						sec := s.Updated.Sub(last.T).Seconds()
						if sec > 0.02 && sec < 2.5 {
							dt = sec
						}
					}
				}
			}
			s.VelX = dx / dt
			s.VelZ = dz / dt
			s.HasVelocity = true
		}
		s.Heading = heading
		s.HasHeading = hasHead

		j := l.active[s.Slot]
		if j != nil {
			if last, ok := j.last(); ok && shouldSplitJourney(last, s, now) {
				j.Closed = true
				if len(j.Samples) >= 1 {
					l.journeys = append(l.journeys, j)
				}
				j = nil
				delete(l.active, s.Slot)
			}
		}
		if j == nil {
			l.nextJourneyID++
			j = &Journey{ID: l.nextJourneyID, Slot: s.Slot}
			l.active[s.Slot] = j
		}
		before := len(j.Samples)
		appendJourneySample(j, s, now)
		if len(j.Samples) != before {
			changed = true
		}
		l.lastSlotXZ[s.Slot] = [2]float64{s.X, s.Z}
		l.noteLapFinishLocked(s)
	}
	if changed {
		l.dirtyDB = true
		l.geomDirty = true
		l.trimJourneysLocked()
	}
	// Unit tests (no StartWorker): keep sync rebuild-when-due. Production worker owns this.
	if !l.workerStarted.Load() {
		due := l.geomDirty && (l.rebuildEvery <= 0 || l.lastRebuild.IsZero() || now.Sub(l.lastRebuild) >= l.rebuildEvery)
		if due {
			track := l.trackID
			session := l.sessionCount
			all := l.collectJourneysLocked()
			l.ensurePriorFitFromJourneys(all)
			priorPts := l.priorPtsLocked()
			prev := make([]Section, len(l.sections))
			copy(prev, l.sections)
			for i := range prev {
				prev[i].Points = append([]RibbonPoint(nil), l.sections[i].Points...)
			}
			l.lastRebuild = now
			l.geomDirty = false
			l.mu.Unlock()
			built := computeSections(all, prev, session, priorPts)
			l.mu.Lock()
			if l.trackID == track {
				l.applyBuiltSectionsLocked(built)
			}
		}
		if l.dirtyDB && (l.lastFlush.IsZero() || now.Sub(l.lastFlush) >= l.flushEvery) {
			_ = l.flushLocked()
		}
	}
}

// StartWorker runs pipeline B: corridor rebuild + flush off the snapshot path.
func (l *Learner) StartWorker(ctx context.Context) {
	if l == nil {
		return
	}
	l.workerOnce.Do(func() {
		l.workerStarted.Store(true)
		go func() {
			tick := time.NewTicker(200 * time.Millisecond)
			defer tick.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case now := <-tick.C:
					l.rebuildIfDue(now)
				}
			}
		}()
	})
}

// rebuildIfDue computes corridor off-lock and atomically installs last-good ribbons.
func (l *Learner) rebuildIfDue(now time.Time) {
	if l == nil {
		return
	}
	l.mu.Lock()
	due := l.geomDirty && (l.rebuildEvery <= 0 || l.lastRebuild.IsZero() || now.Sub(l.lastRebuild) >= l.rebuildEvery)
	if !due {
		if l.dirtyDB && (l.lastFlush.IsZero() || now.Sub(l.lastFlush) >= l.flushEvery) {
			_ = l.flushLocked()
		}
		l.mu.Unlock()
		return
	}
	track := l.trackID
	session := l.sessionCount
	all := l.collectJourneysLocked()
	l.ensurePriorFitFromJourneys(all)
	priorPts := l.priorPtsLocked()
	prev := make([]Section, len(l.sections))
	copy(prev, l.sections)
	for i := range prev {
		prev[i].Points = append([]RibbonPoint(nil), l.sections[i].Points...)
	}
	l.lastRebuild = now
	l.geomDirty = false
	l.rebuildGen++
	gen := l.rebuildGen
	l.mu.Unlock()

	built := computeSections(all, prev, session, priorPts)

	l.mu.Lock()
	defer l.mu.Unlock()
	if l.trackID != track || gen != l.rebuildGen {
		return // superseded by track switch or newer rebuild
	}
	l.applyBuiltSectionsLocked(built)
	if l.dirtyDB && (l.lastFlush.IsZero() || now.Sub(l.lastFlush) >= l.flushEvery) {
		_ = l.flushLocked()
	}
}

// Flush persists section geometry.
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
	if l.geomDirty {
		all := l.collectJourneysLocked()
		l.ensurePriorFitFromJourneys(all)
		priorPts := l.priorPtsLocked()
		prev := make([]Section, len(l.sections))
		copy(prev, l.sections)
		for i := range prev {
			prev[i].Points = append([]RibbonPoint(nil), l.sections[i].Points...)
		}
		built := computeSections(all, prev, l.sessionCount, priorPts)
		l.geomDirty = false
		l.lastRebuild = time.Now()
		l.applyBuiltSectionsLocked(built)
	}
	flushSrc := l.display
	if len(flushSrc) == 0 {
		flushSrc = l.sections
	}
	recs := make([]SectionRecord, 0, len(flushSrc))
	for _, s := range flushSrc {
		if len(s.Points) < 2 {
			continue
		}
		recs = append(recs, SectionRecord{
			Points: append([]RibbonPoint(nil), s.Points...),
			Closed: s.Closed,
			Hits:   s.Hits,
			Width:  s.Width,
		})
	}
	js := make([]*Journey, 0, len(l.journeys)+len(l.active))
	js = append(js, l.journeys...)
	for _, j := range l.active {
		if j != nil && len(j.Samples) >= 2 {
			js = append(js, j)
		}
	}
	if err := l.db.ReplaceTrackLearn(l.trackID, l.trackName, recs, js, l.sessionCount); err != nil {
		return err
	}
	l.dirtyDB = false
	l.lastFlush = time.Now()
	return nil
}

// AckRevision notes the geometry revision the UI is holding (Stage 2 lite).
// Snapshot omits ribbon payloads while ackedRevision == revision.
func (l *Learner) AckRevision(rev uint64) {
	if l == nil || rev == 0 {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if rev > l.ackedRevision {
		l.ackedRevision = rev
	}
	if l.ackedRevision == l.revision {
		l.pushRibbon = false
	}
}

// Snapshot returns learn metadata every time; ribbons only when the UI does not
// yet hold this geometry revision (ackedRevision != revision).
func (l *Learner) Snapshot() Info {
	if l == nil {
		return Info{}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	verts := 0
	for _, r := range l.ribbons {
		verts += len(r.Points)
	}
	confSrc := l.display
	if len(confSrc) == 0 {
		confSrc = l.sections
	}
	conf := TrackConfidence(confSrc, l.sessionCount)
	if conf < 0 {
		conf = 0
	}
	if conf > 1 {
		conf = 1
	}
	info := Info{
		TrackID:        l.trackID,
		GameTrackID:    l.gameTrackID,
		TrackName:      l.trackName,
		PreviewAssetID: l.previewAssetID,
		Revision:       l.revision,
		BinCount:       verts,
		SessionCount:   l.sessionCount,
		Confidence:     conf, // 0..1 only — never vertex/bin counts
		BakeReady:      ShouldPublishBake(conf) && l.bakeDataURL != "" && l.bakeMeta != nil,
		BakeCount:      l.bakeCount,
	}
	if l.sectorHasFinish {
		info.SectorHasFinish = true
		info.SectorFinishX = l.sectorFinishX
		info.SectorFinishZ = l.sectorFinishZ
		info.SectorFinishHead = l.sectorFinishHead
	}
	if l.sectorLocked && len(l.sectorPath) >= 2 {
		info.SectorLocked = true
		info.SectorPathWidth = l.sectorPathWidth
		info.SectorPathClosed = l.sectorPathClosed
		info.SectorOriginOffset = l.sectorOriginOff
		info.SectorPath = append([]RibbonPoint(nil), l.sectorPath...)
	}
	if info.BakeReady && l.bakeMeta != nil {
		info.BakeMinX = l.bakeMeta.MinX
		info.BakeMaxX = l.bakeMeta.MaxX
		info.BakeMinZ = l.bakeMeta.MinZ
		info.BakeMaxZ = l.bakeMeta.MaxZ
	}
	if info.BakeCount <= 0 && l.bakeMeta != nil && l.bakeDataURL != "" {
		info.BakeCount = 1
	}
	// Stage 2 lite: ship ribbons only until UI acks this revision (or force push).
	if len(l.ribbons) > 0 && (l.pushRibbon || l.revision != l.ackedRevision) {
		info.Ribbons = make([]RibbonPath, len(l.ribbons))
		for i, r := range l.ribbons {
			info.Ribbons[i] = RibbonPath{
				Closed: r.Closed,
				Width:  r.Width,
				Points: append([]RibbonPoint(nil), r.Points...),
			}
		}
		l.pushRibbon = false
	}
	if l.pushBake && l.bakeDataURL != "" {
		info.BakeDataURL = l.bakeDataURL
		l.pushBake = false
	} else if info.BakeReady {
		// Keep URL available after first push so UI can recover after remount.
		info.BakeDataURL = l.bakeDataURL
	}
	return info
}

func trimID(s string) string {
	return strings.TrimSpace(s)
}

func (l *Learner) clearSectorStateLocked() {
	l.sectorLocked = false
	l.sectorHasFinish = false
	l.sectorFinishX = 0
	l.sectorFinishZ = 0
	l.sectorFinishHead = 0
	l.sectorPath = nil
	l.sectorPathWidth = 0
	l.sectorPathClosed = false
	l.sectorOriginOff = 0
}

func (l *Learner) loadSectorAnchorLocked(storeID string) {
	if l.db == nil || storeID == "" {
		return
	}
	a, err := l.db.LoadSectorAnchor(storeID)
	if err != nil || a == nil || len(a.PathPoints) < 2 {
		return
	}
	l.sectorHasFinish = true
	l.sectorFinishX = a.FinishX
	l.sectorFinishZ = a.FinishZ
	l.sectorFinishHead = a.FinishHeading
	l.sectorPath = append([]RibbonPoint(nil), a.PathPoints...)
	l.sectorPathWidth = a.PathWidth
	l.sectorPathClosed = a.PathClosed
	l.sectorOriginOff = a.OriginOffset
	l.sectorLocked = true
}

func (l *Learner) noteLapFinishLocked(s Sample) {
	if !s.HasLap {
		return
	}
	prev, seen := l.lastLap[s.Slot]
	l.lastLap[s.Slot] = s.Lap
	if l.sectorLocked || l.sectorHasFinish {
		return
	}
	if !seen || s.Lap != prev+1 {
		return
	}
	if !s.HasHeading || math.IsNaN(s.Heading) || math.IsInf(s.Heading, 0) {
		return
	}
	// True finish = lap-line crossing (not start grid).
	l.sectorHasFinish = true
	l.sectorFinishX = s.X
	l.sectorFinishZ = s.Z
	l.sectorFinishHead = s.Heading
	l.maybeLockSectorPathLocked()
}

func (l *Learner) maybeLockSectorPathLocked() {
	if !l.sectorHasFinish {
		return
	}
	src := l.display
	if len(src) == 0 {
		src = l.sections
	}
	pts, width, closed, ok := solidSectorPath(src)
	asphalt := ok
	if !ok {
		// Ribbons still fragmented — fall back to a solid closed journey.
		pts, width, closed, ok = solidPathFromJourneys(l.journeys, l.active)
	}
	if !ok {
		return
	}
	width = math.Max(width, maxSectionWidth(src))
	if width < 8 {
		width = 8
	}
	origin := nearestArcOnPathHeading(pts, closed, l.sectorFinishX, l.sectorFinishZ, l.sectorFinishHead, true)
	if l.sectorLocked {
		// Upgrade journey lock → asphalt + heading-aware origin (paperclip strand).
		originShift := math.Abs(origin - l.sectorOriginOff)
		if l.sectorPathClosed && l.sectorPathWidth > 0 {
			if originShift > l.sectorPathWidth*0.5 && originShift > 8 {
				l.sectorOriginOff = origin
				l.saveSectorAnchorLocked()
			}
		}
		if asphalt && (width > l.sectorPathWidth+0.5 || len(pts) > len(l.sectorPath)+4) {
			l.sectorPath = pts
			l.sectorPathWidth = width
			l.sectorPathClosed = closed
			l.sectorOriginOff = origin
			l.saveSectorAnchorLocked()
		}
		return
	}
	l.sectorPath = pts
	l.sectorPathWidth = width
	l.sectorPathClosed = closed
	l.sectorOriginOff = origin
	l.sectorLocked = true
	l.saveSectorAnchorLocked()
}

func maxSectionWidth(secs []Section) float64 {
	w := 0.0
	for _, s := range secs {
		if s.Width > w {
			w = s.Width
		}
	}
	return w
}

func (l *Learner) saveSectorAnchorLocked() {
	if l.db == nil || l.trackID == "" || !l.sectorLocked || len(l.sectorPath) < 2 {
		return
	}
	_ = l.db.SaveSectorAnchor(&SectorAnchor{
		TrackID:        l.trackID,
		FinishX:        l.sectorFinishX,
		FinishZ:        l.sectorFinishZ,
		FinishHeading:  l.sectorFinishHead,
		PathPoints:     append([]RibbonPoint(nil), l.sectorPath...),
		PathWidth:      l.sectorPathWidth,
		PathClosed:     l.sectorPathClosed,
		OriginOffset:   l.sectorOriginOff,
		SessionsAtLock: l.sessionCount,
	})
}
