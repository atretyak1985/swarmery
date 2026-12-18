package api

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"
)

// A plan moved by `swarmery migrate-plans` (internal/planmigrate) keeps its
// task row and gets a new external id (yyyy-mm-dd-slug → NNN-slug); the old id
// goes to task_aliases. Every link minted before the move still carries the old
// one — /api/tasks/<old id>, /api/epics/<old id>/…, the SPA's
// /p/<slug>/plans/<old id> (which asks /api/tasks/<id> for the canonical id).
//
// resolveTaskRef is the one place a task reference from a URL becomes a
// tasks.id; resolveTaskRefs applies it to every {taskId}/{id} route at the
// router, so no handler parses an alias of its own.

// resolveTaskRef turns a task reference into a tasks.id: a numeric id as is,
// else the task carrying that external id, else the task an alias names.
// sql.ErrNoRows when nothing matches.
func resolveTaskRef(db *sql.DB, ref string) (int64, error) {
	if id, err := strconv.ParseInt(ref, 10, 64); err == nil {
		return id, nil
	}
	var id int64
	err := db.QueryRow(`SELECT id FROM tasks WHERE external_id = ? ORDER BY id LIMIT 1`, ref).Scan(&id)
	if err != sql.ErrNoRows {
		return id, err
	}
	return lookupTaskAlias(db, ref)
}

// lookupTaskAlias is the task an old id names now — the newest alias when two
// workspaces ever used the same one. sql.ErrNoRows when it names none.
func lookupTaskAlias(db *sql.DB, alias string) (int64, error) {
	var id int64
	err := db.QueryRow(`SELECT a.task_id FROM task_aliases a JOIN tasks t ON t.id = a.task_id
		WHERE a.alias = ? ORDER BY a.created_at DESC, a.rowid DESC LIMIT 1`, alias).Scan(&id)
	return id, err
}

// resolveTaskRefs rewrites the task segment of /api/epics/{taskId}/… and
// /api/tasks/{id}[/…] to the numeric tasks.id when it names the task another
// way. /api/epics/ routes take numeric ids only, so an external id or an old
// alias there resolves; /api/tasks/{id} takes the current external id itself,
// so only an id no task carries any more is looked up as an alias. A reference
// that resolves to nothing passes through untouched — the handler answers it
// as it always did.
func (h *Handler) resolveTaskRefs(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p, ok := h.canonicalTaskPath(r.URL.Path); ok {
			r2 := r.Clone(r.Context())
			r2.URL.Path = p
			r2.URL.RawPath = ""
			r = r2
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) canonicalTaskPath(path string) (string, bool) {
	for _, prefix := range []string{"/api/epics/", "/api/tasks/"} {
		rest, ok := strings.CutPrefix(path, prefix)
		if !ok {
			continue
		}
		seg, tail, hasTail := strings.Cut(rest, "/")
		if seg == "" {
			return "", false
		}
		if _, err := strconv.ParseInt(seg, 10, 64); err == nil {
			return "", false // the common case: no lookup
		}
		var id int64
		var err error
		if prefix == "/api/tasks/" {
			var n int
			if err := h.DB.QueryRow(`SELECT COUNT(*) FROM tasks WHERE external_id = ?`, seg).Scan(&n); err != nil || n > 0 {
				return "", false
			}
			id, err = lookupTaskAlias(h.DB, seg)
		} else {
			id, err = resolveTaskRef(h.DB, seg)
		}
		if err != nil {
			return "", false
		}
		out := prefix + strconv.FormatInt(id, 10)
		if hasTail {
			out += "/" + tail
		}
		return out, true
	}
	return "", false
}
