package wreckdb

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"time"
)

// LiveBakePublish enables background bake of the active published snapshot.
// Phase E: ON carefully — bake from published only; map must keep live SVG visible
// until bake is proven in WebView (smoke15 hid SVG when mask failed → no road).
var LiveBakePublish = true

// BakeConfidenceMin gates publishing a bake data URL to the map.
const BakeConfidenceMin = 0.70

// BakeMeta is world-bound metadata for a baked track image (tintable mask).
type BakeMeta struct {
	TrackID    string  `json:"trackId"`
	Revision   uint64  `json:"revision"`
	Confidence float64 `json:"confidence"`
	Sessions   int     `json:"sessions"`
	MinX       float64 `json:"minX"`
	MaxX       float64 `json:"maxX"`
	MinZ       float64 `json:"minZ"`
	MaxZ       float64 `json:"maxZ"`
	WidthPx    int     `json:"widthPx"`
	HeightPx   int     `json:"heightPx"`
	BakedAt    string  `json:"bakedAt"`
	Path       string  `json:"path"`
}

// TrackConfidence estimates 0..1 progressive confidence for bake gating.
// Uses session count + section hit mass (not a second geometry store).
func TrackConfidence(sections []Section, sessions int) float64 {
	if len(sections) == 0 {
		return 0
	}
	if sessions < 1 {
		sessions = 1
	}
	// Session ramp: session 1 weak, ~5 races → mid, 10+ → strong.
	sess := float64(sessions)
	sessScore := sess / (sess + 4.0) // 1→0.20, 3→0.43, 5→0.56, 10→0.71, 20→0.83

	floor := minHitsForSession(sessions)
	hitOK, hitN := 0, 0
	span := 0.0
	for _, s := range sections {
		if len(s.Points) < 2 {
			continue
		}
		hitN++
		if s.Hits >= floor {
			hitOK++
		}
		for i := 1; i < len(s.Points); i++ {
			span += math.Hypot(s.Points[i].X-s.Points[i-1].X, s.Points[i].Z-s.Points[i-1].Z)
		}
	}
	if hitN == 0 {
		return 0
	}
	hitScore := float64(hitOK) / float64(hitN)
	// Long continuous centreline is a weak coverage proxy (Bonebreaker ~400–600m).
	covScore := span / (span + 250.0)
	if covScore > 1 {
		covScore = 1
	}
	c := 0.45*sessScore + 0.35*hitScore + 0.20*covScore
	if c < 0 {
		return 0
	}
	if c > 1 {
		return 1
	}
	return c
}

// ShouldPublishBake reports whether live map may prefer a baked image.
func ShouldPublishBake(confidence float64) bool {
	return LiveBakePublish && confidence >= BakeConfidenceMin
}

// BakeDir returns %AppData%\WreckScope\bakes (or beside PathOverride DB).
func BakeDir() (string, error) {
	dbPath, err := Path()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(dbPath), "bakes"), nil
}

// BakePaths returns png + meta paths for a track id.
func BakePaths(trackID string) (pngPath, metaPath string, err error) {
	if trackID == "" {
		return "", "", fmt.Errorf("empty track id")
	}
	dir, err := BakeDir()
	if err != nil {
		return "", "", err
	}
	safe := sanitizeTrackFile(trackID)
	return filepath.Join(dir, safe+".png"), filepath.Join(dir, safe+".meta.json"), nil
}

func sanitizeTrackFile(id string) string {
	b := make([]rune, 0, len(id))
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
			b = append(b, r)
		default:
			b = append(b, '_')
		}
	}
	if len(b) == 0 {
		return "track"
	}
	return string(b)
}

// WriteTrackBake rasters sections to a white-on-transparent mask PNG + meta JSON.
// Safe to call off the UI thread / off ingest lock. Does not touch live Snapshot.
func WriteTrackBake(trackID string, sections []Section, sessions int, revision uint64) (*BakeMeta, error) {
	if trackID == "" || len(sections) == 0 {
		return nil, fmt.Errorf("nothing to bake")
	}
	pngPath, metaPath, err := BakePaths(trackID)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(pngPath), 0700); err != nil {
		return nil, err
	}
	conf := TrackConfidence(sections, sessions)
	img, meta, err := renderBakeMask(sections, 1200)
	if err != nil {
		return nil, err
	}
	meta.TrackID = trackID
	meta.Revision = revision
	meta.Confidence = conf
	meta.Sessions = sessions
	meta.BakedAt = time.Now().UTC().Format(time.RFC3339)
	meta.Path = pngPath

	tmp := pngPath + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return nil, err
	}
	encErr := png.Encode(f, img)
	_ = f.Close()
	if encErr != nil {
		_ = os.Remove(tmp)
		return nil, encErr
	}
	if err := os.Rename(tmp, pngPath); err != nil {
		_ = os.Remove(tmp)
		return nil, err
	}
	raw, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(metaPath, raw, 0600); err != nil {
		return nil, err
	}
	return meta, nil
}

