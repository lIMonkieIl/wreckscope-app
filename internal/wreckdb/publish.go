package wreckdb

import (
	"encoding/json"
	"fmt"
	"time"
)

// TrackPublish is one immutable whole-track published snapshot (Phase D).
// Phase E bakes SVG/PNG from the active publish only.
type TrackPublish struct {
	ID        int64
	TrackID   string
	Revision  uint64
	CreatedAt string
	Active    bool
	Sections  []SectionRecord
	Note      string
}

// SaveTrackPublish appends an immutable snapshot and marks it active for trackID.
// Call from learn worker after a geom publish — never on the emit/snapshot path.
func (d *DB) SaveTrackPublish(trackID string, revision uint64, sections []SectionRecord, note string) (int64, error) {
	if d == nil || trackID == "" || len(sections) == 0 {
		return 0, nil
	}
	raw, err := json.Marshal(sections)
	if err != nil {
		return 0, err
	}
	tx, err := d.sql.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec(`UPDATE track_publishes SET active = 0 WHERE track_id = ?`, trackID); err != nil {
		return 0, err
	}
	res, err := tx.Exec(
		`INSERT INTO track_publishes(track_id, revision, created_at, active, sections_json, note, geom_code)
		 VALUES(?, ?, ?, 1, ?, ?, ?)`,
		trackID, revision, now, string(raw), note, CurrentGeomCode,
	)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	// Keep last 8 publishes per track (nested SELECT for SQLite DELETE safety).
	if _, err := tx.Exec(
		`DELETE FROM track_publishes WHERE track_id = ? AND id NOT IN (
			SELECT id FROM (
				SELECT id FROM track_publishes WHERE track_id = ? ORDER BY id DESC LIMIT 8
			)
		)`,
		trackID, trackID,
	); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

// ActiveTrackPublish returns the active published snapshot (nil if none).
func (d *DB) ActiveTrackPublish(trackID string) (*TrackPublish, error) {
	if d == nil || trackID == "" {
		return nil, nil
	}
	var p TrackPublish
	var raw string
	var active int
	err := d.sql.QueryRow(
		`SELECT id, track_id, revision, created_at, active, sections_json, note
		 FROM track_publishes WHERE track_id = ? AND active = 1
		 ORDER BY id DESC LIMIT 1`,
		trackID,
	).Scan(&p.ID, &p.TrackID, &p.Revision, &p.CreatedAt, &active, &raw, &p.Note)
	if err != nil {
		return nil, nil // missing is fine for scaffold
	}
	p.Active = active != 0
	if err := json.Unmarshal([]byte(raw), &p.Sections); err != nil {
		return nil, err
	}
	return &p, nil
}

// RollbackTrackPublish activates the previous publish (id < active) and returns it.
func (d *DB) RollbackTrackPublish(trackID string) (*TrackPublish, error) {
	if d == nil || trackID == "" {
		return nil, fmt.Errorf("no track")
	}
	tx, err := d.sql.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var activeID int64
	err = tx.QueryRow(
		`SELECT id FROM track_publishes WHERE track_id = ? AND active = 1 ORDER BY id DESC LIMIT 1`,
		trackID,
	).Scan(&activeID)
	if err != nil {
		return nil, fmt.Errorf("no active publish")
	}
	var prevID int64
	err = tx.QueryRow(
		`SELECT id FROM track_publishes WHERE track_id = ? AND id < ? ORDER BY id DESC LIMIT 1`,
		trackID, activeID,
	).Scan(&prevID)
	if err != nil {
		return nil, fmt.Errorf("no previous publish")
	}
	if _, err := tx.Exec(`UPDATE track_publishes SET active = 0 WHERE track_id = ?`, trackID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`UPDATE track_publishes SET active = 1 WHERE id = ?`, prevID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return d.loadPublishByID(prevID)
}

func (d *DB) loadPublishByID(id int64) (*TrackPublish, error) {
	var p TrackPublish
	var raw string
	var active int
	err := d.sql.QueryRow(
		`SELECT id, track_id, revision, created_at, active, sections_json, note
		 FROM track_publishes WHERE id = ?`,
		id,
	).Scan(&p.ID, &p.TrackID, &p.Revision, &p.CreatedAt, &active, &raw, &p.Note)
	if err != nil {
		return nil, err
	}
	p.Active = active != 0
	if err := json.Unmarshal([]byte(raw), &p.Sections); err != nil {
		return nil, err
	}
	return &p, nil
}

// ListTrackPublishes returns newest-first publishes (scaffold / settings).
func (d *DB) ListTrackPublishes(trackID string, limit int) ([]TrackPublish, error) {
	if d == nil || trackID == "" {
		return nil, nil
	}
	if limit < 1 {
		limit = 8
	}
	rows, err := d.sql.Query(
		`SELECT id, track_id, revision, created_at, active, sections_json, note
		 FROM track_publishes WHERE track_id = ? ORDER BY id DESC LIMIT ?`,
		trackID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TrackPublish
	for rows.Next() {
		var p TrackPublish
		var raw string
		var active int
		if err := rows.Scan(&p.ID, &p.TrackID, &p.Revision, &p.CreatedAt, &active, &raw, &p.Note); err != nil {
			return out, err
		}
		p.Active = active != 0
		_ = json.Unmarshal([]byte(raw), &p.Sections)
		out = append(out, p)
	}
	return out, rows.Err()
}
