package api

import (
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The resource-pool fence, read off the route table (shared-resource-pool
// plan, Phase 10, A-9 layer 1). Every `/api/resource-pool*` pattern routes.go
// registers — whatever phase added it — must refuse a link-signed request (what
// `swarmery api` sends from an agent session) with 403 operator_only and a
// session-less one with 401 dashboard_locked, and answer the operator's
// dashboard session. A refused write must leave the settings change log as it
// was. The routes are read from the source, not listed here, so a new pool
// route that skips requireDashboardSession fails this test without anyone
// remembering to add it.

// poolRoutePattern matches one pool route pattern string in routes.go.
var poolRoutePattern = regexp.MustCompile(`"(GET|PUT|POST|DELETE|PATCH) (/api/resource-pool[^"]*)"`)

// minPoolRoutes is Phase 3's six settings routes plus Phase 7's status route:
// finding fewer means the prefix moved or the extraction broke, and the test
// would pass on nothing.
const minPoolRoutes = 7

// fenceKey fills a route's {key} wildcard: a key poolcfg knows.
const fenceKey = "sessions.max"

type poolRoute struct{ method, pattern, path string }

// poolRoutesFromTable extracts every pool route pattern from routes.go.
func poolRoutesFromTable(t *testing.T) []poolRoute {
	t.Helper()
	src, err := os.ReadFile("routes.go")
	if err != nil {
		t.Fatalf("read routes.go: %v", err)
	}
	var out []poolRoute
	for _, m := range poolRoutePattern.FindAllStringSubmatch(string(src), -1) {
		p := strings.ReplaceAll(m[2], "{key}", fenceKey)
		if strings.ContainsAny(p, "{}") {
			t.Fatalf("pool route %q has a wildcard this test cannot fill; teach poolRoutesFromTable its value", m[0])
		}
		out = append(out, poolRoute{method: m[1], pattern: m[1] + " " + m[2], path: p})
	}
	return out
}

// poolRouteBody is the body a write route is sent: a valid value for a PUT or
// PATCH of a key, none otherwise.
func poolRouteBody(method string) string {
	if method == http.MethodPut || method == http.MethodPatch {
		return `{"value":"6"}`
	}
	return ""
}

func isPoolWrite(method string) bool { return method != http.MethodGet && method != http.MethodHead }

func TestResourcePoolFenceRouteTable(t *testing.T) {
	routes := poolRoutesFromTable(t)
	if len(routes) < minPoolRoutes {
		t.Fatalf("found %d /api/resource-pool* routes in routes.go, want at least %d: %+v", len(routes), minPoolRoutes, routes)
	}
	for _, legacy := range []bool{true, false} {
		t.Run("originlessAuthRequired="+strconv.FormatBool(legacy), func(t *testing.T) {
			setOriginlessAuth(t, legacy)
			for _, rt := range routes {
				t.Run(rt.pattern, func(t *testing.T) {
					srv, key, session := poolServer(t, nil)
					body := poolRouteBody(rt.method)
					logLen := func() int { return len(getPoolLog(t, srv, session, "?limit=500")) }
					before := logLen()

					t.Run("link-signed", func(t *testing.T) {
						auth := signedAuth(t, key, rt.method, rt.path, body)
						status, resp := originDo(t, srv, rt.method, rt.path, body, "", "", auth)
						if status != http.StatusForbidden || errorCode(resp) != codeOperatorOnly {
							t.Errorf("%s %s link-signed = %d %s, want 403 %s", rt.method, rt.path, status, resp, codeOperatorOnly)
						}
					})
					t.Run("no-session", func(t *testing.T) {
						status, resp := originDo(t, srv, rt.method, rt.path, body, "", "", "")
						if status != http.StatusUnauthorized || errorCode(resp) != "dashboard_locked" {
							t.Errorf("%s %s without a session = %d %s, want 401 dashboard_locked", rt.method, rt.path, status, resp)
						}
					})
					if isPoolWrite(rt.method) {
						if after := logLen(); after != before {
							t.Errorf("%s %s: refused requests changed the settings log length %d -> %d", rt.method, rt.path, before, after)
						}
					}
					t.Run("dashboard-session", func(t *testing.T) {
						status, resp := poolDo(t, srv, session, rt.method, rt.path, body)
						switch status {
						case http.StatusUnauthorized, http.StatusForbidden:
							t.Errorf("%s %s with a dashboard session = %d %s, want it let through", rt.method, rt.path, status, resp)
						case http.StatusNotFound, http.StatusMethodNotAllowed:
							t.Errorf("%s %s with a dashboard session = %d %s: the route the table names is not served", rt.method, rt.path, status, resp)
						}
					})
				})
			}
		})
	}
}

// The extraction itself: it finds the six Phase 3 patterns and Phase 7's
// status route verbatim, so a
// regexp that silently stopped matching one of them cannot hide behind a
// later phase's additions.
func TestResourcePoolFenceFindsPhase3Routes(t *testing.T) {
	got := map[string]bool{}
	for _, rt := range poolRoutesFromTable(t) {
		got[rt.pattern] = true
	}
	for _, want := range []string{
		"GET /api/resource-pool",
		"GET /api/resource-pool/settings",
		"PUT /api/resource-pool/settings/{key}",
		"DELETE /api/resource-pool/settings/{key}",
		"GET /api/resource-pool/settings/log",
		"GET /api/resource-pool/settings/recommended",
		"POST /api/resource-pool/settings/recommended",
	} {
		if !got[want] {
			t.Errorf("route table extraction misses %q (found %v)", want, got)
		}
	}
}
