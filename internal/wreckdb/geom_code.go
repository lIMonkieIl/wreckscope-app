package wreckdb

import (
	"database/sql"
	"fmt"
)

// CurrentGeomCode versions learn/corridor published geometry.
// Bump when asphalt draw rules change so Open/SetTrack auto-discards stale
// last-good sections while keeping journeys + session_count.
// e2 = asphalt hugs trail occupancy (trim empty + cover dense trails; e1 pack-seal kept).
const CurrentGeomCode = "e2"

const geomCodeMetaKey = "geom_code"

// ensureGeomCode runs during migrate/Open. On mismatch with CurrentGeomCode,
// discards all persisted section geometry + deactivates publishes globally.
// Journeys and session_count are kept. Idempotent when already current.
func (d *DB) ensureGeomCode() error {
	if d == nil || d.sql == nil {
		return nil
	}
	stored, err := d.metaValue(geomCodeMetaKey)
	if err != nil {
		return err
	}
	if stored == CurrentGeomCode {
		return nil
	}
	if err := d.discardAllPublishedGeometry(); err != nil {
		return err
	}
	_, err = d.sql.Exec(
		`INSERT INTO schema_meta(key, value) VALUES(?, ?)
		 ON CONFLICT(key) DO UPDATE SET value=excluded.value`,
		geomCodeMetaKey, CurrentGeomCode,
	)
	return err
}

func (d *DB) metaValue(key string) (string, error) {
	var v string
	err := d.sql.QueryRow(`SELECT value FROM schema_meta WHERE key = ?`, key).Scan(&v)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return v, err
}

// discardAllPublishedGeometry clears track_sections and deactivates publishes for
// every track. Does not touch journeys, session_count, or sector anchors.
func (d *DB) discardAllPublishedGeometry() error {
	tx, err := d.sql.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM track_sections`); err != nil {
		return fmt.Errorf("discard sections: %w", err)
	}
	if _, err := tx.Exec(`UPDATE track_publishes SET active = 0`); err != nil {
		return fmt.Errorf("deactivate publishes: %w", err)
	}
	if _, err := tx.Exec(`UPDATE tracks SET geom_code = ?`, CurrentGeomCode); err != nil {
		return fmt.Errorf("stamp tracks geom_code: %w", err)
	}
	return tx.Commit()
}

// DiscardStaleTrackGeometry clears published geometry for one track when its
// stored geom_code != CurrentGeomCode. Keeps journeys + session_count.
// Returns true when a discard ran.
func (d *DB) DiscardStaleTrackGeometry(trackID string) (bool, error) {
	if d == nil || trackID == "" {
		return false, nil
	}
	var code string
	err := d.sql.QueryRow(`SELECT geom_code FROM tracks WHERE id = ?`, trackID).Scan(&code)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if code == CurrentGeomCode {
		return false, nil
	}
	tx, err := d.sql.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM track_sections WHERE track_id = ?`, trackID); err != nil {
		return false, err
	}
	if _, err := tx.Exec(`UPDATE track_publishes SET active = 0 WHERE track_id = ?`, trackID); err != nil {
		return false, err
	}
	if _, err := tx.Exec(`UPDATE tracks SET geom_code = ? WHERE id = ?`, CurrentGeomCode, trackID); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}
