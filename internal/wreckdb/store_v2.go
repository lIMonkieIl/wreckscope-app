package wreckdb

import (
	"encoding/json"
	"fmt"
	"time"
)

// SectionRecord is persisted section geometry for a track.
type SectionRecord struct {
	Points []RibbonPoint
	Closed bool
	Hits   int
	Width  float64
}

// ReplaceTrackLearn writes sections + journeys for a track (clears prior rows for that track).
func (d *DB) ReplaceTrackLearn(trackID, trackName string, sections []SectionRecord, journeys []*Journey, sessionCount int) error {
	if d == nil || trackID == "" {
		return nil
	}
	tx, err := d.sql.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	now := time.Now().UTC().Format(time.RFC3339)
	if sessionCount < 0 {
		sessionCount = 0
	}
	if _, err := tx.Exec(
		`INSERT INTO tracks(id, name, updated_at, cell_count, session_count, geom_code) VALUES(?, ?, ?, 0, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET
		   name=CASE WHEN excluded.name != '' THEN excluded.name ELSE tracks.name END,
		   updated_at=excluded.updated_at,
		   session_count=MAX(tracks.session_count, excluded.session_count),
		   geom_code=excluded.geom_code`,
		trackID, trackName, now, sessionCount, CurrentGeomCode,
	); err != nil {
		return err
	}

	// Clear old journeys for this track.
	if _, err := tx.Exec(
		`DELETE FROM journey_samples WHERE journey_id IN (SELECT id FROM journeys WHERE track_id = ?)`,
		trackID,
	); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM journeys WHERE track_id = ?`, trackID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM track_sections WHERE track_id = ?`, trackID); err != nil {
		return err
	}

	if len(sections) > 0 {
		stmt, err := tx.Prepare(
			`INSERT INTO track_sections(track_id, seq, width, hits, closed, centerline_json) VALUES(?, ?, ?, ?, ?, ?)`,
		)
		if err != nil {
			return err
		}
		for i, s := range sections {
			raw, err := json.Marshal(s.Points)
			if err != nil || len(s.Points) < 2 {
				continue
			}
			closed := 0
			if s.Closed {
				closed = 1
			}
			hits := s.Hits
			if hits < 1 {
				hits = 1
			}
			if _, err := stmt.Exec(trackID, i, s.Width, hits, closed, string(raw)); err != nil {
				stmt.Close()
				return err
			}
		}
		stmt.Close()
	}

	jStmt, err := tx.Prepare(
		`INSERT INTO journeys(track_id, slot, started_ms, ended_ms, n) VALUES(?, ?, ?, ?, ?)`,
	)
	if err != nil {
		return err
	}
	sStmt, err := tx.Prepare(
		`INSERT INTO journey_samples(journey_id, seq, t_ms, x, y, z, speed, progress, has_progress, heading, has_heading, on_track, lap, has_lap)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
	)
	if err != nil {
		jStmt.Close()
		return err
	}
	for _, j := range journeys {
		if j == nil || len(j.Samples) < 2 {
			continue
		}
		startMS, endMS := int64(0), int64(0)
		if !j.Samples[0].T.IsZero() {
			startMS = j.Samples[0].T.UnixMilli()
		}
		last := j.Samples[len(j.Samples)-1]
		if !last.T.IsZero() {
			endMS = last.T.UnixMilli()
		}
		res, err := jStmt.Exec(trackID, j.Slot, startMS, endMS, len(j.Samples))
		if err != nil {
			jStmt.Close()
			sStmt.Close()
			return err
		}
		jid, err := res.LastInsertId()
		if err != nil {
			jStmt.Close()
			sStmt.Close()
			return err
		}
		for seq, s := range j.Samples {
			tms := int64(0)
			if !s.T.IsZero() {
				tms = s.T.UnixMilli()
			}
			hp, hh, ot, hl := 0, 0, 0, 0
			if s.HasProgress {
				hp = 1
			}
			if s.HasHeading {
				hh = 1
			}
			if s.OnTrack {
				ot = 1
			}
			if s.HasLap {
				hl = 1
			}
			if _, err := sStmt.Exec(jid, seq, tms, s.X, s.Y, s.Z, s.Speed, s.Progress, hp, s.Heading, hh, ot, s.Lap, hl); err != nil {
				jStmt.Close()
				sStmt.Close()
				return err
			}
		}
	}
	jStmt.Close()
	sStmt.Close()
	return tx.Commit()
}

// ReplaceTrackSections is kept for callers that only touch geometry.
func (d *DB) ReplaceTrackSections(trackID, trackName string, sections []SectionRecord, sessionCount int) error {
	return d.ReplaceTrackLearn(trackID, trackName, sections, nil, sessionCount)
}

// LoadSections returns persisted section geometry.
func (d *DB) LoadSections(trackID string) ([]SectionRecord, error) {
	if d == nil || trackID == "" {
		return nil, nil
	}
	rows, err := d.sql.Query(
		`SELECT width, hits, closed, centerline_json FROM track_sections WHERE track_id = ? ORDER BY seq`,
		trackID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SectionRecord
	for rows.Next() {
		var width float64
		var hits, closed int
		var raw string
		if err := rows.Scan(&width, &hits, &closed, &raw); err != nil {
			return nil, err
		}
		var pts []RibbonPoint
		if err := json.Unmarshal([]byte(raw), &pts); err != nil || len(pts) < 2 {
			continue
		}
		out = append(out, SectionRecord{
			Points: pts,
			Closed: closed != 0,
			Hits:   hits,
			Width:  width,
		})
	}
	return out, rows.Err()
}

// LoadJourneys returns persisted journeys for a track (samples included).
func (d *DB) LoadJourneys(trackID string) ([]*Journey, error) {
	if d == nil || trackID == "" {
		return nil, nil
	}
	rows, err := d.sql.Query(
		`SELECT id, slot FROM journeys WHERE track_id = ? ORDER BY id`,
		trackID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type head struct {
		id   int64
		slot int
	}
	var heads []head
	for rows.Next() {
		var h head
		if err := rows.Scan(&h.id, &h.slot); err != nil {
			return nil, err
		}
		heads = append(heads, h)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]*Journey, 0, len(heads))
	for _, h := range heads {
		srows, err := d.sql.Query(
			`SELECT t_ms, x, y, z, speed, progress, has_progress, heading, has_heading, on_track, lap, has_lap
			 FROM journey_samples WHERE journey_id = ? ORDER BY seq`,
			h.id,
		)
		if err != nil {
			return nil, err
		}
		j := &Journey{ID: h.id, Slot: h.slot, Closed: true}
		for srows.Next() {
			var tms int64
			var s JourneySample
			var hp, hh, ot, hl int
			if err := srows.Scan(&tms, &s.X, &s.Y, &s.Z, &s.Speed, &s.Progress, &hp, &s.Heading, &hh, &ot, &s.Lap, &hl); err != nil {
				srows.Close()
				return nil, err
			}
			if tms > 0 {
				s.T = time.UnixMilli(tms)
			}
			s.HasProgress = hp != 0
			s.HasHeading = hh != 0
			s.OnTrack = ot != 0
			s.HasLap = hl != 0
			j.Samples = append(j.Samples, s)
		}
		err = srows.Err()
		srows.Close()
		if err != nil {
			return nil, err
		}
		if len(j.Samples) >= 2 {
			out = append(out, j)
		}
	}
	return out, nil
}

func migrateV2Tables(d *DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS track_sections (
			track_id TEXT NOT NULL,
			seq INTEGER NOT NULL,
			width REAL NOT NULL DEFAULT 6,
			hits INTEGER NOT NULL DEFAULT 1,
			closed INTEGER NOT NULL DEFAULT 0,
			centerline_json TEXT NOT NULL,
			PRIMARY KEY (track_id, seq)
		)`,
		`CREATE TABLE IF NOT EXISTS journeys (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			track_id TEXT NOT NULL,
			slot INTEGER NOT NULL,
			started_ms INTEGER NOT NULL,
			ended_ms INTEGER NOT NULL DEFAULT 0,
			n INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS journey_samples (
			journey_id INTEGER NOT NULL,
			seq INTEGER NOT NULL,
			t_ms INTEGER NOT NULL DEFAULT 0,
			x REAL NOT NULL,
			y REAL NOT NULL DEFAULT 0,
			z REAL NOT NULL,
			speed REAL NOT NULL DEFAULT 0,
			progress REAL NOT NULL DEFAULT 0,
			has_progress INTEGER NOT NULL DEFAULT 0,
			heading REAL NOT NULL DEFAULT 0,
			has_heading INTEGER NOT NULL DEFAULT 0,
			on_track INTEGER NOT NULL DEFAULT 1,
			lap INTEGER NOT NULL DEFAULT 0,
			has_lap INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (journey_id, seq)
		)`,
		// Existing DBs created before lap columns.
		`ALTER TABLE journey_samples ADD COLUMN lap INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE journey_samples ADD COLUMN has_lap INTEGER NOT NULL DEFAULT 0`,
		// Progressive bake registry (PNG lives on disk under bakes/; row is meta index).
		`CREATE TABLE IF NOT EXISTS track_bakes (
			track_id TEXT PRIMARY KEY,
			revision INTEGER NOT NULL DEFAULT 0,
			confidence REAL NOT NULL DEFAULT 0,
			sessions INTEGER NOT NULL DEFAULT 0,
			min_x REAL NOT NULL DEFAULT 0,
			max_x REAL NOT NULL DEFAULT 0,
			min_z REAL NOT NULL DEFAULT 0,
			max_z REAL NOT NULL DEFAULT 0,
			width_px INTEGER NOT NULL DEFAULT 0,
			height_px INTEGER NOT NULL DEFAULT 0,
			png_path TEXT NOT NULL DEFAULT '',
			baked_at TEXT NOT NULL DEFAULT ''
		)`,
		// Phase D/E: whole-track published geometry snapshots (bake source + rollback).
		`CREATE TABLE IF NOT EXISTS track_publishes (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			track_id TEXT NOT NULL,
			revision INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL,
			active INTEGER NOT NULL DEFAULT 0,
			sections_json TEXT NOT NULL,
			note TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_track_publishes_track ON track_publishes(track_id, id)`,
	}
	for _, s := range stmts {
		if _, err := d.sql.Exec(s); err != nil {
			// ALTER ADD COLUMN fails when column already exists — ignore.
			if len(s) >= 5 && s[:5] == "ALTER" {
				continue
			}
			return fmt.Errorf("migrate v2: %w", err)
		}
	}
	return nil
}

