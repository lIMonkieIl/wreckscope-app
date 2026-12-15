package app

import (
	"context"
	"math"
	"os"
	"os/exec"
	"runtime"
	"time"

	"wreckscope/internal/racefeed"
	"wreckscope/internal/settings"
	"wreckscope/internal/wreckdb"
)

func (a *App) openTrackLearn() {
	db, err := wreckdb.Open()
	if err != nil {
		a.trackLearn = wreckdb.NewLearner(nil)
	} else {
		a.trackLearn = wreckdb.NewLearner(db)
	}
	// Game track PNGs ship in ui/dist/track-previews (copied from ui/static/track-previews).
	// Soft prior/skeleton only — telemetry thickens along it; not ground truth.
	if a.trackLearn != nil {
		a.trackLearn.SetPriorFS(a.assets, "track-previews")
	}
}

// learnLoop is pipeline B ingest: ~4 Hz samples into the learner. Corridor rebuild
// runs on Learner.StartWorker — never on emit/snapshot.
func (a *App) learnLoop(ctx context.Context) {
	if a.trackLearn == nil {
		return
	}
	a.trackLearn.StartWorker(ctx)
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			a.ingestTrackLearn(now)
		}
	}
}

func (a *App) ingestTrackLearn(now time.Time) {
	if a.trackLearn == nil || a.engine == nil {
		return
	}
	snap := a.engine.Snapshot()
	if !snap.SessionRacing || snap.Race == nil {
		return
	}
	trackID := snap.Race.TrackID
	trackName := snap.Race.TrackName
	if trackName == "" {
		trackName = snap.Race.Track
	}
	a.trackLearn.SetTrack(trackID, trackName)
	a.trackLearn.NoteRaceEpoch(snap.RaceEpoch)

	cars := a.engine.CarsForTrackLearn()
	board := a.engine.BoardForTrackLearn()
	localSlot := -1
	if snap.LocalSlot != nil {
		localSlot = *snap.LocalSlot
	}
	// Player-only SurfaceType (PacketMain CarTire) — never required for pack bots.
	playerSurface, hasPlayerSurface := playerRacingSurface(snap.Player)
	samples := make([]wreckdb.Sample, 0, len(cars))
	for _, c := range cars {
		health := c.Health
		status := c.Status
		onTrack := true
		var progress float64
		hasProgress := false
		lap := 0
		hasLap := false
		if b, ok := board[c.Slot]; ok {
			if b.Health != 0 || health == 0 {
				health = b.Health
			}
			if b.Status != 0 || status == 0 {
				status = b.Status
			}
			if b.HasTrackStatus {
				onTrack = b.TrackStatus == 0
			}
			if b.HasProgress {
				progress = b.Progress
				hasProgress = true
			}
			if b.HasLap {
				lap = b.Lap
				hasLap = true
			}
		}
		if health == 0 {
			continue
		}
		if !racefeed.ParticipantRacing(status, true) {
			continue
		}
		heading, hasHeading := yawFromOrientation(c.Orientation)
		inverted, tilt := roofFromOrientation(c.Orientation)
		if c.Inverted {
			inverted = true
		}
		if c.Tilt > tilt {
			tilt = c.Tilt
		}
		s := wreckdb.Sample{
			X:           c.X,
			Y:           c.Y,
			Z:           c.Z,
			Speed:       c.Speed,
			OnTrack:     onTrack,
			Racing:      true,
			Progress:    progress,
			HasProgress: hasProgress,
			Heading:     heading,
			HasHeading:  hasHeading,
			Lap:         lap,
			HasLap:      hasLap,
			Inverted:    inverted,
			TiltDeg:     tilt,
			Slot:        c.Slot,
			Updated:     c.Updated,
		}
		if c.Slot == localSlot && hasPlayerSurface {
			s.SurfaceType = playerSurface
			s.HasSurface = true
		}
		samples = append(samples, s)
	}
	a.trackLearn.Ingest(samples, now)
}

// playerRacingSurface picks a contact tire SurfaceType from PacketMain CarPlayer.
// Mode among loaded tires; false if no contact load.
func playerRacingSurface(p *racefeed.PlayerTelemetry) (byte, bool) {
	if p == nil {
		return 0, false
	}
	counts := map[byte]int{}
	n := 0
	for _, t := range p.CarPlayer.Tires {
		if t.LoadVertical < 200 {
			continue // airborne / no contact
		}
		counts[t.SurfaceType]++
		n++
	}
	if n == 0 {
		return 0, false
	}
	best, bestN := byte(0), 0
	for st, c := range counts {
		if c > bestN || (c == bestN && st < best) {
			best, bestN = st, c
		}
	}
	return best, true
}

// AckTrackLearnRevision tells the learner which geometry revision the UI holds
// so later snapshots can omit ribbon payloads (Stage 2 lite).
func (a *App) AckTrackLearnRevision(rev uint64) {
	if a.trackLearn == nil {
		return
	}
	a.trackLearn.AckRevision(rev)
}

