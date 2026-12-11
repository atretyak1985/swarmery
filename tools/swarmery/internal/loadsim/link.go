package loadsim

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"sync"
	"sync/atomic"
	"time"
)

// The swarmery-link mod runs inside every session that loads user settings —
// interactive ones and the daemon's phase runs alike (runcore restricts no
// setting source of a phase run). It is per-session daemon traffic the
// transcripts do not carry: an event batch every FlushEvery while events are
// queued (plugins/swarmery-link/hooks/lib/client.ts FLUSH_EVERY_MS) and a
// held command long-poll (lib/control.ts, wait=25 s, ≥ 1 s between polls).
// Contract: docs/mods-link-protocol.md.
const (
	LinkFlushEvery   = 2 * time.Second
	LinkPollWaitS    = 25
	linkMinPollGap   = time.Second
	linkEventsPath   = "/api/link/events"
	linkCommandsPath = "/api/link/commands"
)

// LinkEvent is one POST /api/link/events entry.
type LinkEvent struct {
	SessionID string         `json:"sessionId"`
	CWD       string         `json:"cwd"`
	Kind      string         `json:"kind"`
	At        string         `json:"at"`
	Payload   map[string]any `json:"payload,omitempty"`
}

// linkLine is what EventsForLine reads from a transcript line.
type linkLine struct {
	Type    string `json:"type"`
	Message struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

type linkBlock struct {
	Type  string          `json:"type"`
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
}

// EventsForLine maps one transcript line to the link events the mod sends for
// the same moment: a prompt starts a turn, a tool_use is a tool.call, any
// other assistant message refreshes the status line (session.measure), and a
// system line closes the turn. tokens is the running context size the
// measure reports.
func EventsForLine(sessionID, cwd string, line []byte, tokens int, at time.Time) []LinkEvent {
	var l linkLine
	if json.Unmarshal(line, &l) != nil {
		return nil
	}
	ev := func(kind string, payload map[string]any) LinkEvent {
		return LinkEvent{SessionID: sessionID, CWD: cwd, Kind: kind,
			At: at.UTC().Format("2006-01-02T15:04:05.000Z"), Payload: payload}
	}
	switch l.Type {
	case "user":
		var s string
		if json.Unmarshal(l.Message.Content, &s) == nil && s != "" {
			return []LinkEvent{ev("turn.start", nil)}
		}
	case "assistant":
		var blocks []linkBlock
		_ = json.Unmarshal(l.Message.Content, &blocks)
		var out []LinkEvent
		for _, b := range blocks {
			if b.Type != "tool_use" {
				continue
			}
			h := sha256.Sum256(b.Input)
			out = append(out, ev("tool.call", map[string]any{"tool": b.Name, "inputHash": hex.EncodeToString(h[:])}))
		}
		if len(out) > 0 {
			return out
		}
		return []LinkEvent{ev("session.measure", map[string]any{
			"context": map[string]any{"tokens": tokens, "window": 1000000, "percent": tokens / 10000},
			"cost":    map[string]any{"usd": float64(tokens) * 3e-6},
			"changed": []string{"context", "cost"},
		})}
	case "system":
		return []LinkEvent{ev("turn.complete", nil)}
	}
	return nil
}

// linkQueue is one session's pending events.
type linkQueue struct {
	mu     sync.Mutex
	events []LinkEvent
	tokens int
}

func (q *linkQueue) add(s *Session, line []byte) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.tokens += len(line) / 4
	q.events = append(q.events, EventsForLine(s.UUID, s.CWD, line, q.tokens, time.Now())...)
}

func (q *linkQueue) take() []LinkEvent {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := q.events
	q.events = nil
	return out
}

// linkStats counts the link traffic a run sent.
type linkStats struct {
	posts, events, postErrs, polls, pollErrs atomic.Int64
}

// linkLoop is one session's mod: it flushes the queue every LinkFlushEvery
// and holds the command long-poll until ctx ends. client signs (linksig).
func linkLoop(ctx context.Context, client *http.Client, base string, s *Session, q *linkQueue, st *linkStats) {
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		pollCommands(ctx, client, base, s.UUID, st)
	}()
	t := time.NewTicker(LinkFlushEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			wg.Wait()
			return
		case <-t.C:
		}
		evs := q.take()
		if len(evs) == 0 {
			continue
		}
		body, _ := json.Marshal(map[string]any{"events": evs})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+linkEventsPath, bytes.NewReader(body))
		if err != nil {
			continue
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		st.posts.Add(1)
		st.events.Add(int64(len(evs)))
		if err != nil {
			if ctx.Err() == nil {
				st.postErrs.Add(1)
			}
			continue
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusAccepted {
			st.postErrs.Add(1)
		}
	}
}

func pollCommands(ctx context.Context, client *http.Client, base, sessionID string, st *linkStats) {
	u := base + linkCommandsPath + "?session=" + url.QueryEscape(sessionID) + "&wait=" + itoa(LinkPollWaitS)
	for ctx.Err() == nil {
		start := time.Now()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return
		}
		resp, err := client.Do(req)
		st.polls.Add(1)
		if err != nil {
			if ctx.Err() == nil {
				st.pollErrs.Add(1)
			}
		} else {
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
				st.pollErrs.Add(1)
			}
		}
		if gap := linkMinPollGap - time.Since(start); gap > 0 {
			if sleepCtx(ctx, gap) != nil {
				return
			}
		}
	}
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}