// UpsertTrackBake indexes a bake PNG meta row (file already on disk).
func (d *DB) UpsertTrackBake(trackID string, meta *BakeMeta) error {
	if d == nil || trackID == "" || meta == nil {
		return nil
	}
	_, err := d.sql.Exec(
		`INSERT INTO track_bakes(
			track_id, revision, confidence, sessions,
			min_x, max_x, min_z, max_z, width_px, height_px, png_path, baked_at
		) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(track_id) DO UPDATE SET
			revision=excluded.revision,
			confidence=excluded.confidence,
			sessions=excluded.sessions,
			min_x=excluded.min_x,
			max_x=excluded.max_x,
			min_z=excluded.min_z,
			max_z=excluded.max_z,
			width_px=excluded.width_px,
			height_px=excluded.height_px,
			png_path=excluded.png_path,
			baked_at=excluded.baked_at`,
		trackID, int64(meta.Revision), meta.Confidence, meta.Sessions,
		meta.MinX, meta.MaxX, meta.MinZ, meta.MaxZ,
		meta.WidthPx, meta.HeightPx, meta.Path, meta.BakedAt,
	)
	return err
}

// CountTrackBakes returns how many bake rows are kept for trackID.
func (d *DB) CountTrackBakes(trackID string) (int, error) {
	if d == nil || trackID == "" {
		return 0, nil
	}
	var n int
	err := d.sql.QueryRow(
		`SELECT COUNT(*) FROM track_bakes WHERE track_id = ? AND png_path != ''`,
		trackID,
	).Scan(&n)
	if err != nil {
		return 0, err
	}
	return n, nil
}

// LoadTrackBakeMeta loads bake index row for a track (empty Path if missing).
func (d *DB) LoadTrackBakeMeta(trackID string) (*BakeMeta, error) {
	if d == nil || trackID == "" {
		return nil, fmt.Errorf("no db/track")
	}
	var m BakeMeta
	var rev int64
	err := d.sql.QueryRow(
		`SELECT track_id, revision, confidence, sessions,
			min_x, max_x, min_z, max_z, width_px, height_px, png_path, baked_at
		 FROM track_bakes WHERE track_id = ?`,
		trackID,
	).Scan(
		&m.TrackID, &rev, &m.Confidence, &m.Sessions,
		&m.MinX, &m.MaxX, &m.MinZ, &m.MaxZ,
		&m.WidthPx, &m.HeightPx, &m.Path, &m.BakedAt,
	)
	if err != nil {
		return nil, err
	}
	m.Revision = uint64(rev)
	return &m, nil
}