// enrichTrackLearn attaches last-good ribbons to the snapshot (read-only).
// No ingest / no corridor work — pipeline A/C stay smooth.
func (a *App) enrichTrackLearn(snap *racefeed.Snapshot) {
	if a.trackLearn == nil || snap == nil {
		return
	}
	trackID, trackName := "", ""
	if snap.Race != nil {
		trackID = snap.Race.TrackID
		trackName = snap.Race.TrackName
		if trackName == "" {
			trackName = snap.Race.Track
		}
	}
	a.trackLearn.SetTrack(trackID, trackName)
	// Only count sessions while racing — lobby/enrich epoch churn must not bump.
	if snap.SessionRacing {
		a.trackLearn.NoteRaceEpoch(snap.RaceEpoch)
	}

	info := a.trackLearn.Snapshot()
	tl := &racefeed.TrackLearn{
		TrackID:            info.TrackID,
		GameTrackID:        info.GameTrackID,
		TrackName:          info.TrackName,
		PreviewAssetID:     info.PreviewAssetID,
		Revision:           info.Revision,
		BinCount:           info.BinCount,
		SessionCount:       info.SessionCount,
		Confidence:         info.Confidence,
		BakeReady:          info.BakeReady,
		BakeDataURL:        info.BakeDataURL,
		BakeMinX:           info.BakeMinX,
		BakeMaxX:           info.BakeMaxX,
		BakeMinZ:           info.BakeMinZ,
		BakeMaxZ:           info.BakeMaxZ,
		BakeCount:          info.BakeCount,
		SectorLocked:       info.SectorLocked,
		SectorHasFinish:    info.SectorHasFinish,
		SectorFinishX:      info.SectorFinishX,
		SectorFinishZ:      info.SectorFinishZ,
		SectorFinishHead:   info.SectorFinishHead,
		SectorPathWidth:    info.SectorPathWidth,
		SectorPathClosed:   info.SectorPathClosed,
		SectorOriginOffset: info.SectorOriginOffset,
	}
	if len(info.Ribbons) > 0 {
		tl.Ribbons = make([]racefeed.TrackLearnRibbon, len(info.Ribbons))
		for i, r := range info.Ribbons {
			tl.Ribbons[i] = racefeed.TrackLearnRibbon{
				Closed: r.Closed,
				Width:  r.Width,
				Points: make([]racefeed.TrackLearnPoint, len(r.Points)),
			}
			for j, p := range r.Points {
				tl.Ribbons[i].Points[j] = racefeed.TrackLearnPoint{X: p.X, Y: p.Y, Z: p.Z}
			}
		}
	}
	if len(info.SectorPath) > 0 {
		tl.SectorPath = make([]racefeed.TrackLearnPoint, len(info.SectorPath))
		for i, p := range info.SectorPath {
			tl.SectorPath[i] = racefeed.TrackLearnPoint{X: p.X, Y: p.Y, Z: p.Z}
		}
	}
	snap.TrackLearn = tl
}

func yawFromOrientation(o *[4]float64) (float64, bool) {
	if o == nil {
		return 0, false
	}
	x, y, z, w := o[0], o[1], o[2], o[3]
	n := math.Sqrt(x*x + y*y + z*z + w*w)
	if n < 0.5 || n > 1.5 || math.IsNaN(n) {
		return 0, false
	}
	x /= n
	y /= n
	z /= n
	w /= n
	siny := 2 * (w*y + x*z)
	cosy := 1 - 2*(y*y+z*z)
	return math.Atan2(siny, cosy), true
}

// roofFromOrientation mirrors recovery's up-axis check (R*(0,1,0)).
func roofFromOrientation(o *[4]float64) (inverted bool, tiltDeg float64) {
	if o == nil {
		return false, 0
	}
	qx, qy, qz, qw := o[0], o[1], o[2], o[3]
	n := math.Sqrt(qx*qx + qy*qy + qz*qz + qw*qw)
	if n < 0.5 || n > 1.5 || math.IsNaN(n) {
		return false, 0
	}
	qx /= n
	qy /= n
	qz /= n
	qw /= n
	up := 1 - 2*(qx*qx+qz*qz)
	if up > 1 {
		up = 1
	} else if up < -1 {
		up = -1
	}
	tiltDeg = math.Acos(up) * 180 / math.Pi
	return up < -0.35, tiltDeg
}

func (a *App) DataDirBytes() int64 {
	// Settings-only entry point (cached ~5 min in settings package).
	return settings.DataDirBytes()
}

// OpenDataDir opens %AppData%\WreckScope\ in the OS file manager (Settings).
func (a *App) OpenDataDir() error {
	dir, err := settings.DataDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	switch runtime.GOOS {
	case "windows":
		return exec.Command("explorer", dir).Start()
	case "darwin":
		return exec.Command("open", dir).Start()
	default:
		return exec.Command("xdg-open", dir).Start()
	}
}
