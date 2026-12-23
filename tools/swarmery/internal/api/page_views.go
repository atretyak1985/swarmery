package api

// Page views: how often each dashboard page is opened, in the local database
// only (table page_views, 0157).
//
//	POST /api/page-views          {"page": "/p/:slug/health"} → 204; 400 for a page not in the list
//	GET  /api/page-views[?days=N] → counts per page and day, the last N days (default 30)
//
// The dashboard reports the route PATTERN it matched, and only the patterns
// below are accepted, so no slug, id, query string or free text can be stored.

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"
)

const (
	maxPageViewBody     = 1 << 10
	defaultPageViewDays = 30
	maxPageViewDays     = 366
)

// pageViewPatterns mirrors PAGE_PATTERNS in web/src/lib/pageViews.ts; a test
// fails when the two lists differ.
var pageViewPatterns = map[string]bool{
	"/":                                 true,
	"/needs-you":                        true,
	"/approvals/manage":                 true,
	"/sessions":                         true,
	"/sessions/:id":                     true,
	"/health":                           true,
	"/learning":                         true,
	"/agents":                           true,
	"/agents/:id":                       true,
	"/system-hub":                       true,
	"/system-hub/:category":             true,
	"/system-hub/:category/:id":         true,
	"/system":                           true,
	"/system/*":                         true,
	"/serena":                           true,
	"/graphify":                         true,
	"/architecture":                     true,
	"/settings":                         true,
	"/docs":                             true,
	"/docs/:slug":                       true,
	"/p/:slug":                          true,
	"/p/:slug/plans":                    true,
	"/p/:slug/plans/:plan":              true,
	"/p/:slug/plans/:plan/phase/:seq":   true,
	"/p/:slug/plans/:plan/files/*":      true,
	"/p/:slug/code":                     true,
	"/p/:slug/sessions":                 true,
	"/p/:slug/sessions/:id":             true,
	"/p/:slug/needs-you":                true,
	"/p/:slug/approvals/manage":         true,
	"/p/:slug/health":                   true,
	"/p/:slug/learning":                 true,
	"/p/:slug/agents":                   true,
	"/p/:slug/agents/:id":               true,
	"/p/:slug/system-hub":               true,
	"/p/:slug/system-hub/:category":     true,
	"/p/:slug/system-hub/:category/:id": true,
	"/p/:slug/system":                   true,
	"/p/:slug/system/*":                 true,
	"/p/:slug/knowledge":                true,
	"/p/:slug/settings":                 true,
	"/p/:slug/plans/:plan/phase/:seq/:phaseTab":     true,
	"/p/:slug/plans/:plan/details/:planTab":         true,
	"/p/:slug/plans/:plan/details/revisions/:revId": true,
}

// pageViewNow is the clock, a seam for tests. The day is the operator's local
// day: "yesterday" in the counts is their yesterday.
var pageViewNow = time.Now

type pageViewRequest struct {
	Page string `json:"page"`
}

type pageViewRow struct {
	Page  string `json:"page"`
	Day   string `json:"day"`
	Count int    `json:"count"`
}

func (h *Handler) recordPageView(w http.ResponseWriter, r *http.Request) {
	var req pageViewRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxPageViewBody)).Decode(&req); err != nil {
		writeClientErr(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if !pageViewPatterns[req.Page] {
		writeClientErr(w, http.StatusBadRequest, "unknown page")
		return
	}
	if _, err := h.DB.ExecContext(r.Context(), `INSERT INTO page_views (page, day, count) VALUES (?, ?, 1)
		ON CONFLICT (page, day) DO UPDATE SET count = count + 1`,
		req.Page, pageViewNow().Format(time.DateOnly)); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listPageViews(w http.ResponseWriter, r *http.Request) {
	days := defaultPageViewDays
	if v := r.URL.Query().Get("days"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxPageViewDays {
			writeClientErr(w, http.StatusBadRequest, "days must be between 1 and 366")
			return
		}
		days = n
	}
	// Today is the first of the N days.
	since := pageViewNow().AddDate(0, 0, 1-days).Format(time.DateOnly)
	rows, err := h.DB.QueryContext(r.Context(),
		`SELECT page, day, count FROM page_views WHERE day >= ? ORDER BY day DESC, count DESC, page`, since)
	if err != nil {
		writeErr(w, err)
		return
	}
	defer rows.Close()
	out := []pageViewRow{}
	for rows.Next() {
		var v pageViewRow
		if err := rows.Scan(&v.Page, &v.Day, &v.Count); err != nil {
			writeErr(w, err)
			return
		}
		out = append(out, v)
	}
	writeJSON(w, out, rows.Err())
}
