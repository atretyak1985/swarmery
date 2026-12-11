// WS live-update endpoint (wave A). Message names and payload shapes follow
// the FROZEN WSMessage type in web/src/api/types.ts — payloads are the
// Session / Event DTOs from handlers.go. Protocol doc: docs/ws-protocol.md.
package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/ingest"
)

// wsBus is the ingest notification source, attached once at daemon startup
// (a package variable so wave A does not have to touch the Handler struct).
// atomic.Pointer because tests detach/reattach it (AttachBus(nil) in
// t.Cleanup) while a prior test's still-live httptest.Server goroutine may
// be reading it from ws() — a real, -race-detected race, not contention.
var wsBus atomic.Pointer[ingest.Bus]

// AttachBus wires the ingest event bus into the /api/ws endpoint.
func AttachBus(b *ingest.Bus) { wsBus.Store(b) }

// wsClientCount reports the number of live WS subscribers for GET /api/health's
// wsClients field (fusion phase 9). 0 when the bus is not attached.
func wsClientCount() int {
	b := wsBus.Load()
	if b == nil {
		return 0
	}
	return b.SubscriberCount()
}

// publishSessionUpdated notifies WS subscribers that a session row changed so
// the dashboard reflects it without waiting for the next procwatch tick. A
// no-op when the bus is not attached (e.g. serve --no-ingest).
func publishSessionUpdated(id int64) {
	if b := wsBus.Load(); b != nil {
		b.Publish(ingest.Notification{Type: ingest.NoteSessionUpdated, SessionID: id})
	}
}

// publishPlanUpdated notifies WS subscribers that a workspace task's plan
// changed (plan/ content hash or lifecycle state) so the Plans page refetches
// without waiting for the next rescan tick. A no-op when the bus is not
// attached (e.g. serve --no-ingest).
func publishPlanUpdated(taskID int64) {
	if b := wsBus.Load(); b != nil {
		b.Publish(ingest.Notification{Type: ingest.NotePlanUpdated, TaskID: taskID})
	}
}

const (
	wsSubscriberBuffer = 256
	wsWriteTimeout     = 5 * time.Second
)

// wsEnvelope is the wire shape of one WSMessage (types.ts).
type wsEnvelope struct {
	Type    string `json:"type"`
	Payload any    `json:"payload"`
}

// wsEventPayload is the event_appended payload: the Event DTO plus its
// session id, so list views can attribute live events to a session card
// (contract change accepted at step 10 — see web/CONTRACT-REQUESTS.md).
type wsEventPayload struct {
	SessionID int64     `json:"sessionId"`
	Event     *eventDTO `json:"event"`
}

// wsTaskDeletedPayload is the task_deleted payload: ids only. A deleted board
// row cannot be hydrated back into a boardTaskDTO, so this frame is the one
// board message that carries no data — clients drop the card by taskId.
type wsTaskDeletedPayload struct {
	TaskID    int64 `json:"taskId"`
	ProjectID int64 `json:"projectId"`
}

// wsLinkCommandPayload is the link_command payload (docs/mods-link-protocol.md
// "Commands"): one control-command transition.
type wsLinkCommandPayload struct {
	SessionID int64  `json:"sessionId"`
	CommandID int64  `json:"commandId"`
	Kind      string `json:"kind"`  // stop | prompt
	State     string `json:"state"` // queued | delivered | done | failed | expired
	Message   string `json:"message,omitempty"`
}

// wsSwarmMessagePayload is the swarm_message payload (docs/mods-link-protocol.md
// "Swarm"): a thin hint — the client refetches GET /api/swarm/messages.
type wsSwarmMessagePayload struct {
	SessionID int64 `json:"sessionId"`
	ProjectID int64 `json:"projectId"`
}

// wsSwarmClaimPayload is the swarm_claim payload: the project whose live
// claims changed; the client refetches GET /api/swarm/claims.
type wsSwarmClaimPayload struct {
	ProjectID int64 `json:"projectId"`
}

// GET /api/ws — upgrades to WebSocket and streams WSMessage JSON text frames.
func (h *Handler) ws(w http.ResponseWriter, r *http.Request) {
	b := wsBus.Load()
	if b == nil {
		http.Error(w, `{"error":"live updates unavailable (ingest pipeline not running)"}`,
			http.StatusServiceUnavailable)
		return
	}
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		// Origin is enforced by requireLocalOrigin at the route (origin.go):
		// the daemon's own origin or an opted-in one, and no Origin at all for
		// non-browser clients. The library's own Host-derived check is opened so
		// it cannot re-derive a different policy (the vite dev proxy forwards the
		// dev origin, which `make dev` opts in via SWARMERY_TRUSTED_ORIGINS).
		OriginPatterns: []string{"*"},
		// The dashboard offers swarmery.v1 plus its session entry
		// (requireLocalOrigin checked the session); select exactly
		// swarmery.v1, never the entry that carries the token.
		Subprotocols: wsAcceptProtocols,
	})
	if err != nil {
		log.Printf("warn: ws: accept: %v", err)
		return
	}
	defer c.Close(websocket.StatusInternalError, "server error")

	// The client never sends application messages; CloseRead pumps the read
	// side and cancels ctx when the peer disconnects.
	ctx := c.CloseRead(r.Context())

	ch, cancel := b.Subscribe(wsSubscriberBuffer)
	defer cancel()

	for {
		select {
		case <-ctx.Done():
			c.Close(websocket.StatusNormalClosure, "")
			return
		case n, ok := <-ch:
			if !ok {
				// Bus disconnected us as a laggard (buffer overflow) — end the
				// socket; the client's reconnect logic refetches full state.
				c.Close(websocket.StatusGoingAway, "resync")
				return
			}
			frame, err := h.buildWSMessage(n)
			if err != nil {
				log.Printf("warn: ws: build %s: %v", n.Type, err)
				continue
			}
			if frame == nil {
				continue // referenced row vanished — skip
			}
			writeCtx, cancelWrite := context.WithTimeout(ctx, wsWriteTimeout)
			err = c.Write(writeCtx, websocket.MessageText, frame)
			cancelWrite()
			if err != nil {
				return // peer gone or too slow
			}
		}
	}
}

