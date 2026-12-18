# Notifications & Auto-Approve Rules Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (- [ ]) syntax for tracking.

## Goal

Three features for the swarmery control plane (`/Volumes/Work/swarmery/tools/swarmery`):

1. **Browser notifications (frontend-only)** — a header "alerts" popover with three localStorage-backed toggles (approval requested / session finished / session error). WS messages fire Web Notifications only when the tab is hidden; clicking a notification focuses the tab and navigates to `/approvals` or `/sessions/:id`.
2. **Webhook dispatcher (backend)** — new package `internal/notify`: a queue-backed `Notifier` that POSTs to one configured URL for `approval_requested`, `approval_expired`, `session_completed`, `session_error` events. Configured via `serve` flags/env (`--notify-url`, `--notify-events`, `--notify-template`, `--notify-telegram-chat`). Non-blocking, 5 s timeout, no retries, drop-with-log on queue overflow.
3. **Auto-approve rules** — migration `0013_approval_rules.sql` + rule evaluation inside `approvals.Service.Open`: a matching enabled rule immediately resolves the freshly-created `permission_requests` row as `approved` with `resolved_via='rule'` (row kept for audit, `permission_resolved` emitted on the bus, the long-poll waiter wakes with `allow`). CRUD API at `/api/approval-rules` + a Rules section on the Approvals page with an "always allow…" shortcut on pending cards.

## Architecture

**Key design decisions (verified against the actual code):**

