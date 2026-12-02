package store

import (
	"database/sql"
	"errors"
	"time"
)

// SessionRuntime is one session_runtime row (migration 0138): the node a
// daemon-spawned session was pinned to and the head of the PATH it received.
type SessionRuntime struct {
	SessionUUID string
	NodePath    string
	NodeVersion string
	PathSource  string
	PathHead    string
	RecordedAt  string
}

// UpsertSessionRuntime writes r, replacing an earlier row for the same uuid (a
// resume re-spawns the same session: its latest toolchain wins). An empty
// RecordedAt is stamped now, RFC3339 UTC.
func UpsertSessionRuntime(db DB, r SessionRuntime) error {
	if r.SessionUUID == "" {
		return errors.New("store: session runtime without a session uuid")
	}
	if r.RecordedAt == "" {
		r.RecordedAt = time.Now().UTC().Format(time.RFC3339)
	}
	_, err := db.Exec(`INSERT INTO session_runtime
		(session_uuid, node_path, node_version, path_source, path_head, recorded_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(session_uuid) DO UPDATE SET
		  node_path = excluded.node_path, node_version = excluded.node_version,
		  path_source = excluded.path_source, path_head = excluded.path_head,
		  recorded_at = excluded.recorded_at`,
		r.SessionUUID, r.NodePath, r.NodeVersion, r.PathSource, r.PathHead, r.RecordedAt)
	return err
}

// GetSessionRuntime reads the row for uuid; ok is false when there is none.
func GetSessionRuntime(db DB, uuid string) (r SessionRuntime, ok bool, err error) {
	err = db.QueryRow(`SELECT session_uuid, node_path, node_version, path_source, path_head, recorded_at
		FROM session_runtime WHERE session_uuid = ?`, uuid).
		Scan(&r.SessionUUID, &r.NodePath, &r.NodeVersion, &r.PathSource, &r.PathHead, &r.RecordedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return SessionRuntime{}, false, nil
	}
	if err != nil {
		return SessionRuntime{}, false, err
	}
	return r, true, nil
}