// LoadBakeMeta reads bake sidecar JSON if present.
func LoadBakeMeta(trackID string) (*BakeMeta, error) {
	_, metaPath, err := BakePaths(trackID)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(metaPath)
	if err != nil {
		return nil, err
	}
	var m BakeMeta
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

func renderBakeMask(sections []Section, maxSide int) (*image.RGBA, *BakeMeta, error) {
	minX, maxX := math.Inf(1), math.Inf(-1)
	minZ, maxZ := math.Inf(1), math.Inf(-1)
	any := false
	for _, sec := range sections {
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
	if !any || maxX <= minX || maxZ <= minZ {
		return nil, nil, fmt.Errorf("empty section bounds")
	}
	padWorld := 8.0
	spanX := maxX - minX + padWorld*2
	spanZ := maxZ - minZ + padWorld*2
	if maxSide < 64 {
		maxSide = 64
	}
	scale := float64(maxSide) / math.Max(spanX, spanZ)
	w := int(math.Ceil(spanX * scale))
	h := int(math.Ceil(spanZ * scale))
	if w < 4 {
		w = 4
	}
	if h < 4 {
		h = 4
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	// Transparent background — white road for CSS/SVG tint multiply.
	white := color.RGBA{255, 255, 255, 255}
	toPix := func(x, z float64) (int, int) {
		px := int((x - minX + padWorld) * scale)
		py := int((maxZ + padWorld - z) * scale) // Z up in world → Y down in image
		return px, py
	}
	for _, sec := range sections {
		half := sec.Width * 0.5
		if half < 1.75 {
			half = 1.75
		}
		r := int(half * scale)
		if r < 2 {
			r = 2
		}
		pts := sec.Points
		for i := 0; i < len(pts)-1; i++ {
			paintSegmentDisk(img, toPix, pts[i].X, pts[i].Z, pts[i+1].X, pts[i+1].Z, r, white)
		}
		if sec.Closed && len(pts) > 2 {
			paintSegmentDisk(img, toPix, pts[len(pts)-1].X, pts[len(pts)-1].Z, pts[0].X, pts[0].Z, r, white)
		}
	}
	meta := &BakeMeta{
		MinX:     minX - padWorld,
		MaxX:     maxX + padWorld,
		MinZ:     minZ - padWorld,
		MaxZ:     maxZ + padWorld,
		WidthPx:  w,
		HeightPx: h,
	}
	return img, meta, nil
}

// sectionRecordsToSections copies published records into bake/learn Section geometry.
func sectionRecordsToSections(recs []SectionRecord) []Section {
	out := make([]Section, 0, len(recs))
	for _, s := range recs {
		if len(s.Points) < 2 {
			continue
		}
		out = append(out, Section{
			Points: append([]RibbonPoint(nil), s.Points...),
			Closed: s.Closed,
			Hits:   s.Hits,
			Width:  s.Width,
		})
	}
	return out
}

// maybeEnqueueBakeLocked schedules a background bake from the active published
// snapshot only (never unpublished live candidates). Caller holds learner lock;
// PNG+dataURL produced off-lock. Map keeps last bake until swap — and must not
// hide live SVG until bake is proven.
func (l *Learner) maybeEnqueueBakeLocked() {
	if l == nil || !LiveBakePublish || l.trackID == "" || l.db == nil {
		return
	}
	pub, err := l.db.ActiveTrackPublish(l.trackID)
	if err != nil || pub == nil || len(pub.Sections) == 0 {
		return
	}
	secs := sectionRecordsToSections(pub.Sections)
	if len(secs) == 0 {
		return
	}
	conf := TrackConfidence(secs, l.sessionCount)
	if conf < BakeConfidenceMin {
		return
	}
	if l.bakeMeta != nil && l.bakeMeta.Revision == pub.Revision && l.bakeDataURL != "" {
		return
	}
	track := l.trackID
	sessions := l.sessionCount
	rev := pub.Revision
	l.bakeGen++
	gen := l.bakeGen
	db := l.db
	go func() {
		meta, err := WriteTrackBake(track, secs, sessions, rev)
		if err != nil || meta == nil {
			return
		}
		raw, err := os.ReadFile(meta.Path)
		if err != nil {
			return
		}
		dataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(raw)
		if db != nil {
			_ = db.UpsertTrackBake(track, meta)
		}
		l.mu.Lock()
		defer l.mu.Unlock()
		if gen != l.bakeGen || l.trackID != track {
			return // superseded
		}
		l.bakeMeta = meta
		l.bakeDataURL = dataURL
		l.bakeCount = 1
		if db != nil {
			if n, err := db.CountTrackBakes(track); err == nil && n > 0 {
				l.bakeCount = n
			}
		}
		l.pushBake = true
	}()
}

// maybeRestoreBakeLocked reloads an on-disk bake for the current track, or
// enqueues a fresh bake from the active publish when confident.
func (l *Learner) maybeRestoreBakeLocked() {
	if l == nil || !LiveBakePublish || l.trackID == "" {
		return
	}
	if l.db != nil {
		if n, err := l.db.CountTrackBakes(l.trackID); err == nil {
			l.bakeCount = n
		}
		if meta, err := l.db.LoadTrackBakeMeta(l.trackID); err == nil && meta != nil && meta.Path != "" {
			if raw, err := os.ReadFile(meta.Path); err == nil && len(raw) > 0 {
				l.bakeMeta = meta
				l.bakeDataURL = "data:image/png;base64," + base64.StdEncoding.EncodeToString(raw)
				if l.bakeCount < 1 {
					l.bakeCount = 1
				}
				l.pushBake = true
				return
			}
		}
	}
	if meta, err := LoadBakeMeta(l.trackID); err == nil && meta != nil && meta.Path != "" {
		if raw, err := os.ReadFile(meta.Path); err == nil && len(raw) > 0 {
			l.bakeMeta = meta
			l.bakeDataURL = "data:image/png;base64," + base64.StdEncoding.EncodeToString(raw)
			l.bakeCount = 1
			if l.db != nil {
				_ = l.db.UpsertTrackBake(l.trackID, meta)
				if n, err := l.db.CountTrackBakes(l.trackID); err == nil && n > 0 {
					l.bakeCount = n
				}
			}
			l.pushBake = true
			return
		}
	}
	l.maybeEnqueueBakeLocked()
}