- **Tool-pattern matching semantics (deny-by-default).** A `tool_pattern` is either `Tool` (exact `tool_name` match, any input) or `Tool(argGlob)`. The tool part is a literal identifier — **no wildcards allowed** (`^[A-Za-z][A-Za-z0-9_-]*$`), so `*` can never match every tool. The inner glob matches the tool's **argument string**, extracted from `tool_input` (the verbatim hook stdin field parsed in `approvals.ParseHookStdin` — `internal/approvals/approvals.go:181`) via a closed allow-list: `Bash → command`, `Read/Write/Edit → file_path`, `WebFetch → url`, `Glob/Grep → pattern`. A `Tool(argGlob)` pattern against a tool **not** in that map never matches. In the glob, `*` matches any run of characters **including `/` and spaces** (a custom matcher, NOT `path.Match` — commands contain slashes freely). `Bash(git *)` is therefore a **command-prefix match**: it matches `git status` but also `git status && rm -rf /` — this caveat is documented in the migration, in `rules.go`, and in the UI help text; rules should be narrow, and every auto-approval stays visible in the History audit trail. `AskUserQuestion` is hard-excluded (auto-approving it would resolve questions unanswered — the E12d failure mode already documented in `internal/api/approvals.go:247-253`).
- **`resolved_via='rule'` needs no schema change.** `permission_requests.resolved_via` is plain `TEXT` with a comment only (`0001_init.sql:171`, no CHECK constraint) and the frozen TS contract says "free-form string" (`web/src/api/types.ts:420`). We only add the new value to comments and UI labels.
- **Telegram chat id: separate flag, not URL fragment.** Chosen: `--notify-telegram-chat` / `SWARMERY_NOTIFY_TELEGRAM_CHAT`. Justification: URL fragments are silently stripped or mangled by shells, launchd plists (`swarmery install` bakes env into the plist), and URL round-trips, and they never travel on the wire — hiding required config there is fragile and surprising. A dedicated flag matches this daemon's established pattern of one flag + one env per knob (`--approval-timeout`/`SWARMERY_APPROVAL_TIMEOUT`, `--port`/`SWARMERY_PORT`) and lets `notify.New` fail fast at startup with a clear error when template=telegram and the chat is missing.
- **Notifier injection.** `approvals.Options` gains a `Notifier *notify.Notifier` field (same nil-guarded style as the existing `bus`); `Notifier.Emit` is nil-receiver-safe. The session ticker wiring goes through a new `ingest.Config.OnSessionTerminal func(sessionID int64, errorCount int)` callback so `internal/ingest` stays decoupled from `internal/notify`; `cmd/swarmery/main.go` builds the closure that calls `notify.SessionEvent(db, …)` and `notifier.Emit`. `RecomputeStatuses` changes its return from `[]int64` to `[]StatusChange{ID, Status}` so the pipeline knows *which* status a session transitioned to (existing callers only use `len`/`_` — verified: `pipeline.go:252`, `pipeline_test.go:480`, `status_liveness_test.go:54`).
- **Session error detection** reuses the codebase's error vocabulary: `events.status = 'error'` (the same predicate `internal/api/stats.go:137` and `overview.go:132` use). Ticker transition to `completed` with `COUNT(status='error') > 0` → `session_error`, else `session_completed`. v1 scope: only ticker-driven completions notify (procwatch- and approvals-driven transitions do not — documented on the callback).
- **Rule evaluation point.** Inside `approvals.Service.Open` (the only caller of the DB path behind `POST /api/hooks/permission-request`), after the pending row + `permission_request` event + WS publishes: on match, `resolveLocked(id, StatusApproved, "rule", …)` runs under the same mutex — it flips the row, inserts the `permission_resolved` event, restores the session status, publishes `permission_resolved` on the bus, and fans the decision into the just-attached buffered waiter channel, so the long-poll handler returns `{"decision":"allow"}` immediately. The audit row and both WS frames (`permission_requested` → `permission_resolved`) are preserved; the frontend upserts by id, so the request lands straight in History. The `approval_requested` **webhook** is deliberately NOT sent for auto-approved requests (no human action needed — that is the rule's whole point).
- **Browser notifications** ride the existing shared WS (`useLiveUpdates` in `web/src/lib/ws.ts` supports N subscribers on one socket). A `useBrowserNotifications` hook keeps a `Map<sessionId, status>` ref to detect `active → completed|killed` transitions from `session_updated` payloads (full `Session` DTOs — verified in `internal/api/ws.go:115-123`); `event_appended` payloads carry `{sessionId, event}` where `event.type === 'error'` drives the session-error toggle. Notifications fire only when `document.hidden`.
- **Migration is `0013`** (current max is `0011`): `0012` is reserved by the parallel control-plane-v2 branch; `store.Migrate` applies by filename order and tracks versions individually (`internal/store/migrate.go:16-89`), so the gap is harmless — precedent: the 0006/0007 workspaces/approvals split documented in `0007_approvals.sql`.

## Tech Stack

- **Backend:** Go 1.25 (`modernc.org/sqlite`, stdlib `net/http` mux with method+path patterns). Tests: stdlib `testing` + `httptest`; run with `go test ./...` from `/Volumes/Work/swarmery/tools/swarmery`. Full gate: `make test` (`go vet ./... && go test ./...`).
- **Frontend:** React 18 + TypeScript strict + Tailwind v4 + react-router 7, built by Vite. **There is NO web unit-test runner** (verified: `web/package.json` scripts are `dev/build/preview/screenshots` only) — the frontend verification gate is `cd web && npm run build` (which runs `tsc --noEmit` first) plus explicit manual checks listed per task. Do not introduce vitest/jest in this plan's scope.
- **DB:** SQLite via the embedded-migrations runner (`internal/store/migrate.go`).

## File Structure

**Create:**

| Path | Responsibility |
|---|---|
| `tools/swarmery/internal/notify/notify.go` | `Event`, `Config`, `Notifier` (queue + worker + 3 templates), pure `buildRequest` |
| `tools/swarmery/internal/notify/notify_test.go` | template/validation/queue-drop/delivery tests |
| `tools/swarmery/internal/notify/session.go` | `SessionEvent(db, id, errorCount)` — builds `session_completed`/`session_error` events |
| `tools/swarmery/internal/notify/session_test.go` | SessionEvent against a real temp store |
| `tools/swarmery/internal/approvals/toolarg.go` | `argOf` (tool → argument-string extraction) + `truncate` |
| `tools/swarmery/internal/approvals/toolarg_test.go` | argOf table tests |
| `tools/swarmery/internal/approvals/notify_test.go` | webhook emission from Open/Expire |
| `tools/swarmery/internal/store/migrations/0013_approval_rules.sql` | `approval_rules` table + lookup index |
| `tools/swarmery/internal/approvals/rules.go` | `RulePattern` parse/match + `matchRuleLocked` |
| `tools/swarmery/internal/approvals/rules_test.go` | pattern engine + auto-approve service tests |
| `tools/swarmery/internal/api/approval_rules.go` | GET/POST/PATCH/DELETE `/api/approval-rules` handlers + DTO |
| `tools/swarmery/internal/api/approval_rules_test.go` | rules CRUD handler tests |
| `tools/swarmery/web/src/lib/notifications.ts` | prefs (localStorage), permission flow, `fire`, `useBrowserNotifications` |
| `tools/swarmery/web/src/components/NotifySettings.tsx` | header "alerts" popover with the three toggles |

**Modify:**

| Path | Change |
|---|---|
| `tools/swarmery/internal/ingest/status.go` (lines 57–112) | `RecomputeStatuses` returns `[]StatusChange` |
| `tools/swarmery/internal/ingest/pipeline.go` (lines 19–25, 249–264) | `Config.OnSessionTerminal` callback + error-count query in `recomputeStatuses` |
| `tools/swarmery/internal/ingest/pipeline_test.go` | new `TestStatusTicker_OnSessionTerminal` |
| `tools/swarmery/internal/approvals/approvals.go` (lines 15–30, 99–107, 249–316, 393–446) | `Options.Notifier`, `notifyApproval`, rule evaluation in `Open`, `tool_name` in `resolveLocked` select |
| `tools/swarmery/cmd/swarmery/main.go` (lines 93–122, 506–629, ~654) | `--notify-*` flags, notifier construction, `OnSessionTerminal` closure, usage text, `envOr` helper |
| `tools/swarmery/internal/store/migrate_test.go` | migration-0013 shape test |
| `tools/swarmery/internal/api/routes.go` (before line 100) | 4 new `/api/approval-rules` routes |
| `tools/swarmery/web/src/api/types.ts` (~line 425) | `ApprovalRule` interface (additive) |
| `tools/swarmery/web/src/api.ts` (imports + ~line 285) | rules client functions |
| `tools/swarmery/web/src/lib/approvals.ts` (append) | `suggestRulePattern` |
| `tools/swarmery/web/src/pages/Approvals.tsx` | Rules section, add-rule form, "always allow…" shortcut on `PendingCard` |
| `tools/swarmery/web/src/App.tsx` (imports, ~line 46–52, 123–127) | prefs state, `useBrowserNotifications`, `NotifySettings` in header |

All Go commands below run from `/Volumes/Work/swarmery/tools/swarmery`; all npm commands from `/Volumes/Work/swarmery/tools/swarmery/web`.

---

### Task 1: `internal/notify` — webhook dispatcher core

**Files:**
- Create: `tools/swarmery/internal/notify/notify.go`
- Create: `tools/swarmery/internal/notify/notify_test.go`

- [x] Write the failing test file `internal/notify/notify_test.go`:

```go
package notify

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestConfigValidate(t *testing.T) {
	cases := []struct {
		name string
		cfg  Config
		ok   bool
	}{
		{"generic ok", Config{URL: "http://localhost:9/hook"}, true},
		{"ntfy ok", Config{URL: "https://ntfy.sh/my-topic", Template: TemplateNtfy}, true},
		{"telegram ok", Config{URL: "https://api.telegram.org/bot123:abc/sendMessage", Template: TemplateTelegram, TelegramChat: "42"}, true},
		{"empty url", Config{}, false},
		{"bad scheme", Config{URL: "ftp://x"}, false},
		{"unknown template", Config{URL: "http://x", Template: "carrier-pigeon"}, false},
		{"telegram without chat", Config{URL: "http://x", Template: TemplateTelegram}, false},
		{"unknown event", Config{URL: "http://x", Events: []string{"session_completed", "nope"}}, false},
	}
	for _, c := range cases {
		if err := c.cfg.withDefaults().validate(); (err == nil) != c.ok {
			t.Errorf("%s: validate() err = %v, want ok=%v", c.name, err, c.ok)
		}
	}
}

func TestBuildRequestGeneric(t *testing.T) {
	cfg := Config{URL: "http://receiver.local/hook"}.withDefaults()
	e := Event{Type: EventApprovalRequested, TS: "2026-07-16T10:00:00.000Z",
		Project: "proj", SessionID: 3, RequestID: 7, Tool: "Bash",
		Title: "Approval needed: Bash", Body: "proj — Bash: git push"}
	req, err := buildRequest(cfg, e)
	if err != nil {
		t.Fatal(err)
	}
	if req.Method != http.MethodPost || req.URL.String() != cfg.URL {
		t.Fatalf("req = %s %s", req.Method, req.URL)
	}
	if ct := req.Header.Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q", ct)
	}
	body, _ := io.ReadAll(req.Body)
	var got Event
	if err := json.Unmarshal(body, &got); err != nil || got != e {
		t.Errorf("body = %s (err %v), want the Event verbatim", body, err)
	}
}

func TestBuildRequestNtfy(t *testing.T) {
	cfg := Config{URL: "https://ntfy.sh/topic", Template: TemplateNtfy}.withDefaults()
	e := Event{Type: EventApprovalRequested, Title: "Approval needed: Bash", Body: "proj — git push"}
	req, err := buildRequest(cfg, e)
	if err != nil {
		t.Fatal(err)
	}
	if got := req.Header.Get("Title"); got != e.Title {
		t.Errorf("Title header = %q", got)
	}
	if got := req.Header.Get("Priority"); got != "high" {
		t.Errorf("Priority = %q, want high for approval_requested", got)
	}
	if got := req.Header.Get("Tags"); got == "" {
		t.Error("Tags header missing")
	}
	body, _ := io.ReadAll(req.Body)
	if string(body) != e.Body {
		t.Errorf("body = %q, want plain-text Body", body)
	}
}

func TestBuildRequestTelegram(t *testing.T) {
	cfg := Config{URL: "https://api.telegram.org/bot1:a/sendMessage",
		Template: TemplateTelegram, TelegramChat: "-100777"}.withDefaults()
	e := Event{Type: EventSessionCompleted, Title: "Session finished", Body: "proj — fix the build"}
	req, err := buildRequest(cfg, e)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(req.Body)
	var got struct {
		ChatID string `json:"chat_id"`
		Text   string `json:"text"`
	}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("body = %s: %v", body, err)
	}
	if got.ChatID != "-100777" || !strings.Contains(got.Text, "Session finished") ||
		!strings.Contains(got.Text, "fix the build") {
		t.Errorf("telegram body = %+v", got)
	}
}

// TestNotifierDelivers: end-to-end — Emit → worker → HTTP POST arrives.
func TestNotifierDelivers(t *testing.T) {
	got := make(chan Event, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var e Event
		json.NewDecoder(r.Body).Decode(&e)
		got <- e
	}))
	defer srv.Close()

	n, err := New(Config{URL: srv.URL, Events: []string{EventSessionError}})
	if err != nil {
		t.Fatal(err)
	}
	defer n.Close()

	n.Emit(Event{Type: EventSessionError, Title: "t", Body: "b"})
	select {
	case e := <-got:
		if e.Type != EventSessionError || e.TS == "" {
			t.Errorf("delivered = %+v (TS must be stamped)", e)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("event not delivered within 3s")
	}
}

// TestNotifierFiltersAndNilSafe: events outside --notify-events are dropped
// before the queue; a nil Notifier ignores Emit.
func TestNotifierFiltersAndNilSafe(t *testing.T) {
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
	}))
	defer srv.Close()

	n, err := New(Config{URL: srv.URL, Events: []string{EventApprovalRequested}})
	if err != nil {
		t.Fatal(err)
	}
	n.Emit(Event{Type: EventSessionCompleted}) // filtered
	n.Emit(Event{Type: EventApprovalRequested})
	deadline := time.Now().Add(3 * time.Second)
	for hits.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	n.Close()
	if hits.Load() != 1 {
		t.Errorf("receiver hits = %d, want exactly 1 (filtered event must not POST)", hits.Load())
	}

	var nilN *Notifier
	nilN.Emit(Event{Type: EventApprovalRequested}) // must not panic
}

// TestNotifierNeverBlocks: with the worker wedged on a slow receiver and the
// queue full, Emit returns immediately (drop-with-log).
func TestNotifierNeverBlocks(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
	}))
	defer srv.Close()
	defer close(release)

	n, err := New(Config{URL: srv.URL, Events: KnownEvents, QueueSize: 1, Timeout: 30 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		for i := 0; i < 10; i++ {
			n.Emit(Event{Type: EventSessionCompleted})
		}
		close(done)
	}()
	select {
	case <-done: // Emit dropped the overflow — good
	case <-time.After(2 * time.Second):
		t.Fatal("Emit blocked on a full queue")
	}
}
```

- [x] Run: `go test ./internal/notify/` — expect compile failure (`package notify` does not exist yet).
- [x] Implement `internal/notify/notify.go`:

```go
// Package notify is the outbound webhook dispatcher of the control plane:
// one Notifier POSTs notifications about approval and session lifecycle
// events to a single configured URL (generic JSON, ntfy.sh, or a Telegram
// bot). Fire-and-forget by design: a buffered queue + one worker goroutine,
// a short per-POST timeout, NO retries, drop-with-log on overflow — a slow
// or dead receiver must never back-pressure the approvals path (KISS).
package notify

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Event types — the --notify-events vocabulary.
const (
	EventApprovalRequested = "approval_requested"
	EventApprovalExpired   = "approval_expired"
	EventSessionCompleted  = "session_completed"
	EventSessionError      = "session_error"
)

// KnownEvents lists every valid --notify-events entry.
var KnownEvents = []string{
	EventApprovalRequested, EventApprovalExpired, EventSessionCompleted, EventSessionError,
}

// Body templates (--notify-template).
const (
	TemplateGeneric  = "generic"  // raw Event JSON
	TemplateNtfy     = "ntfy"     // plain-text body + Title/Priority/Tags headers (ntfy.sh)
	TemplateTelegram = "telegram" // Bot API sendMessage JSON {chat_id, text}
)

// tsFormat matches the millisecond-Z timestamp style used across the daemon.
const tsFormat = "2006-01-02T15:04:05.000Z"

// Event is one outbound notification. Title/Body are the human lines every
// template renders; the id fields ride along for generic JSON consumers.
type Event struct {
	Type      string `json:"type"`
	TS        string `json:"ts"`
	Project   string `json:"project,omitempty"`
	SessionID int64  `json:"sessionId,omitempty"`
	RequestID int64  `json:"requestId,omitempty"`
	Tool      string `json:"tool,omitempty"`
	Title     string `json:"title"`
	Body      string `json:"body"`
}

// Config tunes a Notifier; zero values fall back to defaults.
type Config struct {
	URL          string        // receiver URL (required)
	Events       []string      // enabled event types (default: approval_requested)
	Template     string        // generic | ntfy | telegram (default: generic)
	TelegramChat string        // chat_id — required when Template == telegram
	Timeout      time.Duration // per-POST timeout (default 5s)
	QueueSize    int           // buffered queue length (default 64)
	Client       *http.Client  // test seam (default: &http.Client{Timeout: Timeout})
}

func (c Config) withDefaults() Config {
	if c.Template == "" {
		c.Template = TemplateGeneric
	}
	if len(c.Events) == 0 {
		c.Events = []string{EventApprovalRequested}
	}
	// Tolerate "a, b" flag input: trim entries, drop empties.
	events := make([]string, 0, len(c.Events))
	for _, e := range c.Events {
		if e = strings.TrimSpace(e); e != "" {
			events = append(events, e)
		}
	}
	c.Events = events
	if c.Timeout <= 0 {
		c.Timeout = 5 * time.Second
	}
	if c.QueueSize <= 0 {
		c.QueueSize = 64
	}
	if c.Client == nil {
		c.Client = &http.Client{Timeout: c.Timeout}
	}
	return c
}

func (c Config) validate() error {
	u, err := url.Parse(c.URL)
	if err != nil || c.URL == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return fmt.Errorf("notify URL must be an http(s) URL, got %q", c.URL)
	}
	switch c.Template {
	case TemplateGeneric, TemplateNtfy:
	case TemplateTelegram:
		if c.TelegramChat == "" {
			return fmt.Errorf("template %q requires --notify-telegram-chat", TemplateTelegram)
		}
	default:
		return fmt.Errorf("unknown notify template %q (want %s|%s|%s)",
			c.Template, TemplateGeneric, TemplateNtfy, TemplateTelegram)
	}
	known := map[string]bool{}
	for _, e := range KnownEvents {
		known[e] = true
	}
	for _, e := range c.Events {
		if !known[e] {
			return fmt.Errorf("unknown notify event %q (want any of %s)",
				e, strings.Join(KnownEvents, ", "))
		}
	}
	return nil
}

// Notifier posts events from a buffered queue on one worker goroutine.
type Notifier struct {
	cfg     Config
	enabled map[string]bool
	ch      chan Event
	done    chan struct{}
}

// New validates cfg and starts the worker goroutine.
func New(cfg Config) (*Notifier, error) {
	cfg = cfg.withDefaults()
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	n := &Notifier{
		cfg:     cfg,
		enabled: map[string]bool{},
		ch:      make(chan Event, cfg.QueueSize),
		done:    make(chan struct{}),
	}
	for _, e := range cfg.Events {
		n.enabled[e] = true
	}
	go n.run()
	return n, nil
}

// Emit enqueues one event. Nil-receiver safe (a disabled notifier is a nil
// pointer, mirroring the nil-guarded bus). Events outside --notify-events are
// filtered here; a full queue drops with a log line — Emit NEVER blocks.
func (n *Notifier) Emit(e Event) {
	if n == nil || !n.enabled[e.Type] {
		return
	}
	if e.TS == "" {
		e.TS = time.Now().UTC().Format(tsFormat)
	}
	select {
	case n.ch <- e:
	default:
		log.Printf("warn: notify: queue full — dropping %s event", e.Type)
	}
}

// Close stops the worker after the queue drains. Tests only — the daemon
// keeps its notifier for the whole process lifetime.
func (n *Notifier) Close() {
	close(n.ch)
	<-n.done
}

func (n *Notifier) run() {
	defer close(n.done)
	for e := range n.ch {
		n.send(e)
	}
}

// send performs one POST. One attempt, no retries (KISS): a webhook is a
// hint, the dashboard is the source of truth.
func (n *Notifier) send(e Event) {
	req, err := buildRequest(n.cfg, e)
	if err != nil {
		log.Printf("warn: notify: build %s request: %v", e.Type, err)
		return
	}
	resp, err := n.cfg.Client.Do(req)
	if err != nil {
		log.Printf("warn: notify: POST %s: %v", e.Type, err)
		return
	}
	io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
	resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		log.Printf("warn: notify: POST %s: receiver answered %d", e.Type, resp.StatusCode)
	}
}

// ntfyTags / ntfyPriority render the per-event ntfy.sh decorations
// (https://docs.ntfy.sh/publish/ — Title/Priority/Tags headers).
var ntfyTags = map[string]string{
	EventApprovalRequested: "raised_hand",
	EventApprovalExpired:   "hourglass",
	EventSessionCompleted:  "white_check_mark",
	EventSessionError:      "rotating_light",
}

func ntfyPriority(eventType string) string {
	if eventType == EventApprovalRequested {
		return "high"
	}
	return "default"
}

// buildRequest renders one Event into an *http.Request per template.
// Pure — unit-tested directly.
func buildRequest(cfg Config, e Event) (*http.Request, error) {
	switch cfg.Template {
	case TemplateNtfy:
		req, err := http.NewRequest(http.MethodPost, cfg.URL, strings.NewReader(e.Body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "text/plain; charset=utf-8")
		req.Header.Set("Title", e.Title)
		req.Header.Set("Priority", ntfyPriority(e.Type))
		if tag, ok := ntfyTags[e.Type]; ok {
			req.Header.Set("Tags", tag)
		}
		return req, nil
	case TemplateTelegram:
		body, err := json.Marshal(map[string]any{
			"chat_id":                  cfg.TelegramChat,
			"text":                     e.Title + "\n" + e.Body,
			"disable_web_page_preview": true,
		})
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequest(http.MethodPost, cfg.URL, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		return req, nil
	default: // TemplateGeneric
		body, err := json.Marshal(e)
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequest(http.MethodPost, cfg.URL, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		return req, nil
	}
}
```

- [x] Run: `go test ./internal/notify/` — all tests pass.
- [x] Run: `go vet ./internal/notify/` — clean.
- [x] Commit: `feat(swarmery): internal/notify webhook dispatcher (generic/ntfy/telegram)`

---

### Task 2: session events + status-ticker wiring

**Files:**
- Create: `tools/swarmery/internal/notify/session.go`
- Create: `tools/swarmery/internal/notify/session_test.go`
- Modify: `tools/swarmery/internal/ingest/status.go` (lines 57–112)
- Modify: `tools/swarmery/internal/ingest/pipeline.go` (Config lines 19–25; `recomputeStatuses` lines 249–264)
- Modify: `tools/swarmery/internal/ingest/pipeline_test.go` (append one test)

- [x] Write the failing test `internal/notify/session_test.go`:

```go
package notify

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

func sessionTestDB(t *testing.T) (*sql.DB, int64) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(
		`INSERT INTO projects (path, slug, name, first_seen)
		 VALUES ('/tmp/proj', '-tmp-proj', 'proj', '2026-07-16T09:00:00.000Z')`); err != nil {
		t.Fatal(err)
	}
	res, err := db.Exec(
		`INSERT INTO sessions (project_id, session_uuid, cwd, status, started_at, title, source)
		 VALUES (1, 'uuid-1', '/tmp/proj', 'completed', '2026-07-16T09:00:00.000Z', 'fix the build', 'jsonl')`)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return db, id
}

func TestSessionEventCompleted(t *testing.T) {
	db, id := sessionTestDB(t)
	e, err := SessionEvent(db, id, 0)
	if err != nil {
		t.Fatal(err)
	}
	if e.Type != EventSessionCompleted || e.SessionID != id || e.Project != "proj" {
		t.Errorf("event = %+v", e)
	}
	if !strings.Contains(e.Body, "fix the build") {
		t.Errorf("body = %q, want the session title", e.Body)
	}
}

func TestSessionEventWithErrors(t *testing.T) {
	db, id := sessionTestDB(t)
	e, err := SessionEvent(db, id, 3)
	if err != nil {
		t.Fatal(err)
	}
	if e.Type != EventSessionError {
		t.Errorf("type = %s, want %s", e.Type, EventSessionError)
	}
	if !strings.Contains(e.Body, "3 error(s)") {
		t.Errorf("body = %q, want the error count", e.Body)
	}
}
```

- [x] Run: `go test ./internal/notify/ -run TestSessionEvent` — compile failure (`SessionEvent` undefined).
- [x] Implement `internal/notify/session.go`:

```go
package notify

import (
	"database/sql"
	"fmt"
)

// SessionEvent builds the session_completed / session_error event for a
// session the status ticker just moved to 'completed'. errorCount is the
// caller's COUNT of the session's events with status='error' (the same
// predicate the stats endpoints use); > 0 flips the type to session_error.
func SessionEvent(db *sql.DB, sessionID int64, errorCount int) (Event, error) {
	var uuid, title, project string
	err := db.QueryRow(
		`SELECT s.session_uuid, COALESCE(s.title, ''), COALESCE(p.name, p.slug)
		 FROM sessions s JOIN projects p ON p.id = s.project_id
		 WHERE s.id = ?`, sessionID).Scan(&uuid, &title, &project)
	if err != nil {
		return Event{}, fmt.Errorf("load session %d: %w", sessionID, err)
	}
	label := title
	if label == "" {
		label = uuid
	}
	if errorCount > 0 {
		return Event{
			Type: EventSessionError, SessionID: sessionID, Project: project,
			Title: "Session finished with errors",
			Body:  fmt.Sprintf("%s — %s (%d error(s))", project, label, errorCount),
		}, nil
	}
	return Event{
		Type: EventSessionCompleted, SessionID: sessionID, Project: project,
		Title: "Session finished",
		Body:  fmt.Sprintf("%s — %s", project, label),
	}, nil
}
```

- [x] Run: `go test ./internal/notify/` — pass.
- [x] Append the failing ticker test to `internal/ingest/pipeline_test.go` (package `ingest`; reuses the file's existing `store.Open` + `count` helpers):

```go
// TestStatusTicker_OnSessionTerminal: the ticker callback fires exactly once
// per transition to 'completed', carrying the session's error-event count;
// active→idle transitions must not fire it.
func TestStatusTicker_OnSessionTerminal(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "term.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Now().UTC()
	if _, err := db.Exec(
		`INSERT INTO projects (path, slug, name, first_seen)
		 VALUES ('/tmp/t-proj', '-tmp-t-proj', 't-proj', ?)`,
		now.Format("2006-01-02T15:04:05.000Z")); err != nil {
		t.Fatal(err)
	}
	insert := func(uuid, status string, age time.Duration) int64 {
		r, err := db.Exec(
			`INSERT INTO sessions (project_id, session_uuid, status, started_at, ended_at)
			 VALUES (1, ?, ?, ?, ?)`,
			uuid, status, now.Add(-2*time.Hour).Format(time.RFC3339),
			now.Add(-age).UTC().Format("2006-01-02T15:04:05.000Z"))
		if err != nil {
			t.Fatal(err)
		}
		id, _ := r.LastInsertId()
		return id
	}
	toDone := insert("t-done", "idle", 45*time.Minute)   // idle → completed (fires)
	toIdle := insert("t-idle", "active", 10*time.Minute) // active → idle (must NOT fire)
	_ = toIdle
	// Two error events on the completing session.
	for i, dk := range []string{"t:e1", "t:e2"} {
		if _, err := db.Exec(
			`INSERT INTO events (session_id, ts, type, status, payload, dedup_key)
			 VALUES (?, ?, 'tool_call', 'error', '{}', ?)`,
			toDone, now.Add(-time.Duration(i)*time.Minute).Format("2006-01-02T15:04:05.000Z"), dk); err != nil {
			t.Fatal(err)
		}
	}

	type fired struct {
		id   int64
		errs int
	}
	var got []fired
	p := NewPipeline(db, Config{OnSessionTerminal: func(id int64, errs int) {
		got = append(got, fired{id, errs})
	}}, nil)
	p.recomputeStatuses()

	if len(got) != 1 || got[0].id != toDone || got[0].errs != 2 {
		t.Fatalf("OnSessionTerminal calls = %+v, want [{%d 2}]", got, toDone)
	}
}
```

- [x] Run: `go test ./internal/ingest/ -run TestStatusTicker_OnSessionTerminal` — compile failure (`Config` has no `OnSessionTerminal` field). Check the file imports `path/filepath`, `time`, and `store`; add them if the existing test file lacks any.
- [x] Modify `internal/ingest/status.go`: replace the `RecomputeStatuses` block (lines 57–112) so it returns statuses:

```go
// StatusChange is one ticker transition: the session row id and the status
// it was just moved to.
type StatusChange struct {
	ID     int64
	Status string
}

// RecomputeStatuses moves stale sessions forward (active → idle → completed)
// based on their last record timestamp, returning each changed session with
// its NEW status so the caller can emit session_updated (and, for
// 'completed', the terminal-notify callback). Reactivation happens on the
// ingest path (new records re-upsert the session), never here.
//
// Liveness override: a session is never fast-forwarded to "completed" while
// procwatch believes its process is still alive — it caps at "idle" so a
// live-but-quiet session stops reporting "Done". Sessions with no liveness
// signal (proc_state NULL/dead/unknown) keep the pure time-based fallback;
// procwatch itself already flips genuinely dead ones to "completed".
func RecomputeStatuses(db *sql.DB, t Thresholds, now time.Time) ([]StatusChange, error) {
	rows, err := db.Query(
		`SELECT id, status, COALESCE(ended_at, started_at), proc_state FROM sessions
		 WHERE status IN ('active','idle')`)
	if err != nil {
		return nil, err
	}
	var changes []StatusChange
	for rows.Next() {
		var id int64
		var status, lastTS string
		var procState sql.NullString
		if err := rows.Scan(&id, &status, &lastTS, &procState); err != nil {
			rows.Close()
			return nil, err
		}
		last := parseTS(lastTS)
		if last.IsZero() {
			continue // unparseable timestamp — leave the session as-is
		}
		want := StatusFor(last, now, t)
		if want == "completed" && procAlive(procState.String) {
			want = "idle" // alive but quiet — don't claim it finished
		}
		if want != status {
			changes = append(changes, StatusChange{ID: id, Status: want})
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	changed := make([]StatusChange, 0, len(changes))
	for _, c := range changes {
		if _, err := db.Exec(`UPDATE sessions SET status = ? WHERE id = ?`, c.Status, c.ID); err != nil {
			return changed, err
		}
		changed = append(changed, c)
	}
	return changed, nil
}
```

- [x] Modify `internal/ingest/pipeline.go` — add the callback to `Config` (after the `Exclude` field, line 24):

```go
	// OnSessionTerminal fires once per status-ticker transition to
	// 'completed', with the COUNT of the session's status='error' events —
	// the notify wiring point (main.go emits session_completed /
	// session_error through it). Deliberately NOT called for procwatch- or
	// approvals-driven transitions (v1 scope). May be nil.
	OnSessionTerminal func(sessionID int64, errorCount int)
```

and replace `recomputeStatuses` (lines 249–264):

```go
// recomputeStatuses ages sessions (active→idle→completed), emits
// session_updated for every transition, and fires OnSessionTerminal for
// completions (with the session's error-event count).
func (p *Pipeline) recomputeStatuses() {
	changed, err := RecomputeStatuses(p.db, p.cfg.Thresholds, time.Now())
	if err != nil {
		log.Printf("warn: ingest: status ticker: %v", err)
	}
	for _, c := range changed {
		if p.bus != nil {
			p.bus.Publish(Notification{Type: NoteSessionUpdated, SessionID: c.ID})
		}
		if c.Status == "completed" && p.cfg.OnSessionTerminal != nil {
			var errs int
			if err := p.db.QueryRow(
				`SELECT COUNT(*) FROM events WHERE session_id = ? AND status = 'error'`,
				c.ID).Scan(&errs); err != nil {
				log.Printf("warn: ingest: status ticker: error count for session %d: %v", c.ID, err)
				continue
			}
			p.cfg.OnSessionTerminal(c.ID, errs)
		}
	}
	if len(changed) > 0 {
		log.Printf("ingest: status ticker: %d session(s) transitioned", len(changed))
	}
}
```

- [x] Run: `go test ./internal/ingest/` — ALL ingest tests pass (the existing `pipeline_test.go:480` and `status_liveness_test.go:54` callers only use `len(changed)` / `_`, so the `[]StatusChange` return compiles unchanged; if any other caller surfaces, adapt it to `.ID`).
- [x] Run: `go build ./...` — whole module still compiles.
- [x] Commit: `feat(swarmery): session-finished notify wiring via status ticker`

---

### Task 3: approval webhook events from the approvals service

**Files:**
- Create: `tools/swarmery/internal/approvals/toolarg.go`
- Create: `tools/swarmery/internal/approvals/toolarg_test.go`
- Create: `tools/swarmery/internal/approvals/notify_test.go`
- Modify: `tools/swarmery/internal/approvals/approvals.go` (imports lines 15–30; `Options` lines 100–107; `Open` lines 249–316; `resolveLocked` lines 393–446)

- [x] Write the failing test `internal/approvals/toolarg_test.go`:

```go
package approvals

import (
	"encoding/json"
	"testing"
)

func TestArgOf(t *testing.T) {
	cases := []struct {
		tool  string
		input string
		want  string
		ok    bool
	}{
		{"Bash", `{"command":"git push origin","description":"d"}`, "git push origin", true},
		{"Read", `{"file_path":"/etc/hosts"}`, "/etc/hosts", true},
		{"Write", `{"file_path":"/tmp/x","content":"…"}`, "/tmp/x", true},
		{"Edit", `{"file_path":"a.go","old_string":"x","new_string":"y"}`, "a.go", true},
		{"WebFetch", `{"url":"https://x.dev","prompt":"p"}`, "https://x.dev", true},
		{"Glob", `{"pattern":"**/*.ts"}`, "**/*.ts", true},
		{"Grep", `{"pattern":"TODO"}`, "TODO", true},
		{"Bash", `{"description":"no command"}`, "", false}, // field absent
		{"Bash", ``, "", false},                             // empty input
		{"Bash", `not json`, "", false},                     // malformed
		{"Task", `{"prompt":"x"}`, "", false},               // unmapped tool → deny-by-default
	}
	for _, c := range cases {
		got, ok := argOf(c.tool, json.RawMessage(c.input))
		if got != c.want || ok != c.ok {
			t.Errorf("argOf(%s, %s) = (%q, %v), want (%q, %v)", c.tool, c.input, got, ok, c.want, c.ok)
		}
	}
}

func TestTruncate(t *testing.T) {
	if got := truncate("  short  ", 10); got != "short" {
		t.Errorf("truncate short = %q", got)
	}
	if got := truncate("aaaaaaaaaa", 4); got != "aaaa…" {
		t.Errorf("truncate long = %q", got)
	}
}
```

- [x] Run: `go test ./internal/approvals/ -run 'TestArgOf|TestTruncate'` — compile failure.
- [x] Implement `internal/approvals/toolarg.go`:

```go
package approvals

import (
	"encoding/json"
	"strings"
)

// toolArgFields maps a tool to the tool_input field carrying its "argument
// string" — what auto-approve rule patterns match against and what webhook
// notification bodies show. Deliberately a CLOSED allow-list
// (deny-by-default): a tool not listed here has no argument form, so
// Tool(argGlob) patterns can never match it.
var toolArgFields = map[string]string{
	"Bash":     "command",
	"Read":     "file_path",
	"Write":    "file_path",
	"Edit":     "file_path",
	"WebFetch": "url",
	"Glob":     "pattern",
	"Grep":     "pattern",
}

// argOf extracts the argument string of one tool call from its tool_input.
// ok=false when the tool has no mapping, tool_input is malformed, or the
// field is absent/empty.
func argOf(toolName string, toolInput json.RawMessage) (string, bool) {
	field, known := toolArgFields[toolName]
	if !known || len(toolInput) == 0 {
		return "", false
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(toolInput, &m); err != nil {
		return "", false
	}
	var v string
	if err := json.Unmarshal(m[field], &v); err != nil {
		return "", false
	}
	return v, v != ""
}

// truncate trims and caps s at max runes with an ellipsis (webhook bodies).
func truncate(s string, max int) string {
	runes := []rune(strings.TrimSpace(s))
	if len(runes) <= max {
		return string(runes)
	}
	return string(runes[:max]) + "…"
}
```

- [x] Run: `go test ./internal/approvals/ -run 'TestArgOf|TestTruncate'` — pass.
- [x] Write the failing webhook-emission test `internal/approvals/notify_test.go` (reuses `testDB`, `seedSession`, `hookInput` from `approvals_test.go` — same package):

```go
package approvals

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/notify"
)

// notifyTestSink: an httptest receiver + generic-template Notifier that
// delivers decoded Events into a channel.
func notifyTestSink(t *testing.T) (*notify.Notifier, <-chan notify.Event) {
	t.Helper()
	got := make(chan notify.Event, 8)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var e notify.Event
		if err := json.NewDecoder(r.Body).Decode(&e); err != nil {
			t.Errorf("webhook body: %v", err)
		}
		got <- e
	}))
	t.Cleanup(srv.Close)
	n, err := notify.New(notify.Config{URL: srv.URL, Events: notify.KnownEvents})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(n.Close)
	return n, got
}

func waitNotifyEvent(t *testing.T, ch <-chan notify.Event, typ string) notify.Event {
	t.Helper()
	select {
	case e := <-ch:
		if e.Type != typ {
			t.Fatalf("event type = %s, want %s", e.Type, typ)
		}
		return e
	case <-time.After(3 * time.Second):
		t.Fatalf("no %s webhook within 3s", typ)
		return notify.Event{}
	}
}

func TestOpenEmitsApprovalRequested(t *testing.T) {
	db := testDB(t)
	sid := seedSession(t, db, "uuid-notify-open")
	n, got := notifyTestSink(t)
	svc := New(db, nil, Options{Notifier: n})

	id, ch, isNew, err := svc.Open(hookInput(t, "uuid-notify-open", "Bash", "git push origin"))
	if err != nil || !isNew {
		t.Fatalf("Open: id=%d isNew=%v err=%v", id, isNew, err)
	}
	e := waitNotifyEvent(t, got, notify.EventApprovalRequested)
	if e.RequestID != id || e.SessionID != sid || e.Tool != "Bash" || e.Project != "proj" {
		t.Errorf("event = %+v", e)
	}
	if !strings.Contains(e.Body, "git push origin") {
		t.Errorf("body = %q, want the command", e.Body)
	}
	// Clean up the waiter: deny from the dashboard side.
	if err := svc.Resolve(id, StatusDenied, "dashboard", ""); err != nil {
		t.Fatal(err)
	}
	<-ch
}

func TestExpireEmitsApprovalExpired(t *testing.T) {
	db := testDB(t)
	seedSession(t, db, "uuid-notify-exp")
	n, got := notifyTestSink(t)
	svc := New(db, nil, Options{Notifier: n})

	id, ch, _, err := svc.Open(hookInput(t, "uuid-notify-exp", "Bash", "rm -rf ."))
	if err != nil {
		t.Fatal(err)
	}
	waitNotifyEvent(t, got, notify.EventApprovalRequested)
	if err := svc.Expire(id); err != nil {
		t.Fatal(err)
	}
	e := waitNotifyEvent(t, got, notify.EventApprovalExpired)
	if e.RequestID != id || !strings.Contains(e.Title, "expired") {
		t.Errorf("event = %+v", e)
	}
	<-ch // drain the expired decision
}

// TestDenyEmitsNothingExtra: a plain dashboard deny sends no webhook (only
// requested/expired are approval events).
func TestDenyEmitsNothingExtra(t *testing.T) {
	db := testDB(t)
	seedSession(t, db, "uuid-notify-deny")
	n, got := notifyTestSink(t)
	svc := New(db, nil, Options{Notifier: n})

	id, ch, _, err := svc.Open(hookInput(t, "uuid-notify-deny", "Read", "x"))
	if err != nil {
		t.Fatal(err)
	}
	waitNotifyEvent(t, got, notify.EventApprovalRequested)
	if err := svc.Resolve(id, StatusDenied, "dashboard", "no"); err != nil {
		t.Fatal(err)
	}
	<-ch
	select {
	case e := <-got:
		t.Fatalf("unexpected webhook after deny: %+v", e)
	case <-time.After(300 * time.Millisecond):
	}
}
```

- [x] Run: `go test ./internal/approvals/ -run 'TestOpenEmits|TestExpireEmits|TestDenyEmits'` — compile failure (`Options` has no `Notifier`).
- [x] Modify `internal/approvals/approvals.go`:
  1. Add `"github.com/atretyak1985/swarmery/tools/swarmery/internal/notify"` to the import block (lines 15–30).
  2. Add to `Options` (after the `Now` field, line 106):

```go
	// Notifier is the outbound webhook dispatcher (nil = disabled). Emit is
	// nil-receiver-safe and never blocks (buffered queue, drop on overflow).
	Notifier *notify.Notifier
```

  3. In `Open` (line 315), immediately before `return id, ch, true, nil`, add:

```go
	s.notifyApproval(notify.EventApprovalRequested, id, sessionID, in.ToolName, in.ToolInput)
```

  4. In `resolveLocked` (lines 393–403), extend the initial select to also read `tool_name`:

```go
	var sessionID int64
	var cur, toolName string
	err := s.db.QueryRow(
		`SELECT session_id, status, tool_name FROM permission_requests WHERE id = ?`, id).
		Scan(&sessionID, &cur, &toolName)
```

  and after the two `s.publish(...)` calls (line 438), add:

```go
	if status == StatusExpired {
		s.notifyApproval(notify.EventApprovalExpired, id, sessionID, toolName, nil)
	}
```

  5. Append the helper (new section before `── helpers ──`):

```go
// ── outbound webhooks (control-plane v2) ─────────────────────────────────────

// notifyApproval emits one webhook event for a permission request. Never
// blocks and never fails the caller: Notifier.Emit is nil-safe and
// queue-dropping; the project lookup failing just blanks the label.
func (s *Service) notifyApproval(typ string, requestID, sessionID int64, toolName string, toolInput json.RawMessage) {
	if s.opt.Notifier == nil {
		return
	}
	var project string
	if err := s.db.QueryRow(
		`SELECT COALESCE(p.name, p.slug) FROM sessions se
		 JOIN projects p ON p.id = se.project_id WHERE se.id = ?`,
		sessionID).Scan(&project); err != nil {
		project = ""
	}
	body := toolName
	if arg, ok := argOf(toolName, toolInput); ok {
		body = toolName + ": " + truncate(arg, 160)
	}
	if project != "" {
		body = project + " — " + body
	}
	title := "Approval needed: " + toolName
	if typ == notify.EventApprovalExpired {
		title = "Approval expired: " + toolName
	}
	s.opt.Notifier.Emit(notify.Event{
		Type: typ, SessionID: sessionID, RequestID: requestID,
		Project: project, Tool: toolName, Title: title, Body: body,
	})
}
```

- [x] Run: `go test ./internal/approvals/` — ALL approvals tests pass (existing ones exercise `Options{}` with a nil Notifier — nil-safe path).
- [x] Run: `go test ./internal/ingest/ ./internal/api/` — the interplay tests still pass.
- [x] Commit: `feat(swarmery): approval_requested/expired webhook events from approvals service`

---

### Task 4: `serve` flags + daemon wiring

**Files:**
- Modify: `tools/swarmery/cmd/swarmery/main.go` (usage lines 93–122; `cmdServe` lines 506–629; helpers after line 654)

This is pure wiring — `notify.Config` validation (Task 1) and the emit paths (Tasks 2–3) are already covered by tests; the gate here is a clean build plus a smoke run.

- [x] Add the import `"github.com/atretyak1985/swarmery/tools/swarmery/internal/notify"` to `cmd/swarmery/main.go`.
- [x] In `cmdServe` (after the `answerDelivery` flag, line 516), register the flags:

```go
	notifyURL := fs.String("notify-url", os.Getenv("SWARMERY_NOTIFY_URL"),
		"webhook URL to POST notifications to (env: SWARMERY_NOTIFY_URL; empty disables). NOTE: bodies include project names and tool arguments — point this only at receivers you trust")
	notifyEvents := fs.String("notify-events", envOr("SWARMERY_NOTIFY_EVENTS", notify.EventApprovalRequested),
		"comma-separated events to send: approval_requested, approval_expired, session_completed, session_error (env: SWARMERY_NOTIFY_EVENTS)")
	notifyTemplate := fs.String("notify-template", envOr("SWARMERY_NOTIFY_TEMPLATE", notify.TemplateGeneric),
		"webhook body template: generic (raw JSON) | ntfy (text body + Title/Priority/Tags headers) | telegram (Bot API sendMessage JSON) (env: SWARMERY_NOTIFY_TEMPLATE)")
	notifyTelegramChat := fs.String("notify-telegram-chat", os.Getenv("SWARMERY_NOTIFY_TELEGRAM_CHAT"),
		"Telegram chat_id, required with --notify-template=telegram (env: SWARMERY_NOTIFY_TELEGRAM_CHAT)")
```

- [x] After the `db, err := store.Open(*dbPath)` block (line 526–530), construct the notifier and the ticker closure (BEFORE the `if !*noIngest` block so `cfg.OnSessionTerminal` is set before `NewPipeline`):

```go
	// control-plane v2: outbound webhook notifier (nil = disabled; Emit is
	// nil-receiver-safe everywhere it is wired).
	var notifier *notify.Notifier
	if *notifyURL != "" {
		notifier, err = notify.New(notify.Config{
			URL:          *notifyURL,
			Events:       strings.Split(*notifyEvents, ","),
			Template:     *notifyTemplate,
			TelegramChat: *notifyTelegramChat,
		})
		if err != nil {
			return fmt.Errorf("notify config: %w", err)
		}
		log.Printf("swarmery notifier posting [%s] to %s (template %s)",
			*notifyEvents, *notifyURL, *notifyTemplate)
		cfg.OnSessionTerminal = func(sessionID int64, errorCount int) {
			evt, err := notify.SessionEvent(db, sessionID, errorCount)
			if err != nil {
				log.Printf("warn: notify: session event %d: %v", sessionID, err)
				return
			}
			notifier.Emit(evt)
		}
	}
```

- [x] Extend the approvals service construction (lines 591–596) with the notifier:

```go
	svc := approvals.New(db, bus, approvals.Options{
		Timeout:        *approvalTimeout,
		Thresholds:     cfg.Thresholds,
		Exclude:        cfg.Exclude,
		AnswerDelivery: *answerDelivery,
		Notifier:       notifier,
	})
```

- [x] Append the helper next to `envApprovalTimeout` (line ~654):

```go
// envOr returns the env value when set and non-empty, else def.
func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
```

- [x] Update `usage()`: extend the `swarmery serve` block (lines 97–101) with a line

```
                    [--notify-url <url>] [--notify-events <list>] [--notify-template <generic|ntfy|telegram>]
                    [--notify-telegram-chat <id>]
```

and append `SWARMERY_NOTIFY_URL, SWARMERY_NOTIFY_EVENTS, SWARMERY_NOTIFY_TEMPLATE, SWARMERY_NOTIFY_TELEGRAM_CHAT` to the env list (line 120–121).
- [x] Run: `go build ./...` and `go vet ./...` — clean.
- [x] Smoke test (manual): in one terminal `python3 -m http.server 9999` is not enough (needs POST) — instead run `go run ./cmd/swarmery serve --db /tmp/notify-smoke.db --no-ingest --port 7999 --notify-url http://127.0.0.1:9998/hook --notify-events approval_requested` alongside `nc -l 9998` , then `curl -s -X POST http://127.0.0.1:7999/api/hooks/permission-request -d '{"session_id":"smoke-1","tool_name":"Bash","tool_input":{"command":"ls"},"cwd":"/tmp/smokeproj"}' --max-time 3`; the `nc` terminal must show a POST with a JSON body containing `"type":"approval_requested"`. Also verify `--notify-template telegram` without `--notify-telegram-chat` exits with `notify config: template "telegram" requires --notify-telegram-chat`.
- [x] Commit: `feat(swarmery): serve --notify-* flags and daemon wiring`

---

### Task 5: migration `0013_approval_rules.sql`

**Files:**
- Create: `tools/swarmery/internal/store/migrations/0013_approval_rules.sql`
- Modify: `tools/swarmery/internal/store/migrate_test.go` (append one test)

- [x] Append the failing test to `internal/store/migrate_test.go` (package `store`):

```go
// TestMigration0013ApprovalRules: the auto-approve rules table exists with
// its defaults and the action CHECK.
func TestMigration0013ApprovalRules(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "rules.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if _, err := db.Exec(
		`INSERT INTO approval_rules (tool_pattern, created_at)
		 VALUES ('Read', '2026-07-16T00:00:00.000Z')`); err != nil {
		t.Fatalf("insert minimal rule: %v", err)
	}
	var action string
	var enabled int
	if err := db.QueryRow(
		`SELECT action, enabled FROM approval_rules WHERE id = 1`).Scan(&action, &enabled); err != nil {
		t.Fatal(err)
	}
	if action != "approve" || enabled != 1 {
		t.Errorf("defaults = (%q, %d), want ('approve', 1)", action, enabled)
	}
	if _, err := db.Exec(
		`INSERT INTO approval_rules (tool_pattern, action, created_at)
		 VALUES ('Read', 'deny', '2026-07-16T00:00:00.000Z')`); err == nil {
		t.Error("action CHECK must reject 'deny'")
	}
}
```

  (Ensure the test file imports `path/filepath`; add it if absent.)
- [x] Run: `go test ./internal/store/ -run TestMigration0013` — fails (`no such table: approval_rules`).
- [x] Create `internal/store/migrations/0013_approval_rules.sql`:

```sql
-- 0013: auto-approve rules (control-plane v2 — notifications & rules).
-- Numbered 0013: 0012 is reserved by the parallel control-plane-v2 branch;
-- migrate.go applies by filename order and tracks versions individually, so
-- the gap is harmless (precedent: the 0006/0007 workspaces/approvals split).
--
-- One row = "auto-approve this tool pattern" for one project (project_id
-- NULL = every project). tool_pattern is either `Tool` (exact tool_name,
-- any input) or `Tool(argGlob)` where `*` matches ANY run of characters in
-- the tool's argument string (Bash → tool_input.command, Read/Write/Edit →
-- file_path, WebFetch → url, Glob/Grep → pattern). Matching is
-- deny-by-default — no wildcard in the tool part, unknown tools/fields never
-- match; full semantics in internal/approvals/rules.go.
--
-- SECURITY: `Bash(git *)` is a PREFIX match on the command string — it also
-- matches `git status && rm -rf /`. Keep rules narrow; every auto-approval
-- keeps its permission_requests row (resolved_via='rule') as the audit trail.
--
-- action is CHECKed to 'approve' only: auto-DENY rules are a deliberate
-- non-goal (a wrong deny silently breaks agents; a wrong approve stays
-- visible in History).
CREATE TABLE approval_rules (
    id           INTEGER PRIMARY KEY,
    project_id   INTEGER REFERENCES projects(id),  -- NULL = all projects
    tool_pattern TEXT NOT NULL,
    action       TEXT NOT NULL DEFAULT 'approve' CHECK (action IN ('approve')),
    enabled      INTEGER NOT NULL DEFAULT 1,
    created_at   TEXT NOT NULL,
    note         TEXT
);
CREATE INDEX idx_approval_rules_lookup ON approval_rules(enabled, project_id);
```

- [x] Run: `go test ./internal/store/` — pass (the runner picks the file up via `go:embed migrations/*.sql`).
- [x] Commit: `feat(swarmery): migration 0013 approval_rules table`

---

### Task 6: rule-pattern engine (parse + glob match)

**Files:**
- Create: `tools/swarmery/internal/approvals/rules.go`
- Create: `tools/swarmery/internal/approvals/rules_test.go`

- [x] Write the failing test `internal/approvals/rules_test.go`:

```go
package approvals

import (
	"encoding/json"
	"testing"
)

func TestParseRulePattern(t *testing.T) {
	cases := []struct {
		in       string
		tool     string
		inner    string
		hasInner bool
		ok       bool
	}{
		{"Read", "Read", "", false, true},
		{"  Bash(git *)  ", "Bash", "git *", true, true},
		{"Bash(npm run test*)", "Bash", "npm run test*", true, true},
		{"mcp__ide__getDiagnostics", "mcp__ide__getDiagnostics", "", false, true}, // MCP tool names are legal tool_names
		{"WebFetch(https://docs.*/*)", "WebFetch", "https://docs.*/*", true, true},
		{"", "", "", false, false},
		{"*", "", "", false, false},                // wildcard tool part forbidden
		{"Ba*sh(x)", "", "", false, false},         // wildcard inside tool part forbidden
		{"Bash()", "", "", false, false},           // empty inner forbidden
		{"(x)", "", "", false, false},              // missing tool part
		{"AskUserQuestion", "", "", false, false},  // never auto-approvable (E12d)
		{"AskUserQuestion(*)", "", "", false, false},
	}
	for _, c := range cases {
		got, err := ParseRulePattern(c.in)
		if (err == nil) != c.ok {
			t.Errorf("ParseRulePattern(%q) err = %v, want ok=%v", c.in, err, c.ok)
			continue
		}
		if c.ok && (got.Tool != c.tool || got.Inner != c.inner || got.HasInner != c.hasInner) {
			t.Errorf("ParseRulePattern(%q) = %+v", c.in, got)
		}
	}
}

func TestRulePatternMatches(t *testing.T) {
	mustParse := func(s string) RulePattern {
		p, err := ParseRulePattern(s)
		if err != nil {
			t.Fatalf("parse %q: %v", s, err)
		}
		return p
	}
	cases := []struct {
		pattern string
		tool    string
		input   string
		want    bool
	}{
		// bare tool: any input
		{"Read", "Read", `{"file_path":"/anything"}`, true},
		{"Read", "Write", `{"file_path":"/x"}`, false},
		// Bash prefix semantics
		{"Bash(git *)", "Bash", `{"command":"git status"}`, true},
		{"Bash(git *)", "Bash", `{"command":"git status && rm -rf /"}`, true}, // documented caveat
		{"Bash(git *)", "Bash", `{"command":"gitk"}`, false},
		{"Bash(git *)", "Bash", `{"command":"git"}`, false}, // needs the space
		{"Bash(git *)", "Bash", `{"command":"sudo git push"}`, false},
		// '*' crosses '/' and spaces (custom glob, NOT path.Match)
		{"Bash(cat *)", "Bash", `{"command":"cat /etc/hosts"}`, true},
		{"Read(/workspace/*)", "Read", `{"file_path":"/workspace/a/b/c.go"}`, true},
		{"Read(/workspace/*)", "Read", `{"file_path":"/etc/passwd"}`, false},
		// exact inner (no '*')
		{"Bash(make test)", "Bash", `{"command":"make test"}`, true},
		{"Bash(make test)", "Bash", `{"command":"make test-e2e"}`, false},
		// middle + suffix segments
		{"WebFetch(https://*.ntfy.sh/*)", "WebFetch", `{"url":"https://docs.ntfy.sh/publish"}`, true},
		{"Bash(git * --force)", "Bash", `{"command":"git push --force"}`, true},
		{"Bash(git * --force)", "Bash", `{"command":"git push"}`, false},
		// deny-by-default: unmapped tool with an inner pattern never matches
		{"Task(deploy*)", "Task", `{"prompt":"deploy prod"}`, false},
		// missing / malformed input never matches an inner pattern
		{"Bash(git *)", "Bash", `{}`, false},
		{"Bash(git *)", "Bash", ``, false},
	}
	for _, c := range cases {
		p := mustParse(c.pattern)
		if got := p.Matches(c.tool, json.RawMessage(c.input)); got != c.want {
			t.Errorf("%q.Matches(%s, %s) = %v, want %v", c.pattern, c.tool, c.input, got, c.want)
		}
	}
}
```

- [x] Run: `go test ./internal/approvals/ -run 'TestParseRulePattern|TestRulePatternMatches'` — compile failure.
- [x] Implement `internal/approvals/rules.go`:

```go
package approvals

// Auto-approve rules (control-plane v2). A rule's tool_pattern is either
//
//	Tool           — exact tool_name match, any input (e.g. `Read`)
//	Tool(argGlob)  — exact tool_name AND the tool's argument string matches
//	                 the glob (e.g. `Bash(git *)`); `*` matches ANY run of
//	                 characters, including spaces and '/'
//
// Matching is deny-by-default:
//   - no wildcard in the tool part — `*` or `Ba*sh` do not parse;
//   - Tool(argGlob) only matches tools with a known argument field
//     (toolArgFields in toolarg.go); unknown tools / missing fields never match;
//   - AskUserQuestion is never auto-approvable: an answerless approve is the
//     E12d failure mode — rejected at parse AND skipped by the evaluator.
//
// SECURITY: `Bash(git *)` is a PREFIX match on tool_input.command — it also
// matches `git status && rm -rf /`. Keep rules narrow; every auto-approval
// keeps its permission_requests row (resolved_via='rule') as the audit trail.

import (
	"encoding/json"
	"fmt"
	"log"
	"regexp"
	"strings"
)

// rulePatternRe: a literal tool identifier (letters/digits/_/-, no
// wildcards), then an optional non-empty (argGlob).
var rulePatternRe = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9_-]*)(?:\((.+)\))?$`)

// RulePattern is one parsed approval_rules.tool_pattern.
type RulePattern struct {
	Tool     string // exact tool name
	Inner    string // argument glob; meaningful only when HasInner
	HasInner bool
}

// ParseRulePattern validates and parses a tool_pattern. Shared by the
// evaluator and by POST /api/approval-rules input validation.
func ParseRulePattern(s string) (RulePattern, error) {
	s = strings.TrimSpace(s)
	m := rulePatternRe.FindStringSubmatch(s)
	if m == nil {
		return RulePattern{}, fmt.Errorf(
			"invalid tool pattern %q: want Tool or Tool(argGlob); the tool part is a literal name (no wildcards)", s)
	}
	if m[1] == AskUserQuestionTool {
		return RulePattern{}, fmt.Errorf(
			"%s cannot be auto-approved — answers are required (E12d)", AskUserQuestionTool)
	}
	return RulePattern{Tool: m[1], Inner: m[2], HasInner: m[2] != ""}, nil
}

// Matches reports whether one tool call satisfies the pattern.
func (r RulePattern) Matches(toolName string, toolInput json.RawMessage) bool {
	if toolName != r.Tool {
		return false
	}
	if !r.HasInner {
		return true
	}
	arg, ok := argOf(toolName, toolInput)
	if !ok {
		return false // deny-by-default: no known argument field → no match
	}
	return globMatch(r.Inner, arg)
}

// globMatch implements the rule glob: '*' matches any run of characters
// (including '/', spaces, newlines); everything else is literal. Deliberately
// NOT path.Match — command strings and URLs contain '/' freely.
func globMatch(pattern, s string) bool {
	parts := strings.Split(pattern, "*")
	if len(parts) == 1 {
		return s == pattern // no wildcard → exact match
	}
	if !strings.HasPrefix(s, parts[0]) {
		return false
	}
	s = s[len(parts[0]):]
	for _, mid := range parts[1 : len(parts)-1] {
		if mid == "" {
			continue // consecutive '*' collapse
		}
		i := strings.Index(s, mid)
		if i < 0 {
			return false
		}
		s = s[i+len(mid):]
	}
	last := parts[len(parts)-1]
	return last == "" || strings.HasSuffix(s, last)
}

// matchRuleLocked returns the id of the FIRST enabled rule (by id order)
// matching this hook call within the session's project scope (global
// project_id-NULL rules included), or 0. Runs under s.mu — one more short
// DB round-trip on the Open path, same as every other query there.
func (s *Service) matchRuleLocked(sessionID int64, in HookInput) int64 {
	if in.ToolName == AskUserQuestionTool {
		return 0 // never auto-approve questions (E12d)
	}
	var projectID int64
	if err := s.db.QueryRow(
		`SELECT project_id FROM sessions WHERE id = ?`, sessionID).Scan(&projectID); err != nil {
		return 0
	}
	rows, err := s.db.Query(
		`SELECT id, tool_pattern FROM approval_rules
		 WHERE enabled = 1 AND action = 'approve'
		   AND (project_id IS NULL OR project_id = ?)
		 ORDER BY id`, projectID)
	if err != nil {
		log.Printf("warn: approvals: rule query: %v", err)
		return 0
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var pattern string
		if err := rows.Scan(&id, &pattern); err != nil {
			return 0
		}
		p, err := ParseRulePattern(pattern)
		if err != nil {
			log.Printf("warn: approvals: skipping rule %d: %v", id, err)
			continue
		}
		if p.Matches(in.ToolName, in.ToolInput) {
			return id
		}
	}
	return 0
}
```

- [x] Run: `go test ./internal/approvals/ -run 'TestParseRulePattern|TestRulePatternMatches'` — pass. Run `go vet ./internal/approvals/` — `matchRuleLocked` is unused for now; if vet/lint complains, that is expected to resolve in Task 7 (vet does not flag unused methods — only `go vet` clean matters).
- [x] Commit: `feat(swarmery): approval-rule pattern engine (parse + glob match)`

---

### Task 7: rule evaluation in `Open` (auto-approve, `resolved_via='rule'`)

**Files:**
- Modify: `tools/swarmery/internal/approvals/approvals.go` (`Open`, lines 306–315 after Task 3's edit)
- Modify: `tools/swarmery/internal/approvals/rules_test.go` (append service tests)
- Modify: `tools/swarmery/internal/api/approvals_test.go` (append one end-to-end long-poll test)

- [x] Append the failing service test to `internal/approvals/rules_test.go`:

```go
func seedRule(t *testing.T, db *sql.DB, projectID any, pattern string) int64 {
	t.Helper()
	res, err := db.Exec(
		`INSERT INTO approval_rules (project_id, tool_pattern, created_at)
		 VALUES (?, ?, '2026-07-16T00:00:00.000Z')`, projectID, pattern)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return id
}

// TestOpenAutoApprovesByRule: a matching enabled rule resolves the fresh row
// as approved/resolved_via='rule' — the waiter wakes immediately, the audit
// row and both events exist, and the session never sticks in
// waiting_approval.
func TestOpenAutoApprovesByRule(t *testing.T) {
	db := testDB(t)
	sid := seedSession(t, db, "uuid-rule")
	ruleID := seedRule(t, db, nil, "Bash(git *)")
	svc := New(db, nil, Options{})

	id, ch, isNew, err := svc.Open(hookInput(t, "uuid-rule", "Bash", "git push origin main"))
	if err != nil || !isNew {
		t.Fatalf("Open: id=%d isNew=%v err=%v", id, isNew, err)
	}
	select {
	case d := <-ch:
		if d.Status != StatusApproved {
			t.Fatalf("decision = %+v, want approved", d)
		}
	case <-time.After(time.Second):
		t.Fatal("waiter not woken by rule auto-approve")
	}

	var status, via, reason string
	if err := db.QueryRow(
		`SELECT status, resolved_via, reason FROM permission_requests WHERE id = ?`, id).
		Scan(&status, &via, &reason); err != nil {
		t.Fatal(err)
	}
	if status != StatusApproved || via != "rule" {
		t.Errorf("row = (%s, %s), want (approved, rule)", status, via)
	}
	if want := fmt.Sprintf("auto-approved by rule #%d", ruleID); reason != want {
		t.Errorf("reason = %q, want %q", reason, want)
	}
	// Audit trail: both events exist.
	for _, typ := range []string{"permission_request", "permission_resolved"} {
		var n int
		if err := db.QueryRow(
			`SELECT COUNT(*) FROM events WHERE session_id = ? AND type = ?`, sid, typ).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Errorf("%s events = %d, want 1", typ, n)
		}
	}
	if got := sessionStatus(t, db, sid); got == "waiting_approval" {
		t.Errorf("session stuck in waiting_approval after auto-approve")
	}
}

