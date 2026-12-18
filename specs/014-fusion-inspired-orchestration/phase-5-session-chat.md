# Phase 5 — Session Chat + Steering UI

**Repo:** `/Volumes/Work/swarmery` (all work in `tools/swarmery/web/`)
**Branch:** `feat/session-chat-ui` (from fresh `main`)
**Depends on:** — (uses existing endpoints; parallel with Phases 3/4)
**Estimate:** 1 d

## Objective

Upgrade the SessionDetail Chat tab from "log viewer + fire-and-forget resume" to a real conversation surface: composer with optimistic send, streamed reply via the existing tail-ingest + WS, in-flight state with cancel, and honest affordances for the three session states (running / idle / completed). Fusion reference: `TaskChatTab` steering pattern (optimistic user message with future timestamp, reconciled on fetch).

## Design

Existing building blocks (no daemon changes in this phase):
- `POST /api/sessions/{id}/message` — headless `claude -r <uuid> -p` resume append; `POST /api/sessions/{id}/message/cancel` aborts.
- Ingest tails the transcript live → new turns arrive as `event_appended`/`session_updated` WS messages and via the turns fetch.
- Session `proc_state`/`status` distinguishes a live interactive session from idle/completed.

### Changes (`web/src/pages/SessionDetail/` chat tab component)

1. **Composer** at the bottom of the Chat tab: textarea, Cmd/Ctrl+Enter send, disabled states:
   - session `running` (live interactive session owned by a terminal) → composer disabled with hint “Session is live in a terminal — steering lands after it idles” (sending to a running interactive session is not supported by the resume mechanism).
   - resume in flight → composer swaps to “Claude is replying…” + Cancel button (`/message/cancel`).
2. **Optimistic send**: append a local user bubble immediately (`pending: true`, timestamp `now`); when the ingested user turn for the same text arrives from the store, replace the pending bubble (match on text + role within a 2-minute window — Fusion's reconcile-on-fetch approach; drop the pending flag rather than de-duping aggressively).
3. **Streaming feel**: while resume is in flight, render incoming assistant turns as they are ingested (they already arrive via WS) with an animated "typing" affordance on the last bubble until the resume process exits.
4. **Error surface**: resume endpoint 4xx/5xx → the pending bubble gains a red "failed — retry" affordance (click re-sends).
5. **Jump-to-latest**: auto-follow scroll when within 48px of bottom (Fusion threshold), "↓ Latest" pill otherwise.

No new endpoints, no WS message types. If the chat components are currently inline in `SessionDetail.tsx`, extract `ChatTab.tsx` + `Composer.tsx` under `web/src/pages/SessionDetail/` (follow the existing detail-subcomponent layout).

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery, branch feat/session-chat-ui off fresh main. Work only inside tools/swarmery/web/.

Read first:
- web/src/pages/SessionDetail* (current chat/timeline rendering; find how turns render and how the message POST is called today — grep "message" under web/src).
- The WS hook handling event_appended/session_updated.
- Phase doc phase-5-session-chat.md in …/2026/07/24/fusion-inspired-orchestration/plan/ — the five numbered behaviors are the spec.

Tasks:
1. Extract/organize ChatTab + Composer components; implement behaviors 1–5 exactly (disabled-when-running hint, optimistic pending bubble with reconcile, in-flight + Cancel, failed-retry, follow-scroll with 48px threshold).
2. Keep all styling in the existing Tailwind idiom of SessionDetail; no new deps.
3. Update mocks so demo mode shows a conversation incl. a pending and a failed bubble.
4. Verify: cd tools/swarmery/web && npm run build green. Manual smoke against the live daemon: open an idle session, send a message, watch the reply stream in, cancel one in-flight send.

Report back: components created/changed, reconcile approach details, build + smoke results.
```

## Acceptance criteria

- [ ] Idle/completed session: send → user bubble appears instantly (pending), assistant reply streams in without refresh; pending bubble reconciles (no duplicate user bubble after ingest).
- [ ] Running session: composer disabled with the explanatory hint.
- [ ] In-flight: composer replaced by progress + working Cancel (session returns to idle, no reply appended after cancel).
- [ ] Failed send shows retry affordance; retry works.
- [ ] Auto-follow scroll + "Latest" pill behave per spec; `npm run build` green.
