// Package wreckdb is the multi-purpose AppData SQLite store (tracks, later sessions/replay).
package wreckdb

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"

	"wreckscope/internal/settings"
)

const (
	fileName = "wreckscope.db"
	schemaV  = "10" // geom_code auto-discard stale published geometry (keep journeys)
)

// Cell is one learned footprint cell (world units / CellSize).
type Cell struct {
	X       int     `json:"x"`
	Y       float64 `json:"y"`
	Z       int     `json:"z"`
	Hits    int     `json:"hits,omitempty"`    // confidence; recent reinforces weigh more
	LastHit int64   `json:"lastHit,omitempty"` // unix seconds of last reinforce
}

// TrackMeta is per-track learn progress.
type TrackMeta struct {
	ID           string
	Name         string
	SessionCount int
	CellCount    int
	GeomCode     string // learn/corridor publish stamp; mismatch → auto-discard sections
}

// DB wraps wreckscope.db under %AppData%\WreckScope\.
type DB struct {
	path string
	sql  *sql.DB
}

// PathOverride is for tests (directory or full .db path).
var PathOverride string

// Path returns %AppData%\WreckScope\wreckscope.db.
func Path() (string, error) {
	if PathOverride != "" {
		if filepath.Ext(PathOverride) == ".db" {
			return PathOverride, nil
		}
		return filepath.Join(PathOverride, fileName), nil
	}
	dir, err := settings.DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, fileName), nil
}

// Open creates/opens wreckscope.db and migrates schema.
func Open() (*DB, error) {
	path, err := Path()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	sqlDB, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetConnMaxLifetime(0)
	d := &DB{path: path, sql: sqlDB}
	if err := d.migrate(); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	return d, nil
}