// TestOpenRuleScopeAndMisses: disabled rules, other-project rules and
// non-matching patterns leave the request pending.
func TestOpenRuleScopeAndMisses(t *testing.T) {
	db := testDB(t)
	seedSession(t, db, "uuid-rule-miss") // project id 1 (/tmp/proj)
	// Another project the rule is scoped to — must NOT apply here.
	if _, err := db.Exec(
		`INSERT INTO projects (path, slug, name, first_seen)
		 VALUES ('/tmp/other', '-tmp-other', 'other', '2026-07-16T00:00:00.000Z')`); err != nil {
		t.Fatal(err)
	}
	var otherID int64
	if err := db.QueryRow(`SELECT id FROM projects WHERE path = '/tmp/other'`).Scan(&otherID); err != nil {
		t.Fatal(err)
	}
	seedRule(t, db, otherID, "Bash(git *)") // scoped to the wrong project
	seedRule(t, db, nil, "Bash(npm *)")     // enabled but pattern misses
	disabledID := seedRule(t, db, nil, "Bash(git *)")
	if _, err := db.Exec(`UPDATE approval_rules SET enabled = 0 WHERE id = ?`, disabledID); err != nil {
		t.Fatal(err) // would match, but disabled
	}

	id, ch, _, err := svcOpenPending(t, db, "uuid-rule-miss", "Bash", "git push")
	if err != nil {
		t.Fatal(err)
	}
	if got := requestStatus(t, db, id); got != StatusPending {
		t.Errorf("request status = %s, want pending (no rule may match)", got)
	}
	select {
	case d := <-ch:
		t.Fatalf("unexpected decision %+v for a pending request", d)
	default:
	}
}

