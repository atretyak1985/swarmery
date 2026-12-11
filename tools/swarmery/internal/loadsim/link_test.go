package loadsim

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestEventsForLineFollowsTheMod(t *testing.T) {
	tpl, err := LoadTemplate(mainFixture)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 11, 7, 0, 0, 0, time.UTC)
	kinds := map[string]int{}
	tools := map[string]bool{}
	for _, l := range tpl.Lines {
		for _, ev := range EventsForLine("sid", "/w", l, 100, at) {
			kinds[ev.Kind]++
			if ev.SessionID != "sid" || ev.CWD != "/w" || ev.At != "2026-12-11T07:00:00.000Z" {
				t.Fatalf("event envelope = %+v", ev)
			}
			if ev.Kind == "tool.call" {
				tools[ev.Payload["tool"].(string)] = true
				if h, _ := ev.Payload["inputHash"].(string); len(h) != 64 {
					t.Errorf("tool.call inputHash %q is not a hex sha-256", h)
				}
				if _, ok := ev.Payload["input"]; ok {
					t.Error("tool.call carries the input — the mod never sends it")
				}
			}
		}
	}
	// The fixture: one prompt, 6 tool_use messages (Read, Edit, Write, Bash,
	// Edit, Bash), 3 non-tool assistant messages (2 thinking, 1 text), one
	// system line.
	if kinds["turn.start"] != 1 || kinds["tool.call"] != 6 || kinds["session.measure"] != 3 || kinds["turn.complete"] != 1 {
		t.Errorf("event kinds = %v, want turn.start 1, tool.call 6, session.measure 3, turn.complete 1", kinds)
	}
	for _, name := range []string{"Read", "Edit", "Write", "Bash"} {
		if !tools[name] {
			t.Errorf("no tool.call for %s (got %v)", name, tools)
		}
	}
	if got := EventsForLine("sid", "/w", []byte("not json"), 0, at); got != nil {
		t.Errorf("garbage line → %v, want no events", got)
	}
}

func TestLinkLoopFlushesBatchesAndHoldsThePoll(t *testing.T) {
	var mu sync.Mutex
	var batches [][]LinkEvent
	polls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == linkEventsPath:
			var body struct {
				Events []LinkEvent `json:"events"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("events body: %v", err)
			}
			mu.Lock()
			batches = append(batches, body.Events)
			mu.Unlock()
			w.WriteHeader(http.StatusAccepted)
		case r.Method == http.MethodGet && r.URL.Path == linkCommandsPath:
			if r.URL.Query().Get("session") != "sid-1" || r.URL.Query().Get("wait") != "25" {
				t.Errorf("command poll query = %s", r.URL.RawQuery)
			}
			mu.Lock()
			polls++
			mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()

	tpl, err := LoadTemplate(mainFixture)
	if err != nil {
		t.Fatal(err)
	}
	s := &Session{UUID: "sid-1", CWD: "/w"}
	q := &linkQueue{}
	q.add(s, tpl.Lines[7]) // a Read tool_use
	ctx, cancel := context.WithTimeout(context.Background(), LinkFlushEvery+700*time.Millisecond)
	defer cancel()
	var st linkStats
	linkLoop(ctx, srv.Client(), srv.URL, s, q, &st)

	mu.Lock()
	defer mu.Unlock()
	if len(batches) != 1 || len(batches[0]) != 1 || batches[0][0].Kind != "tool.call" {
		t.Fatalf("batches = %+v, want one batch with the one queued tool.call", batches)
	}
	if st.posts.Load() != 1 || st.events.Load() != 1 || st.postErrs.Load() != 0 {
		t.Errorf("stats posts=%d events=%d errs=%d, want 1/1/0", st.posts.Load(), st.events.Load(), st.postErrs.Load())
	}
	if polls < 2 || st.pollErrs.Load() != 0 {
		t.Errorf("command polls = %d (errs %d), want ≥ 2 with a 1 s gap and no errors", polls, st.pollErrs.Load())
	}
}