func (d *DB) migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS schema_meta (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS tracks (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL DEFAULT '',
			updated_at TEXT NOT NULL,
			cell_count INTEGER NOT NULL DEFAULT 0,
			session_count INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS track_cells (
			track_id TEXT NOT NULL,
			cx INTEGER NOT NULL,
			cz INTEGER NOT NULL,
			y REAL NOT NULL DEFAULT 0,
			hits INTEGER NOT NULL DEFAULT 1,
			last_hit INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (track_id, cx, cz)
		)`,
		// Progress-binned racing line (source of truth for the ribbon).
		`CREATE TABLE IF NOT EXISTS track_bins (
			track_id TEXT NOT NULL,
			bin INTEGER NOT NULL,
			x REAL NOT NULL DEFAULT 0,
			y REAL NOT NULL DEFAULT 0,
			z REAL NOT NULL DEFAULT 0,
			hits INTEGER NOT NULL DEFAULT 1,
			heading REAL NOT NULL DEFAULT 0,
			last_hit INTEGER NOT NULL DEFAULT 0,
			path_json TEXT NOT NULL DEFAULT '',
			PRIMARY KEY (track_id, bin)
		)`,
		// Room for session replay without a second rewrite (unused in WR-73 v1).
		`CREATE TABLE IF NOT EXISTS sessions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			track_id TEXT NOT NULL,
			started_at TEXT NOT NULL,
			ended_at TEXT,
			note TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE TABLE IF NOT EXISTS session_samples (
			session_id INTEGER NOT NULL,
			t_ms INTEGER NOT NULL,
			slot INTEGER NOT NULL,
			x REAL NOT NULL,
			y REAL NOT NULL,
			z REAL NOT NULL,
			speed REAL NOT NULL DEFAULT 0,
			PRIMARY KEY (session_id, t_ms, slot)
		)`,
	}
	for _, s := range stmts {
		if _, err := d.sql.Exec(s); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	// Additive columns for DBs created at earlier schema versions.
	for _, alter := range []string{
		`ALTER TABLE tracks ADD COLUMN session_count INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE tracks ADD COLUMN geom_code TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE track_cells ADD COLUMN hits INTEGER NOT NULL DEFAULT 1`,
		`ALTER TABLE track_cells ADD COLUMN last_hit INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE track_bins ADD COLUMN path_json TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE track_publishes ADD COLUMN geom_code TEXT NOT NULL DEFAULT ''`,
	} {
		_, _ = d.sql.Exec(alter) // ignore "duplicate column" / missing table
	}
	if err := migrateV2Tables(d); err != nil {
		return err
	}
	// track_publishes exists after v2 — re-try geom_code column for fresh creates.
	_, _ = d.sql.Exec(`ALTER TABLE track_publishes ADD COLUMN geom_code TEXT NOT NULL DEFAULT ''`)
	if err := migrateSectorAnchorTable(d); err != nil {
		return err
	}
	if err := d.ensureGeomCode(); err != nil {
		return fmt.Errorf("geom_code: %w", err)
	}
	_, err := d.sql.Exec(
		`INSERT INTO schema_meta(key, value) VALUES('version', ?)
		 ON CONFLICT(key) DO UPDATE SET value=excluded.value`,
		schemaV,
	)
	return err
}

// Close closes the database.
func (d *DB) Close() error {
	if d == nil || d.sql == nil {
		return nil
	}
	return d.sql.Close()
}

// FilePath returns the on-disk path.
func (d *DB) FilePath() string {
	if d == nil {
		return ""
	}
	return d.path
}

// SizeBytes returns the on-disk size of wreckscope.db (0 if missing).
func (d *DB) SizeBytes() int64 {
	if d == nil {
		return 0
	}
	info, err := os.Stat(d.path)
	if err != nil {
		return 0
	}
	return info.Size()
}

// LoadTrack loads track metadata (missing → zero values).
func (d *DB) LoadTrack(trackID string) (TrackMeta, error) {
	var m TrackMeta
	if d == nil || trackID == "" {
		return m, nil
	}
	m.ID = trackID
	err := d.sql.QueryRow(
		`SELECT name, cell_count, session_count, geom_code FROM tracks WHERE id = ?`,
		trackID,
	).Scan(&m.Name, &m.CellCount, &m.SessionCount, &m.GeomCode)
	if err == sql.ErrNoRows {
		return m, nil
	}
	return m, err
}

// LoadCells returns all cells for trackID (including hits).
func (d *DB) LoadCells(trackID string) ([]Cell, error) {
	if d == nil || trackID == "" {
		return nil, nil
	}
	rows, err := d.sql.Query(
		`SELECT cx, y, cz, hits, last_hit FROM track_cells WHERE track_id = ?`,
		trackID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Cell, 0, 1024)
	for rows.Next() {
		var c Cell
		if err := rows.Scan(&c.X, &c.Y, &c.Z, &c.Hits, &c.LastHit); err != nil {
			return nil, err
		}
		if c.Hits < 1 {
			c.Hits = 1
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// BinRecord is one progress-bin centerline sample.
type BinRecord struct {
	Bin     int
	X, Y, Z float64
	Hits    int
	Heading float64
	LastHit int64
	Path    []RibbonPoint // stall-path waypoints (hairpins); empty when progress advances evenly
}

func encodeBinPath(path []RibbonPoint) string {
	if len(path) < 2 {
		return ""
	}
	raw, err := json.Marshal(path)
	if err != nil {
		return ""
	}
	return string(raw)
}

func decodeBinPath(raw string) []RibbonPoint {
	if raw == "" {
		return nil
	}
	var path []RibbonPoint
	if err := json.Unmarshal([]byte(raw), &path); err != nil || len(path) < 2 {
		return nil
	}
	return path
}

// LoadBins returns progress bins for trackID.
func (d *DB) LoadBins(trackID string) ([]BinRecord, error) {
	if d == nil || trackID == "" {
		return nil, nil
	}
	rows, err := d.sql.Query(
		`SELECT bin, x, y, z, hits, heading, last_hit, path_json FROM track_bins WHERE track_id = ?`,
		trackID,
	)
	if err != nil {
		// Pre-v4 DBs may lack path_json briefly before migrate — fall back.
		rows, err = d.sql.Query(
			`SELECT bin, x, y, z, hits, heading, last_hit FROM track_bins WHERE track_id = ?`,
			trackID,
		)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := make([]BinRecord, 0, 192)
		for rows.Next() {
			var b BinRecord
			if err := rows.Scan(&b.Bin, &b.X, &b.Y, &b.Z, &b.Hits, &b.Heading, &b.LastHit); err != nil {
				return nil, err
			}
			out = append(out, b)
		}
		return out, rows.Err()
	}
	defer rows.Close()
	out := make([]BinRecord, 0, 192)
	for rows.Next() {
		var b BinRecord
		var pathJSON string
		if err := rows.Scan(&b.Bin, &b.X, &b.Y, &b.Z, &b.Hits, &b.Heading, &b.LastHit, &pathJSON); err != nil {
			return nil, err
		}
		b.Path = decodeBinPath(pathJSON)
		out = append(out, b)
	}
	return out, rows.Err()
}

// ReplaceTrackGeometry clears that track's bins+cells, then writes the new set.
func (d *DB) ReplaceTrackGeometry(trackID, trackName string, bins []BinRecord, cells []Cell, sessionCount int) error {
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
		`INSERT INTO tracks(id, name, updated_at, cell_count, session_count) VALUES(?, ?, ?, 0, ?)
		 ON CONFLICT(id) DO UPDATE SET
		   name=CASE WHEN excluded.name != '' THEN excluded.name ELSE tracks.name END,
		   updated_at=excluded.updated_at,
		   session_count=MAX(tracks.session_count, excluded.session_count)`,
		trackID, trackName, now, sessionCount,
	); err != nil {
		return err
	}

	if _, err := tx.Exec(`DELETE FROM track_bins WHERE track_id = ?`, trackID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM track_cells WHERE track_id = ?`, trackID); err != nil {
		return err
	}

	if len(bins) > 0 {
		stmt, err := tx.Prepare(
			`INSERT INTO track_bins(track_id, bin, x, y, z, hits, heading, last_hit, path_json) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		)
		if err != nil {
			return err
		}
		for _, b := range bins {
			hits := b.Hits
			if hits < 1 {
				hits = 1
			}
			// Never persist Path — path_json pollution stamped the ribbon under wails3.
			// Hairpins use live trail occupancy; Path stays session-only in memory.
			if _, err := stmt.Exec(trackID, b.Bin, b.X, b.Y, b.Z, hits, b.Heading, b.LastHit, ""); err != nil {
				stmt.Close()
				return err
			}
		}
		stmt.Close()
	}

	if len(cells) > 0 {
		stmt, err := tx.Prepare(
			`INSERT INTO track_cells(track_id, cx, cz, y, hits, last_hit) VALUES(?, ?, ?, ?, ?, ?)`,
		)
		if err != nil {
			return err
		}
		for _, c := range cells {
			hits := c.Hits
			if hits < 1 {
				hits = 1
			}
			if _, err := stmt.Exec(trackID, c.X, c.Z, c.Y, hits, c.LastHit); err != nil {
				stmt.Close()
				return err
			}
		}
		stmt.Close()
	}

	if _, err := tx.Exec(
		`UPDATE tracks SET cell_count=(SELECT COUNT(*) FROM track_cells WHERE track_id=?), updated_at=? WHERE id=?`,
		trackID, now, trackID,
	); err != nil {
		return err
	}
	return tx.Commit()
}

// SetSessionCount persists the progressive session counter for a track.
func (d *DB) SetSessionCount(trackID string, sessionCount int) error {
	if d == nil || trackID == "" || sessionCount < 1 {
		return nil
	}
	_, err := d.sql.Exec(
		`UPDATE tracks SET session_count = MAX(session_count, ?) WHERE id = ?`,
		sessionCount, trackID,
	)
	return err
}