// svcOpenPending opens one request on a fresh Service and returns it.
func svcOpenPending(t *testing.T, db *sql.DB, uuid, tool, command string) (int64, chan Decision, bool, error) {
	t.Helper()
	svc := New(db, nil, Options{})
	return svc.Open(hookInput(t, uuid, tool, command))
}
```

  (Add `"database/sql"`, `"fmt"`, `"time"` to the test file's imports.)
- [x] Run: `go test ./internal/approvals/ -run 'TestOpenAutoApproves|TestOpenRuleScope'` — `TestOpenAutoApprovesByRule` fails (row stays pending — evaluation not wired).
- [x] Modify `Open` in `internal/approvals/approvals.go`: replace the tail (after Task 3 it reads `ch = s.attachLocked(id)` … `s.notifyApproval(…)` … `return`) with:

```go
	ch = s.attachLocked(id)
	s.publish(ingest.Notification{Type: ingest.NoteSessionUpdated, SessionID: sessionID})
	s.publish(ingest.Notification{Type: ingest.NoteEventAppended, SessionID: sessionID, EventID: eventID})
	s.publish(ingest.Notification{Type: ingest.NotePermissionRequested, SessionID: sessionID, RequestID: id})

	// control-plane v2 — auto-approve rules: a matching enabled rule resolves
	// the row immediately (resolved_via='rule'). The pending row above is
	// KEPT as the audit trail; resolveLocked inserts permission_resolved,
	// restores the session status, publishes the WS frame, and fans the
	// decision into the waiter channel just attached — the long-poll caller
	// answers {"decision":"allow"} without any human in the loop. The
	// approval_requested webhook is intentionally skipped for auto-approvals.
	if ruleID := s.matchRuleLocked(sessionID, in); ruleID != 0 {
		reason := fmt.Sprintf("auto-approved by rule #%d", ruleID)
		if err := s.resolveLocked(id, StatusApproved, "rule", reason, nil); err != nil {
			log.Printf("warn: approvals: rule %d auto-approve of request %d: %v", ruleID, id, err)
		} else {
			return id, ch, true, nil
		}
	}

	s.notifyApproval(notify.EventApprovalRequested, id, sessionID, in.ToolName, in.ToolInput)
	return id, ch, true, nil
