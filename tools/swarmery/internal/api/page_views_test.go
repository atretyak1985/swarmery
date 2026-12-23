package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

func postPageView(t *testing.T, srv *httptest.Server, body string) int {
	t.Helper()
	status, _ := originDo(t, srv, http.MethodPost, "/api/page-views", body, "", "", "")
	return status
}

func readPageViews(t *testing.T, srv *httptest.Server, query string) []pageViewRow {
	t.Helper()
	status, body := originDo(t, srv, http.MethodGet, "/api/page-views"+query, "", "", "", "")
	if status != http.StatusOK {
		t.Fatalf("GET = %d: %s", status, body)
	}
	var rows []pageViewRow
	if err := json.Unmarshal([]byte(body), &rows); err != nil {
		t.Fatalf("decode: %v\n%s", err, body)
	}
	return rows
}

func setPageViewDay(t *testing.T, day int) {
	t.Helper()
	pageViewNow = func() time.Time { return time.Date(2026, 12, day, 23, 30, 0, 0, time.Local) }
	t.Cleanup(func() { pageViewNow = time.Now })
}

// SC-7: two openings of a page on one day are one row with count 2; the next
// day starts its own row, and ?days narrows the answer.
func TestPageViewsCountPerPageAndDay(t *testing.T) {
	srv, _ := testServerWithDB(t)
	setPageViewDay(t, 1)
	for range 2 {
		if status := postPageView(t, srv, `{"page":"/p/:slug/health"}`); status != http.StatusNoContent {
			t.Fatalf("POST = %d, want 204", status)
		}
	}
	setPageViewDay(t, 2)
	postPageView(t, srv, `{"page":"/p/:slug/health"}`)

	want := []pageViewRow{{"/p/:slug/health", "2026-12-02", 1}, {"/p/:slug/health", "2026-12-01", 2}}
	got := readPageViews(t, srv, "")
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("rows = %+v, want %+v", got, want)
	}
	if got := readPageViews(t, srv, "?days=1"); len(got) != 1 || got[0] != want[0] {
		t.Errorf("days=1 = %+v, want today only", got)
	}
	if status, _ := originDo(t, srv, http.MethodGet, "/api/page-views?days=0", "", "", "", ""); status != http.StatusBadRequest {
		t.Errorf("days=0 = %d, want 400", status)
	}
}

// SC-7: anything but a known pattern is refused and leaves no row.
func TestPageViewsRefuseUnknownPages(t *testing.T) {
	srv, _ := testServerWithDB(t)
	for _, body := range []string{
		`{"page":"/p/my-project/health"}`,
		`{"page":"/sessions?q=secret"}`,
		`{"page":"free text"}`,
		`{"page":""}`,
		`not json`,
		`{"page":"` + strings.Repeat("a", maxPageViewBody) + `"}`,
	} {
		if status := postPageView(t, srv, body); status != http.StatusBadRequest {
			t.Errorf("POST %.40s = %d, want 400", body, status)
		}
	}
	if got := readPageViews(t, srv, ""); len(got) != 0 {
		t.Errorf("rows after refusals = %+v, want none", got)
	}
}

// The dashboard and the daemon keep the same list.
func TestPageViewPatternsMatchTheDashboard(t *testing.T) {
	src, err := os.ReadFile("../../web/src/lib/pageViews.ts")
	if err != nil {
		t.Fatal(err)
	}
	_, list, ok := strings.Cut(string(src), "PAGE_PATTERNS")
	if !ok {
		t.Fatal("PAGE_PATTERNS not found")
	}
	list, _, _ = strings.Cut(list, "]);")
	inWeb := map[string]bool{}
	for _, m := range regexp.MustCompile(`'(/[^']*)'`).FindAllStringSubmatch(list, -1) {
		inWeb[m[1]] = true
		if !pageViewPatterns[m[1]] {
			t.Errorf("the daemon refuses %q, which the dashboard reports", m[1])
		}
	}
	for p := range pageViewPatterns {
		if !inWeb[p] {
			t.Errorf("the dashboard never reports %q", p)
		}
	}
}
