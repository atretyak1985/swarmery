# Spec — the triage run a click starts is the run the click promises

**Task:** 2026-10-07-triage-run-cap · **Follows:** 2026-10-06-inbox-triage-agent (phases 1–9 closed) · **Operator decision (2026-10-07):** the Inbox banner starts exactly what the Inbox shows; Health → Friction gets its own trigger for friction groups and agents.

## Why

The first live run showed the gap. The Inbox banner reads "N can be handled by an agent · run triage", but the web sends `POST /api/triage/runs` with no `cap` and no `kinds` (`web/src/api/triage.ts:237-246`). The engine then takes `triage.DefaultCap` = 50 items across ALL kinds in `kindOrder` (`internal/triage/service.go:18-22`, `:116-119`, `:183-191`; `internal/triage/policy.go:45`). With 221 queued sessions one click would have handled 50 of them and nothing on Health; the full run had to be started from the CLI with `--cap 1000`. SC-16 of the parent plan ("one click starts a run over exactly the items that view shows") was ticked on tests that never asserted the request body.

Friction groups and failing agents have no trigger of their own: they were judged only because a bare CLI run visits every kind. The nightly routine stays classifier-only (decision D3 of the parent plan, not reopened).

## What

- The banner's click sends the Inbox kinds (`classifier`, `advisor`, `lesson`, `retire` — `AGENT_KINDS`, `web/src/pages/inbox/inboxModel.ts:304`) and `cap` = the number the banner shows. The engine's `DefaultCap` for a request without a cap and the `MaxCap` clamp stay as they are.
- Health → Friction gets a `run triage` control that starts a run over `friction` and `agent` only, shows its progress and result in place, and refreshes the tab when it ends.
- The guides say what each control starts.

## Acceptance criteria

- [ ] **SC-1** — A click on the Inbox banner sends `POST /api/triage/runs` with `kinds` equal to the four Inbox kinds and `cap` equal to the count the banner shows; the run it starts judges no friction group and no agent.
- [ ] **SC-2** — A start request without a cap still gets `DefaultCap` items, and a cap above `MaxCap` is clamped to `MaxCap` — unchanged, and asserted at the API boundary (request body → `StartReq`).
- [ ] **SC-3** — The Health Friction tab offers `run triage`; its click starts a run with `kinds` `friction` and `agent` and a cap that bounds what those two sources can offer; while the run is active the control shows progress and is not offered again; when it ends the tab's states and count come from fresh server data.
- [ ] **SC-4** — The Inbox and Health guides name what each control starts and that a run visits at most `MaxCap` items.
- [ ] **SC-5** — `make test` (coverage ≥ 70 %), `npm run build`, `npm run lint` and `npm test` in `tools/swarmery/web` are green on each phase branch.