```

- [x] Run: `go test ./internal/approvals/` — all pass.
- [x] Append the end-to-end long-poll test to `internal/api/approvals_test.go`:

```go
// TestLongPollAutoApprovedByRule: with a matching rule in place the hook
// long-poll returns allow without any dashboard action, and the row is
// audit-visible as resolved_via='rule'.
func TestLongPollAutoApprovedByRule(t *testing.T) {
	srv, db, _ := approvalsTestServer(t, approvals.Options{})
	if _, err := db.Exec(
		`INSERT INTO approval_rules (project_id, tool_pattern, created_at)
		 VALUES (NULL, 'Bash(ls*)', '2026-07-16T00:00:00.000Z')`); err != nil {
		t.Fatal(err)
	}

	r := <-postHook(srv, context.Background(), hookBody("lp-rule", "Bash", "ls -la"))
	if r.err != nil || r.status != 200 {
		t.Fatalf("long-poll result: %d %v", r.status, r.err)
	}
	var d struct {
		Decision string `json:"decision"`
	}
	if err := json.Unmarshal(r.body, &d); err != nil || d.Decision != "allow" {
		t.Fatalf("long-poll body = %s (%v)", r.body, err)
	}

	var status, via string
	if err := db.QueryRow(
		`SELECT status, resolved_via FROM permission_requests ORDER BY id DESC LIMIT 1`).
		Scan(&status, &via); err != nil {
		t.Fatal(err)
	}
	if status != "approved" || via != "rule" {
		t.Errorf("audit row = (%s, %s), want (approved, rule)", status, via)
	}
}
```

- [x] Run: `go test ./internal/api/ -run TestLongPollAutoApprovedByRule` — pass. Then the full suite: `go test ./...` — all green.
- [x] Commit: `feat(swarmery): auto-approve matching rules on permission-request open`

---

### Task 8: `/api/approval-rules` CRUD API

**Files:**
- Create: `tools/swarmery/internal/api/approval_rules.go`
- Create: `tools/swarmery/internal/api/approval_rules_test.go`
- Modify: `tools/swarmery/internal/api/routes.go` (append before the closing brace, line 100)

- [x] Write the failing test `internal/api/approval_rules_test.go` (reuses `testServerWithDB` + `getJSON` from `server_test.go`):

```go
package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func postRule(t *testing.T, url, body string) *http.Response {
	t.Helper()
	resp, err := http.Post(url+"/api/approval-rules", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestApprovalRulesCRUD(t *testing.T) {
	srv, _ := testServerWithDB(t) // fixture ingests one project (id 1)

	// Create: global rule.
	resp := postRule(t, srv.URL, `{"toolPattern":"Bash(git *)","note":"trusted git"}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d", resp.StatusCode)
	}
	var created map[string]any
	json.NewDecoder(resp.Body).Decode(&created)
	resp.Body.Close()
	if created["toolPattern"] != "Bash(git *)" || created["projectId"] != nil ||
		created["enabled"] != true || created["action"] != "approve" {
		t.Fatalf("created = %v", created)
	}
	id := int64(created["id"].(float64))

	// Create: project-scoped rule.
	resp = postRule(t, srv.URL, `{"projectId":1,"toolPattern":"Read"}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("project rule status = %d", resp.StatusCode)
	}
	resp.Body.Close()

	// Validation failures → 400.
	for _, bad := range []string{
		`{"toolPattern":"*"}`,                    // wildcard tool part
		`{"toolPattern":"AskUserQuestion"}`,      // never auto-approvable
		`{"toolPattern":""}`,                     // empty
		`{"projectId":999,"toolPattern":"Read"}`, // unknown project
		`not json`,
	} {
		resp := postRule(t, srv.URL, bad)
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("POST %s → %d, want 400", bad, resp.StatusCode)
		}
		resp.Body.Close()
	}

	// List: newest first, projectSlug joined.
	var list []map[string]any
	getJSON(t, srv.URL+"/api/approval-rules", &list)
	if len(list) != 2 || list[0]["projectSlug"] == nil {
		t.Fatalf("list = %v", list)
	}

	// PATCH toggle off.
	req, _ := http.NewRequest(http.MethodPatch,
		fmt.Sprintf("%s/api/approval-rules/%d", srv.URL, id),
		bytes.NewReader([]byte(`{"enabled":false}`)))
	req.Header.Set("Content-Type", "application/json")
	tresp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var toggled map[string]any
	json.NewDecoder(tresp.Body).Decode(&toggled)
	tresp.Body.Close()
	if tresp.StatusCode != http.StatusOK || toggled["enabled"] != false {
		t.Fatalf("toggle = %d %v", tresp.StatusCode, toggled)
	}

	// DELETE → 204, second DELETE → 404.
	for i, want := range []int{http.StatusNoContent, http.StatusNotFound} {
		req, _ := http.NewRequest(http.MethodDelete,
			fmt.Sprintf("%s/api/approval-rules/%d", srv.URL, id), nil)
		dresp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		dresp.Body.Close()
		if dresp.StatusCode != want {
			t.Errorf("delete #%d = %d, want %d", i+1, dresp.StatusCode, want)
		}
	}

	// PATCH unknown id → 404.
	req, _ = http.NewRequest(http.MethodPatch, srv.URL+"/api/approval-rules/424242",
		bytes.NewReader([]byte(`{"enabled":true}`)))
	presp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	presp.Body.Close()
	if presp.StatusCode != http.StatusNotFound {
		t.Errorf("patch unknown = %d, want 404", presp.StatusCode)
	}
}
```

- [x] Run: `go test ./internal/api/ -run TestApprovalRulesCRUD` — fails with 404s (routes absent).
- [x] Implement `internal/api/approval_rules.go`:

```go
// Auto-approve rules API (control-plane v2 — notifications & rules): CRUD
// over approval_rules. Rule EVALUATION lives in internal/approvals (Open);
// this file only manages the rows. tool_pattern semantics + the
// deny-by-default matcher: internal/approvals/rules.go.
package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/approvals"
)

