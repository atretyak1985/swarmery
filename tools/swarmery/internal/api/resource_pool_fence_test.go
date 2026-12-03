package api

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The resource-pool fence (shared-resource-pool plan, Phase 10, README A-9,
// SC-23): every /api/resource-pool* route answers the operator's unlocked
// dashboard and nothing else, so an agent session holding `swarmery api` can
// neither read nor change how much of the machine it may use.
//
// The route list is not written down here: it is read from the package's
// route registrations, so a pool route added later (Phase 7's
// GET /api/resource-pool included) is fenced-tested the day it lands, and a
// route registered without requireDashboardSession fails below.

// poolRoutePattern matches one method-qualified pool route pattern as it is
// written in a mux.HandleFunc call.
var poolRoutePattern = regexp.MustCompile(`"((?:GET|PUT|POST|DELETE|PATCH) /api/resource-pool[^"]*)"`)

// anyPoolLiteral matches any string literal that starts with a pool path, with
// or without a method: a registration without a method would serve every
// method, and poolRoutePattern would not see it.
var anyPoolLiteral = regexp.MustCompile(`"(?:[A-Z]+ )?/api/resource-pool[^"]*"`)

// minPoolRoutes is Phase 3's six settings routes. Fewer found means the
// prefix or the registration shape changed and the fence test would pass
// vacuously.
const minPoolRoutes = 6

// fencedPoolKey fills a {key} wildcard: a real key, so a session-holding write
// reaches the store and the refused cases have something to leave unchanged.
const fencedPoolKey = "sessions.max"

// fencedSeedValue is stored under fencedPoolKey before each route's refused
// cases: neither the refused PUT's value nor the machine preset's.
const fencedSeedValue = "5"

// poolRoutesFromSource returns every method-qualified pool route registered in
// this package's non-test sources (routes.go today), sorted.
func poolRoutesFromSource(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	var routes []string
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		qualified := poolRoutePattern.FindAllStringSubmatch(string(src), -1)
		if all := anyPoolLiteral.FindAllString(string(src), -1); len(all) != len(qualified) {
			t.Errorf("%s: %d pool path literal(s) %q but %d method-qualified route(s): every pool route must name its method",
				f, len(all), all, len(qualified))
		}
		for _, m := range qualified {
			if !seen[m[1]] {
				seen[m[1]] = true
				routes = append(routes, m[1])
			}
		}
	}
	sort.Strings(routes)
	return routes
}

// fenceRequest is the method, concrete path and body a route pattern is
// exercised with.
func fenceRequest(pattern string) (method, path, body string) {
	method, path, _ = strings.Cut(pattern, " ")
	path = strings.ReplaceAll(path, "{key}", fencedPoolKey)
	if method == http.MethodPut || method == http.MethodPatch {
		body = `{"value":"6"}`
	}
	return method, path, body
}

func TestResourcePoolFence_EveryRouteRefusesAgents(t *testing.T) {
	routes := poolRoutesFromSource(t)
	t.Logf("pool routes found: %q", routes)
	if len(routes) < minPoolRoutes {
		t.Fatalf("found %d /api/resource-pool* routes %q, want >= %d: the fence test would cover nothing",
			len(routes), routes, minPoolRoutes)
	}
	for _, r := range routes {
		if _, p, _ := fenceRequest(r); strings.Contains(p, "{") {
			t.Fatalf("route %q has a wildcard this test cannot fill", r)
		}
	}

	srv, key, session := poolServer(t, nil)
	logLen := func() int { return len(getPoolLog(t, srv, session, "?limit=500")) }

	for _, pattern := range routes {
		method, path, body := fenceRequest(pattern)
		t.Run(pattern, func(t *testing.T) {
			// Seed a stored value no refused request would write, so a write that
			// slipped the fence — a PUT of 6, a DELETE, the preset — would change
			// the store and add a log row.
			if status, got := poolDo(t, srv, session, http.MethodPut, "/api/resource-pool/settings/"+fencedPoolKey, `{"value":"`+fencedSeedValue+`"}`); status != http.StatusOK {
				t.Fatalf("seed %s=%s = %d %s", fencedPoolKey, fencedSeedValue, status, got)
			}
			before := logLen()

			t.Run("link-signed", func(t *testing.T) {
				auth := signedAuth(t, key, method, path, body)
				status, got := originDo(t, srv, method, path, body, "", "", auth)
				if status != http.StatusForbidden || errorCode(got) != codeOperatorOnly {
					t.Errorf("%s %s link-signed = %d %s, want 403 %s", method, path, status, got, codeOperatorOnly)
				}
			})
			t.Run("no-session", func(t *testing.T) {
				status, got := originDo(t, srv, method, path, body, "", "", "")
				if status != http.StatusUnauthorized || errorCode(got) != "dashboard_locked" {
					t.Errorf("%s %s without a session = %d %s, want 401 dashboard_locked", method, path, status, got)
				}
			})
			if after := logLen(); after != before {
				t.Errorf("%s %s: refused requests changed the settings log %d → %d rows", method, path, before, after)
			}
			t.Run("dashboard-session", func(t *testing.T) {
				status, got := originDo(t, srv, method, path, body, "", session, "")
				if status == http.StatusUnauthorized || status == http.StatusForbidden {
					t.Errorf("%s %s with a dashboard session = %d %s, want the route's own answer", method, path, status, got)
				}
				if method != http.MethodGet && (status < 200 || status > 299) {
					t.Logf("%s %s with a dashboard session = %d %s (not 2xx: the refused-write check above proved nothing for it)",
						method, path, status, got)
				}
			})
		})
	}
}

// A write that a session CAN make is visible in the log, so the "log length
// unchanged" assertion above is not true merely because writes never log.
func TestResourcePoolFence_SessionWriteIsLogged(t *testing.T) {
	srv, _, session := poolServer(t, nil)
	before := len(getPoolLog(t, srv, session, "?limit=500"))
	if status, body := poolDo(t, srv, session, http.MethodPut, "/api/resource-pool/settings/"+fencedPoolKey, `{"value":"6"}`); status != http.StatusOK {
		t.Fatalf("session PUT = %d %s", status, body)
	}
	if after := len(getPoolLog(t, srv, session, "?limit=500")); after != before+1 {
		t.Fatalf("session PUT: log %d → %d rows, want +1", before, after)
	}
}