// buildWSMessage hydrates a bus notification into a WSMessage frame using the
// same DTOs the REST endpoints serve. Returns (nil, nil) if the row is gone.
func (h *Handler) buildWSMessage(n ingest.Notification) ([]byte, error) {
	var payload any
	switch n.Type {
	case ingest.NoteSessionStarted, ingest.NoteSessionUpdated:
		s, err := h.sessionByID(n.SessionID)
		if err != nil {
			return nil, err
		}
		if s == nil {
			return nil, nil
		}
		payload = s
	case ingest.NoteEventAppended:
		e, err := h.eventByID(n.EventID)
		if err != nil {
			return nil, err
		}
		if e == nil {
			return nil, nil
		}
		payload = wsEventPayload{SessionID: n.SessionID, Event: e}
	case ingest.NotePermissionRequested, ingest.NotePermissionResolved:
		// phase 2 — approvals: payload is the full PermissionRequest DTO
		// (frozen at gate 2.2; see docs/ws-protocol.md).
		p, err := h.permissionRequestByID(n.RequestID)
		if err != nil {
			return nil, err
		}
		if p == nil {
			return nil, nil
		}
		payload = p
	case ingest.NoteTaskUpdated:
		// fusion phase 1 — task board: payload is the full board-task DTO,
		// hydrated from the DB so the shape lives in one place (tasks.go).
		bt, err := h.boardTaskByID(n.TaskID)
		if err != nil {
			return nil, err
		}
		if bt == nil {
			return nil, nil
		}
		payload = bt
	case ingest.NoteTaskDeleted:
		// board task delete: the row is gone, so there is nothing to hydrate —
		// the frame is a thin {taskId, projectId} hint and the client drops the
		// card by id (see docs/ws-protocol.md).
		payload = wsTaskDeletedPayload{TaskID: n.TaskID, ProjectID: n.ProjectID}
	case ingest.NotePlanUpdated:
		// plans-page-lifecycle phase 1: intentionally thin {taskId, projectId}
		// hint — the client refetches the epic list, same pattern the Plans
		// page already uses for task_updated (see docs/ws-protocol.md).
		p, err := h.planUpdatedPayload(n.TaskID)
		if err != nil {
			return nil, err
		}
		if p == nil {
			return nil, nil
		}
		payload = p
	case ingest.NotePhaseSurprise:
		// learning loop phase 13: the attention frame — a finished phase run whose
		// surprise score crossed SWARMERY_SURPRISE_NOTIFY. Hydrated from the stored
		// score so the notch can say what surprised us without a second request.
		p, err := h.phaseSurprisePayload(n.PhaseID)
		if err != nil {
			return nil, err
		}
		if p == nil {
			return nil, nil
		}
		payload = p
	case ingest.NoteLinkCommand:
		// mods-swarmery-link phase 4: a control command's transition. Carried on
		// the notification itself (no re-read), so a fast queued → delivered →
		// done sequence reaches the client as three frames, in order.
		payload = wsLinkCommandPayload{
			SessionID: n.SessionID,
			CommandID: n.CommandID,
			Kind:      n.Kind,
			State:     n.State,
			Message:   n.Message,
		}
	case ingest.NoteTurnSurprise:
		// mods-swarmery-link phase 10: a turn's forecast-vs-actual score landed
		// (link_forecast.go). Hydrated from turn_forecasts; skipped if gone.
		p, err := h.turnSurprisePayload(n.TurnForecastID)
		if err != nil {
			return nil, err
		}
		if p == nil {
			return nil, nil
		}
		payload = p
	case ingest.NoteSwarmMessage:
		// mods-swarmery-link phase 6: a swarm message was stored or its delivery
		// changed. Ids only, carried on the notification (no re-read).
		payload = wsSwarmMessagePayload{SessionID: n.SessionID, ProjectID: n.ProjectID}
	case ingest.NoteSwarmClaim:
		// mods-swarmery-link phase 6: a project's live file claims changed.
		payload = wsSwarmClaimPayload{ProjectID: n.ProjectID}
	default:
		return nil, errors.New("unknown notification type " + n.Type)
	}
	return json.Marshal(wsEnvelope{Type: n.Type, Payload: payload})
}

func (h *Handler) sessionByID(id int64) (*sessionDTO, error) {
	var s sessionDTO
	err := scanSession(h.DB.QueryRow(sessionSelect+` WHERE s.id = ?`, id).Scan, &s)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	setResumeState(&s)
	return &s, nil
}

func (h *Handler) eventByID(id int64) (*eventDTO, error) {
	var e eventDTO
	var payload sql.NullString
	err := h.DB.QueryRow(`
		SELECT id, turn_id, ts, type, tool_name, parent_event_id, status, duration_ms, payload
		FROM events WHERE id = ?`, id).Scan(
		&e.ID, &e.TurnID, &e.TS, &e.Type, &e.ToolName,
		&e.ParentEventID, &e.Status, &e.DurationMs, &payload)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if payload.Valid {
		e.Payload = json.RawMessage(payload.String)
	}
	return &e, nil
}