// ruleTSFormat matches the millisecond-Z style of the other timestamps.
const ruleTSFormat = "2006-01-02T15:04:05.000Z"

// approvalRuleDTO mirrors ApprovalRule in web/src/api/types.ts.
type approvalRuleDTO struct {
	ID          int64   `json:"id"`
	ProjectID   *int64  `json:"projectId"`
	ProjectSlug *string `json:"projectSlug"`
	ToolPattern string  `json:"toolPattern"`
	Action      string  `json:"action"`
	Enabled     bool    `json:"enabled"`
	Note        *string `json:"note"`
	CreatedAt   string  `json:"createdAt"`
}

const approvalRuleSelect = `
	SELECT r.id, r.project_id, p.slug, r.tool_pattern, r.action, r.enabled, r.note, r.created_at
	FROM approval_rules r LEFT JOIN projects p ON p.id = r.project_id`

func scanApprovalRule(scan func(...any) error, d *approvalRuleDTO) error {
	var enabled int64
	if err := scan(&d.ID, &d.ProjectID, &d.ProjectSlug, &d.ToolPattern, &d.Action,
		&enabled, &d.Note, &d.CreatedAt); err != nil {
		return err
	}
	d.Enabled = enabled != 0
	return nil
}

func (h *Handler) approvalRuleByID(id int64) (*approvalRuleDTO, error) {
	var d approvalRuleDTO
	err := scanApprovalRule(
		h.DB.QueryRow(approvalRuleSelect+` WHERE r.id = ?`, id).Scan, &d)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// GET /api/approval-rules — every rule, newest first.
func (h *Handler) listApprovalRules(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query(approvalRuleSelect + ` ORDER BY r.id DESC`)
	if err != nil {
		writeErr(w, err)
		return
	}
	defer rows.Close()
	out := []approvalRuleDTO{}
	for rows.Next() {
		var d approvalRuleDTO
		if err := scanApprovalRule(rows.Scan, &d); err != nil {
			writeErr(w, err)
			return
		}
		out = append(out, d)
	}
	writeJSON(w, out, rows.Err())
}

// POST /api/approval-rules {projectId?, toolPattern, note?} → 201 DTO.
func (h *Handler) createApprovalRule(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ProjectID   *int64 `json:"projectId"`
		ToolPattern string `json:"toolPattern"`
		Note        string `json:"note"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
		http.Error(w, `{"error":"invalid JSON body"}`, http.StatusBadRequest)
		return
	}
	pattern := strings.TrimSpace(body.ToolPattern)
	if _, err := approvals.ParseRulePattern(pattern); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	if body.ProjectID != nil {
		var one int
		err := h.DB.QueryRow(`SELECT 1 FROM projects WHERE id = ?`, *body.ProjectID).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, `{"error":"unknown project id"}`, http.StatusBadRequest)
			return
		}
		if err != nil {
			writeErr(w, err)
			return
		}
	}
	res, err := h.DB.Exec(
		`INSERT INTO approval_rules (project_id, tool_pattern, note, created_at)
		 VALUES (?, ?, ?, ?)`,
		body.ProjectID, pattern, nullableStr(body.Note),
		time.Now().UTC().Format(ruleTSFormat))
	if err != nil {
		writeErr(w, err)
		return
	}
	id, _ := res.LastInsertId()
	d, err := h.approvalRuleByID(id)
	if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(d)
}

// PATCH /api/approval-rules/{id} {enabled} → 200 DTO.
func (h *Handler) patchApprovalRule(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, `{"error":"invalid rule id"}`, http.StatusBadRequest)
		return
	}
	var body struct {
		Enabled *bool `json:"enabled"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body); err != nil || body.Enabled == nil {
		http.Error(w, `{"error":"body must be {\"enabled\": true|false}"}`, http.StatusBadRequest)
		return
	}
	res, err := h.DB.Exec(`UPDATE approval_rules SET enabled = ? WHERE id = ?`,
		boolToInt(*body.Enabled), id)
	if err != nil {
		writeErr(w, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		http.Error(w, `{"error":"rule not found"}`, http.StatusNotFound)
		return
	}
	d, err := h.approvalRuleByID(id)
	writeJSON(w, d, err)
}

// DELETE /api/approval-rules/{id} → 204.
func (h *Handler) deleteApprovalRule(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, `{"error":"invalid rule id"}`, http.StatusBadRequest)
		return
	}
	res, err := h.DB.Exec(`DELETE FROM approval_rules WHERE id = ?`, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		http.Error(w, `{"error":"rule not found"}`, http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func nullableStr(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return strings.TrimSpace(s)
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
```

- [x] Append to `Routes` in `internal/api/routes.go` (before the closing brace):

```go
	// control-plane v2: notifications & auto-approve rules. Writes carry the
	// same D4 origin hardening as every other mutating endpoint; evaluation
	// happens inside approvals.Service.Open, never here.
	mux.HandleFunc("GET /api/approval-rules", h.listApprovalRules)
	mux.HandleFunc("POST /api/approval-rules", requireLocalOrigin(h.createApprovalRule))
	mux.HandleFunc("PATCH /api/approval-rules/{id}", requireLocalOrigin(h.patchApprovalRule))
	mux.HandleFunc("DELETE /api/approval-rules/{id}", requireLocalOrigin(h.deleteApprovalRule))
```

- [x] Run: `go test ./internal/api/` — all pass. Then `make test` — full module green.
- [x] Commit: `feat(swarmery): approval-rules CRUD API`

---

### Task 9: frontend — rules client, Rules section, "always allow…" shortcut

**Files:**
- Modify: `tools/swarmery/web/src/api/types.ts` (append after `PermissionRequest`, ~line 425)
- Modify: `tools/swarmery/web/src/api.ts` (imports lines 5–28; append after `resolveApproval`, ~line 285)
- Modify: `tools/swarmery/web/src/lib/approvals.ts` (append)
- Modify: `tools/swarmery/web/src/pages/Approvals.tsx`

No web test runner exists (see Tech Stack) — the gate for every step is `cd web && npm run build` (tsc strict) plus the manual checks at the end.

- [x] Add to `web/src/api/types.ts` (after the `PermissionRequest` interface):

```ts
/**
 * One auto-approve rule (control-plane v2 — approval_rules row). A matching
 * enabled rule resolves incoming permission requests as approved with
 * resolvedVia 'rule'; the request row stays in History as the audit trail.
 */
export interface ApprovalRule {
  id: number;
  /** null = applies to every project. */
  projectId: number | null;
  projectSlug: string | null;
  /**
   * `Tool` (exact tool, any input) or `Tool(argGlob)` — `*` matches any run
   * of characters in the tool's argument (Bash → command PREFIX, Read/Write/
   * Edit → file_path, WebFetch → url, Glob/Grep → pattern).
   */
  toolPattern: string;
  action: 'approve';
  enabled: boolean;
  note: string | null;
  createdAt: string;
}
```

- [x] Add to `web/src/api.ts` — import `ApprovalRule` in the type-import block, then append after `resolveApproval`:

```ts
// --- control-plane v2 — auto-approve rules ------------------------------------

export interface ApprovalRuleInput {
  projectId: number | null;
  toolPattern: string;
  note?: string;
}

export function fetchApprovalRules(): Promise<ApprovalRule[]> {
  if (MOCK) return Promise.resolve([]);
  return get('/api/approval-rules');
}

export async function createApprovalRule(input: ApprovalRuleInput): Promise<ApprovalRule> {
  const res = await fetch('/api/approval-rules', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  });
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string };
    throw new Error(data.error ?? `create rule failed: ${String(res.status)}`);
  }
  return (await res.json()) as ApprovalRule;
}

