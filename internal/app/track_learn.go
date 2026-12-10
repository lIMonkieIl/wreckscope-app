package app

import (
	"math"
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
	a.trackLearn.NoteRaceEpoch(snap.RaceEpoch)

	if snap.SessionRacing && a.engine != nil {
		now := time.Now()
		// ~4 Hz ingest — snapshot loop is ~30 fps; learning every frame was the lag.
		if a.lastLearnIngest.IsZero() || now.Sub(a.lastLearnIngest) >= 250*time.Millisecond {
			a.lastLearnIngest = now
			cars := a.engine.CarsForTrackLearn()
			board := a.engine.BoardForTrackLearn()
			samples := make([]wreckdb.Sample, 0, len(cars))
			for _, c := range cars {
				health := c.Health
				status := c.Status
				onTrack := true
				var progress float64
				hasProgress := false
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
				samples = append(samples, wreckdb.Sample{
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
					Inverted:    inverted,
					TiltDeg:     tilt,
					Slot:        c.Slot,
					Updated:     c.Updated,
				})
			}
			a.trackLearn.Ingest(samples, now)
		}
	}

	info := a.trackLearn.Snapshot()
	tl := &racefeed.TrackLearn{
		TrackID:      info.TrackID,
		TrackName:    info.TrackName,
		Revision:     info.Revision,
		BinCount:     info.BinCount,
		SessionCount: info.SessionCount,
		// DataDirBytes is Settings-only (App.DataDirBytes) — never on this hot path.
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
