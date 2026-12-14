package wreckdb

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"time"
)

// SectorAnchor is durable finish + locked sector path per LearnStoreID.
// Survives race epochs; loaded on SetTrack.
type SectorAnchor struct {
	TrackID        string
	FinishX        float64
	FinishZ        float64
	FinishHeading  float64
	PathPoints     []RibbonPoint
	PathWidth      float64
	PathClosed     bool
	OriginOffset   float64
	SessionsAtLock int
	UpdatedAt      string
}

func migrateSectorAnchorTable(d *DB) error {
	_, err := d.sql.Exec(`CREATE TABLE IF NOT EXISTS track_sector_anchors (
		track_id TEXT PRIMARY KEY,
		finish_x REAL NOT NULL DEFAULT 0,
		finish_z REAL NOT NULL DEFAULT 0,
		finish_heading REAL NOT NULL DEFAULT 0,
		path_json TEXT NOT NULL DEFAULT '[]',
		path_width REAL NOT NULL DEFAULT 8,
		path_closed INTEGER NOT NULL DEFAULT 0,
		origin_offset REAL NOT NULL DEFAULT 0,
		sessions_at_lock INTEGER NOT NULL DEFAULT 0,
		updated_at TEXT NOT NULL DEFAULT ''
	)`)
	if err != nil {
		return fmt.Errorf("migrate sector anchors: %w", err)
	}
	return nil
}

func sectorFinishFinite(a *SectorAnchor) bool {
	return a != nil &&
		!math.IsNaN(a.FinishX) && !math.IsInf(a.FinishX, 0) &&
		!math.IsNaN(a.FinishZ) && !math.IsInf(a.FinishZ, 0) &&
		!math.IsNaN(a.FinishHeading) && !math.IsInf(a.FinishHeading, 0)
}

// SaveSectorAnchor upserts durable finish + path for a learn key.
func (d *DB) SaveSectorAnchor(a *SectorAnchor) error {
	if d == nil || a == nil || a.TrackID == "" {
		return nil
	}
	if len(a.PathPoints) < 2 || !sectorFinishFinite(a) {
		return fmt.Errorf("sector anchor incomplete")
	}
	raw, err := json.Marshal(a.PathPoints)
	if err != nil {
		return err
	}
	closed := 0
	if a.PathClosed {
		closed = 1
	}
	updated := a.UpdatedAt
	if updated == "" {
		updated = time.Now().UTC().Format(time.RFC3339)
	}
	_, err = d.sql.Exec(
		`INSERT INTO track_sector_anchors(
			track_id, finish_x, finish_z, finish_heading,
			path_json, path_width, path_closed, origin_offset,
			sessions_at_lock, updated_at
		) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(track_id) DO UPDATE SET
			finish_x=excluded.finish_x,
			finish_z=excluded.finish_z,
			finish_heading=excluded.finish_heading,
			path_json=excluded.path_json,
			path_width=excluded.path_width,
			path_closed=excluded.path_closed,
			origin_offset=excluded.origin_offset,
			sessions_at_lock=excluded.sessions_at_lock,
			updated_at=excluded.updated_at`,
		a.TrackID, a.FinishX, a.FinishZ, a.FinishHeading,
		string(raw), a.PathWidth, closed, a.OriginOffset,
		a.SessionsAtLock, updated,
	)
	return err
}

// LoadSectorAnchor loads durable sector lock (nil if missing).
func (d *DB) LoadSectorAnchor(trackID string) (*SectorAnchor, error) {
	if d == nil || trackID == "" {
		return nil, nil
	}
	var a SectorAnchor
	var pathJSON string
	var closed int
	err := d.sql.QueryRow(
		`SELECT track_id, finish_x, finish_z, finish_heading,
			path_json, path_width, path_closed, origin_offset,
			sessions_at_lock, updated_at
		 FROM track_sector_anchors WHERE track_id = ?`,
		trackID,
	).Scan(
		&a.TrackID, &a.FinishX, &a.FinishZ, &a.FinishHeading,
		&pathJSON, &a.PathWidth, &closed, &a.OriginOffset,
		&a.SessionsAtLock, &a.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	a.PathClosed = closed != 0
	if pathJSON != "" {
		_ = json.Unmarshal([]byte(pathJSON), &a.PathPoints)
	}
	if len(a.PathPoints) < 2 {
		return nil, nil
	}
	if a.PathWidth < 3.5 {
		a.PathWidth = 8
	}
	return &a, nil
}