export async function toggleApprovalRule(id: number, enabled: boolean): Promise<ApprovalRule> {
  const res = await fetch(`/api/approval-rules/${String(id)}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ enabled }),
  });
  if (!res.ok) throw new Error(`toggle rule failed: ${String(res.status)}`);
  return (await res.json()) as ApprovalRule;
}

export async function deleteApprovalRule(id: number): Promise<void> {
  const res = await fetch(`/api/approval-rules/${String(id)}`, { method: 'DELETE' });
  if (!res.ok) throw new Error(`delete rule failed: ${String(res.status)}`);
}
```

- [x] Run: `cd web && npm run build` — must still pass (additive types only).
- [x] Append to `web/src/lib/approvals.ts`:

```ts
/**
 * Pre-fill for the "always allow…" shortcut: Bash narrows to the command's
 * first word as a prefix rule (`Bash(git *)` — NOTE: prefix matching also
 * covers chained `&& …` commands); every other tool suggests the bare tool
 * name (any input).
 */
export function suggestRulePattern(request: PermissionRequest): string {
  if (request.toolName !== 'Bash') return request.toolName;
  try {
    const parsed = JSON.parse(request.requestJson) as { tool_input?: { command?: string } };
    const first = parsed.tool_input?.command?.trim().split(/\s+/)[0];
    return first !== undefined && first !== '' ? `Bash(${first} *)` : 'Bash';
  } catch {
    return 'Bash';
  }
}
```

  (`PermissionRequest` is already imported in that file for `requestSummary`.)
- [x] Modify `web/src/pages/Approvals.tsx`:
  1. Extend imports:

```ts
import type { ApprovalRule, PermissionRequest, PermissionRequestStatus, Project, Session, WSMessage } from '../api/types';
import {
  createApprovalRule,
  deleteApprovalRule,
  fetchApprovalRules,
  fetchApprovals,
  fetchProjects,
  fetchSessions,
  resolveApproval,
  toggleApprovalRule,
  type ApprovalAction,
} from '../api';
```

  and add `suggestRulePattern` to the `../lib/approvals` import list.
  2. Add the rule components above the `PendingCard` definition:

```tsx
/* ----- auto-approve rules (control-plane v2) ----- */

interface RuleDraft {
  projectId: number | null;
  toolPattern: string;
  note: string;
}

const EMPTY_RULE_DRAFT: RuleDraft = { projectId: null, toolPattern: '', note: '' };

function RuleRow({
  rule,
  busy,
  onToggle,
  onDelete,
}: {
  rule: ApprovalRule;
  busy: boolean;
  onToggle: () => void;
  onDelete: () => void;
}): JSX.Element {
  return (
    <div className="flex flex-wrap items-center gap-x-2.5 gap-y-1 px-[15px] py-[9px]">
      <code
        className={`font-mono text-[12px] font-semibold ${
          rule.enabled ? 'text-ink' : 'text-ink-faint line-through'
        }`}
      >
        {rule.toolPattern}
      </code>
      <span className="rounded-full border border-line px-2 py-0.5 font-mono text-[10px] whitespace-nowrap text-ink-dim">
        {rule.projectSlug ?? 'all projects'}
      </span>
      {rule.note !== null && rule.note !== '' && (
        <span className="min-w-0 flex-1 basis-[140px] truncate text-[11.5px] text-ink-dim">
          {rule.note}
        </span>
      )}
      <span className="ml-auto font-mono text-[10px] whitespace-nowrap text-ink-faint">
        {fmtAgo(rule.createdAt)}
      </span>
      <button
        type="button"
        disabled={busy}
        onClick={onToggle}
        aria-pressed={rule.enabled}
        className={`rounded-lg border px-2.5 py-0.5 font-mono text-[10.5px] transition-colors disabled:opacity-50 ${
          rule.enabled
            ? 'border-green/40 text-green hover:bg-green/10'
            : 'border-line-strong text-ink-dim hover:bg-surface2'
        }`}
      >
        {rule.enabled ? 'on' : 'off'}
      </button>
      <button
        type="button"
        disabled={busy}
        onClick={onDelete}
        aria-label={`delete rule ${rule.toolPattern}`}
        className="rounded-lg border border-red/40 px-2.5 py-0.5 font-mono text-[10.5px] text-red transition-colors hover:bg-red/10 disabled:opacity-50"
      >
        delete
      </button>
    </div>
  );
}

function AddRuleForm({
  projects,
  draft,
  busy,
  error,
  onChange,
  onSubmit,
  onCancel,
}: {
  projects: Project[];
  draft: RuleDraft;
  busy: boolean;
  error: string | null;
  onChange: (next: RuleDraft) => void;
  onSubmit: () => void;
  onCancel: () => void;
}): JSX.Element {
  return (
    <form
      className="mt-2 flex flex-wrap items-center gap-2 rounded-xl border border-line bg-surface px-3 py-2.5"
      onSubmit={(e) => {
        e.preventDefault();
        onSubmit();
      }}
    >
      <select
        value={draft.projectId === null ? '' : String(draft.projectId)}
        onChange={(e) =>
          onChange({ ...draft, projectId: e.target.value === '' ? null : Number(e.target.value) })
        }
        aria-label="rule project scope"
        className="rounded-lg border border-line bg-field px-2 py-[5px] font-mono text-[11.5px] text-ink outline-none focus:border-green/40"
      >
        <option value="">all projects</option>
        {projects.map((p) => (
          <option key={p.id} value={String(p.id)}>
            {p.name ?? p.slug}
          </option>
        ))}
      </select>
      <input
        type="text"
        value={draft.toolPattern}
        onChange={(e) => onChange({ ...draft, toolPattern: e.target.value })}
        placeholder="Tool or Tool(arg glob) — e.g. Read, Bash(git *)"
        aria-label="tool pattern"
        className="min-w-0 flex-1 basis-[180px] rounded-lg border border-line bg-field px-2.5 py-[5px] font-mono text-[11.5px] text-ink transition-colors outline-none placeholder:text-ink-faint focus:border-green/40"
      />
      <input
        type="text"
        value={draft.note}
        onChange={(e) => onChange({ ...draft, note: e.target.value })}
        placeholder="note (optional)"
        aria-label="rule note"
        className="min-w-0 flex-1 basis-[120px] rounded-lg border border-line bg-field px-2.5 py-[5px] font-mono text-[11.5px] text-ink transition-colors outline-none placeholder:text-ink-faint focus:border-green/40"
      />
      <button
        type="submit"
        disabled={busy || draft.toolPattern.trim() === ''}
        className="rounded-lg border border-green/45 bg-green/12 px-3.5 py-1.5 font-mono text-[11.5px] font-semibold text-green transition-colors hover:bg-green/20 disabled:opacity-50"
      >
        add rule
      </button>
      <button
        type="button"
        onClick={onCancel}
        className="rounded-lg border border-line-strong px-3 py-1.5 font-mono text-[11.5px] text-ink-3 transition-colors hover:bg-surface2"
      >
        cancel
      </button>
      <div className="basis-full font-mono text-[10px] leading-snug text-ink-faint">
        Bash patterns match the command PREFIX — `Bash(git *)` also matches `git status &amp;&amp;
        rm -rf /`. Keep rules narrow; auto-approvals stay in History (via rule).
      </div>
      {error !== null && <div className="basis-full text-[11.5px] text-red">{error}</div>}
    </form>
  );
}
```

  3. Add the "always allow…" button to `PendingCard`: extend its props with `onAlwaysAllow: () => void;` and insert into the action row (after the deny button, before the `questions !== null` terminal button):

```tsx
        {questions === null && (
          <button
            type="button"
            disabled={busy}
            onClick={onAlwaysAllow}
            title="pre-fill an auto-approve rule from this request (the rule catches future requests; this one still needs your decision)"
            className={`${ACTION_BTN} border-line-strong font-normal text-ink-3 hover:bg-surface2`}
          >
            always allow…
          </button>
        )}
```

  4. In the `Approvals` component add state + handlers (after the existing `nowMs` state):

```tsx
  // Auto-approve rules (control-plane v2).
  const [rules, setRules] = useState<ApprovalRule[] | null>(null);
  const [projects, setProjects] = useState<Project[]>([]);
  const [ruleFormOpen, setRuleFormOpen] = useState(false);
  const [ruleDraft, setRuleDraft] = useState<RuleDraft>(EMPTY_RULE_DRAFT);
  const [ruleError, setRuleError] = useState<string | null>(null);
  const [ruleBusy, setRuleBusy] = useState(false);

  const loadRules = useCallback((): void => {
    fetchApprovalRules()
      .then(setRules)
      .catch(() => setRules([])); // rules API absent → empty section
  }, []);
  useEffect(loadRules, [loadRules]);

  // Project dropdown data — fetched once, when the form first opens.
  useEffect(() => {
    if (!ruleFormOpen || projects.length > 0) return;
    fetchProjects()
      .then(setProjects)
      .catch(() => setProjects([]));
  }, [ruleFormOpen, projects.length]);

  const submitRule = (): void => {
    setRuleBusy(true);
    setRuleError(null);
    createApprovalRule({
      projectId: ruleDraft.projectId,
      toolPattern: ruleDraft.toolPattern.trim(),
      ...(ruleDraft.note.trim() !== '' ? { note: ruleDraft.note.trim() } : {}),
    })
      .then((rule) => {
        setRules((prev) => [rule, ...(prev ?? [])]);
        setRuleDraft(EMPTY_RULE_DRAFT);
        setRuleFormOpen(false);
      })
      .catch((e: unknown) => setRuleError(String(e)))
      .finally(() => setRuleBusy(false));
  };

  const toggleRule = (rule: ApprovalRule): void => {
    setRuleBusy(true);
    toggleApprovalRule(rule.id, !rule.enabled)
      .then((updated) =>
        setRules((prev) => (prev ?? []).map((r) => (r.id === updated.id ? updated : r))),
      )
      .catch(loadRules)
      .finally(() => setRuleBusy(false));
  };

  const removeRule = (rule: ApprovalRule): void => {
    setRuleBusy(true);
    deleteApprovalRule(rule.id)
      .then(() => setRules((prev) => (prev ?? []).filter((r) => r.id !== rule.id)))
      .catch(loadRules)
      .finally(() => setRuleBusy(false));
  };

  const alwaysAllow = (request: PermissionRequest): void => {
    setRuleDraft({
      projectId: sessionOf(request.sessionId)?.projectId ?? null,
      toolPattern: suggestRulePattern(request),
      note: `always allow — from request #${String(request.id)}`,
    });
    setRuleError(null);
    setRuleFormOpen(true);
  };
```

  (Place `alwaysAllow` after the existing `sessionOf` definition so it is in scope.)
  5. Pass the shortcut into each pending card:

```tsx
            <PendingCard
              key={r.id}
              request={r}
              session={sessionOf(r.sessionId)}
              nowMs={nowMs}
              busy={busyId === r.id}
              onResolve={(action, reason, answers) => resolve(r, action, reason, answers)}
              onAlwaysAllow={() => alwaysAllow(r)}
            />
```

  6. Render the Rules section between the pending cards and the History header:

```tsx
          <div className="mt-[30px] flex items-center gap-3">
            <span className="font-mono text-[10.5px] tracking-[0.14em] text-ink-faint uppercase">
              Auto-approve rules
            </span>
            <span className="h-px flex-1 bg-line" aria-hidden="true" />
            <button
              type="button"
              onClick={() => {
                setRuleFormOpen((v) => !v);
                setRuleError(null);
              }}
              className="rounded-lg border border-line px-2.5 py-0.5 font-mono text-[10.5px] text-ink-3 transition-colors hover:bg-surface2"
            >
              {ruleFormOpen ? 'close' : '+ add rule'}
            </button>
          </div>
          {ruleFormOpen && (
            <AddRuleForm
              projects={projects}
              draft={ruleDraft}
              busy={ruleBusy}
              error={ruleError}
              onChange={setRuleDraft}
              onSubmit={submitRule}
              onCancel={() => setRuleFormOpen(false)}
            />
          )}
          {rules !== null && rules.length > 0 && (
            <div className="mt-2 divide-y divide-line-soft overflow-hidden rounded-xl border border-line">
              {rules.map((rule) => (
                <RuleRow
                  key={rule.id}
                  rule={rule}
                  busy={ruleBusy}
                  onToggle={() => toggleRule(rule)}
                  onDelete={() => removeRule(rule)}
                />
              ))}
            </div>
          )}
          {rules !== null && rules.length === 0 && !ruleFormOpen && (
            <Empty>
              no rules — matching requests auto-approve with{' '}
              <span className="font-mono text-ink">via rule</span> and stay in History for audit
            </Empty>
          )}
```

- [x] Run: `cd web && npm run build` — clean tsc + bundle.
- [x] Manual verification against a dev daemon (`make dev` or `go run ./cmd/swarmery serve` + `cd web && npm run dev`): create a rule `Bash(ls*)` (all projects) on `/approvals`; fire `curl -s -X POST http://127.0.0.1:7777/api/hooks/permission-request -d '{"session_id":"ui-rule-1","tool_name":"Bash","tool_input":{"command":"ls -la"},"cwd":"/tmp/uiproj"}' --max-time 5` and confirm it returns `{"decision":"allow"}` while the request appears directly in History with the `via rule` chip; toggle the rule off and repeat with `"session_id":"ui-rule-2"` — the request must appear as a pending card; press "always allow…" on it and confirm the form pre-fills `Bash(ls *)`.
- [x] Commit: `feat(swarmery): rules UI on approvals page + always-allow shortcut`

---

### Task 10: browser notifications (prefs, popover, WS hook)

**Files:**
- Create: `tools/swarmery/web/src/lib/notifications.ts`
- Create: `tools/swarmery/web/src/components/NotifySettings.tsx`
- Modify: `tools/swarmery/web/src/App.tsx` (imports lines 12–19; component state lines 46–52; header lines 123–127)

- [x] Create `web/src/lib/notifications.ts`:

```ts
// Browser notification preferences + dispatch (control-plane v2). Prefs live
// in localStorage; notifications fire ONLY while the tab is hidden (a visible
// dashboard already shows the change live) and only after the user granted
// the Web Notifications permission from the header popover. Clicking a
// notification focuses the tab and navigates to the approval / session.

import { useCallback, useRef } from 'react';
import { useNavigate } from 'react-router-dom';
import type { SessionStatus, WSMessage } from '../api/types';
import { useLiveUpdates } from './ws';

export interface NotifyPrefs {
  approvalRequested: boolean;
  sessionFinished: boolean;
  sessionError: boolean;
}

export const DEFAULT_PREFS: NotifyPrefs = {
  approvalRequested: false,
  sessionFinished: false,
  sessionError: false,
};

const PREFS_KEY = 'swarmery.notify-prefs';

export function loadPrefs(): NotifyPrefs {
  try {
    const raw = localStorage.getItem(PREFS_KEY);
    if (raw === null) return DEFAULT_PREFS;
    return { ...DEFAULT_PREFS, ...(JSON.parse(raw) as Partial<NotifyPrefs>) };
  } catch {
    return DEFAULT_PREFS;
  }
}

export function savePrefs(prefs: NotifyPrefs): void {
  try {
    localStorage.setItem(PREFS_KEY, JSON.stringify(prefs));
  } catch {
    // storage blocked/full — prefs stay in-memory for this tab
  }
}

export function notificationsSupported(): boolean {
  return 'Notification' in window;
}

/** Current permission, 'unsupported' when the API is absent. */
export function permissionState(): NotificationPermission | 'unsupported' {
  return notificationsSupported() ? Notification.permission : 'unsupported';
}

/** Ask for permission — must be called from a user gesture (the toggle). */
export async function requestPermission(): Promise<boolean> {
  if (!notificationsSupported()) return false;
  if (Notification.permission === 'granted') return true;
  return (await Notification.requestPermission()) === 'granted';
}

function fire(title: string, body: string, tag: string, onClick: () => void): void {
  if (!notificationsSupported() || Notification.permission !== 'granted') return;
  if (!document.hidden) return; // never notify a visible tab
  const n = new Notification(title, { body, tag });
  n.onclick = () => {
    window.focus();
    onClick();
    n.close();
  };
}

/**
 * Subscribe to the shared WS (one socket app-wide — lib/ws.ts) and fire
 * browser notifications per prefs:
 *  - permission_requested                       → "Approval needed" → /approvals
 *  - session_updated, active → completed|killed → "Session finished" → /sessions/:id
 *  - event_appended with event.type === 'error' → "Session error"   → /sessions/:id
 */
export function useBrowserNotifications(prefs: NotifyPrefs): void {
  const navigate = useNavigate();
  const prefsRef = useRef(prefs);
  prefsRef.current = prefs;
  // Last-seen status per session id — transition detection: notify only on
  // active → completed/killed, never when a stale idle session ages out.
  const statusesRef = useRef(new Map<number, SessionStatus>());

  const onMessage = useCallback(
    (msg: WSMessage): void => {
      const p = prefsRef.current;
      if (msg.type === 'permission_requested') {
        if (p.approvalRequested) {
          fire(
            `Approval needed: ${msg.payload.toolName}`,
            `request #${String(msg.payload.id)} is waiting on you`,
            `approval-${String(msg.payload.id)}`,
            () => navigate('/approvals'),
          );
        }
        return;
      }
      if (msg.type === 'session_started' || msg.type === 'session_updated') {
        const s = msg.payload;
        if (!s.id) return; // defensive — malformed frame
        const prev = statusesRef.current.get(s.id);
        statusesRef.current.set(s.id, s.status);
        const finished = s.status === 'completed' || s.status === 'killed';
        if (msg.type === 'session_updated' && prev === 'active' && finished && p.sessionFinished) {
          fire(
            s.status === 'killed' ? 'Session killed' : 'Session finished',
            `${s.projectName ?? s.projectSlug}${s.title !== null ? ` — ${s.title}` : ''}`,
            `session-${String(s.id)}`,
            () => navigate(`/sessions/${String(s.id)}`),
          );
        }
        return;
      }
      if (msg.type === 'event_appended' && msg.payload.event.type === 'error' && p.sessionError) {
        fire(
          'Session error',
          `an error event in session #${String(msg.payload.sessionId)}`,
          `session-error-${String(msg.payload.sessionId)}`,
          () => navigate(`/sessions/${String(msg.payload.sessionId)}`),
        );
      }
    },
    [navigate],
  );
  useLiveUpdates(
    onMessage,
    useCallback(() => {
      // Reconnect: nothing to refetch — missed notifications are not replayed
      // by design (the badge/REST resync already reflects reality).
    }, []),
  );
}
```

- [x] Create `web/src/components/NotifySettings.tsx`:

```tsx
// Header popover: browser-notification preferences (localStorage-backed —
// lib/notifications.ts). The first toggle-on runs the
// Notification.requestPermission() flow; browsers require a user gesture,
// which the click provides. Same hairline visual language as the other
// header controls.

import { useEffect, useRef, useState } from 'react';
import {
  notificationsSupported,
  permissionState,
  requestPermission,
  savePrefs,
  type NotifyPrefs,
} from '../lib/notifications';

const TOGGLES: { key: keyof NotifyPrefs; label: string; hint: string }[] = [
  { key: 'approvalRequested', label: 'approval requested', hint: 'a request needs a decision' },
  { key: 'sessionFinished', label: 'session finished', hint: 'an active session ended' },
  { key: 'sessionError', label: 'session error', hint: 'an error event appeared' },
];

export function NotifySettings({
  prefs,
  onChange,
}: {
  prefs: NotifyPrefs;
  onChange: (next: NotifyPrefs) => void;
}): JSX.Element {
  const [open, setOpen] = useState(false);
  const [denied, setDenied] = useState(permissionState() === 'denied');
  const ref = useRef<HTMLDivElement>(null);

  // Close on outside click.
  useEffect(() => {
    if (!open) return undefined;
    const onDown = (e: MouseEvent): void => {
      if (ref.current !== null && !ref.current.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener('mousedown', onDown);
    return () => document.removeEventListener('mousedown', onDown);
  }, [open]);

  const toggle = (key: keyof NotifyPrefs): void => {
    void (async () => {
      const enabling = !prefs[key];
      if (enabling && !(await requestPermission())) {
        setDenied(permissionState() === 'denied');
        return;
      }
      const next = { ...prefs, [key]: enabling };
      savePrefs(next);
      onChange(next);
    })();
  };

  const anyOn = Object.values(prefs).some(Boolean);

  return (
    <div className="relative" ref={ref}>
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        aria-expanded={open}
        aria-haspopup="dialog"
        className="rounded-lg border border-line bg-surface px-2.5 py-1 font-mono text-[11px] font-semibold text-ink-2 transition-colors hover:bg-surface2"
      >
        alerts{anyOn ? ' ·' : ''}
      </button>
      {open && (
        <div
          role="dialog"
          aria-label="notification preferences"
          className="absolute right-0 z-30 mt-2 w-[290px] rounded-xl border border-line bg-surface p-3"
        >
          <div className="font-mono text-[10px] tracking-[0.14em] text-ink-faint uppercase">
            browser notifications
          </div>
          {!notificationsSupported() && (
            <div className="mt-2 text-[11.5px] text-ink-dim">
              this browser does not support the Notifications API
            </div>
          )}
          {denied && (
            <div className="mt-2 text-[11.5px] text-red">
              notifications are blocked — allow them in the browser site settings, then re-toggle
            </div>
          )}
          <div className="mt-2 flex flex-col gap-1">
            {TOGGLES.map((tgl) => (
              <label
                key={tgl.key}
                className="flex min-h-9 cursor-pointer items-baseline gap-2 rounded-[7px] px-1.5 py-1 transition-colors hover:bg-surface2"
              >
                <input
                  type="checkbox"
                  checked={prefs[tgl.key]}
                  disabled={!notificationsSupported()}
                  onChange={() => toggle(tgl.key)}
                  className="translate-y-px accent-green focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand"
                />
                <span className="font-mono text-[11.5px] whitespace-nowrap text-ink">
                  {tgl.label}
                </span>
                <span className="min-w-0 flex-1 text-right text-[10.5px] text-ink-faint">
                  {tgl.hint}
                </span>
              </label>
            ))}
          </div>
          <div className="mt-2 text-[10.5px] leading-snug text-ink-faint">
            fires only while this tab is in the background; click a notification to jump to the
            approval or session
          </div>
        </div>
      )}
    </div>
  );
}
```

- [x] Modify `web/src/App.tsx`:
  1. Add imports:

```ts
import { NotifySettings } from './components/NotifySettings';
import { loadPrefs, useBrowserNotifications, type NotifyPrefs } from './lib/notifications';
```

  2. Inside `App()` (after the `pendingIds` state, line 51):

```tsx
  // Browser notifications (control-plane v2): prefs from localStorage, the
  // hook rides the same shared WS connection as the badge below.
  const [notifyPrefs, setNotifyPrefs] = useState<NotifyPrefs>(loadPrefs);
  useBrowserNotifications(notifyPrefs);
```

  3. Replace the header block (lines 123–127):

```tsx
        {!MOCK && (
          <span className="ml-auto flex items-center gap-2">
            <NotifySettings prefs={notifyPrefs} onChange={setNotifyPrefs} />
            <NewProjectButton />
          </span>
        )}
```

- [x] Run: `cd web && npm run build` — clean.
- [ ] Manual verification (dev daemon + `npm run dev`): open the "alerts" popover, enable "approval requested" — the browser permission prompt appears; grant it. Switch to another tab/window, then fire `curl -s -X POST http://127.0.0.1:7777/api/hooks/permission-request -d '{"session_id":"notif-1","tool_name":"Bash","tool_input":{"command":"echo hi"},"cwd":"/tmp/notifproj"}' --max-time 3` — an OS notification "Approval needed: Bash" appears; clicking it focuses the tab on `/approvals`. With the dashboard tab VISIBLE, repeat with `"session_id":"notif-2"` — no notification fires (document.hidden guard). Verify the toggles persist across a reload (localStorage).
- [x] Final full gate: `cd /Volumes/Work/swarmery/tools/swarmery && make test && make build` — everything green.
- [x] Commit: `feat(swarmery): browser notifications with header prefs popover`
