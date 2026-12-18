# Phase 4 — Quality gate: full-loop E2E smoke + repo gates

- **Repo:** `/Volumes/Work/swarmery` (everything the branch touched)
- **Branch:** `feat/plans-lifecycle`
- **Depends on:** Phases 1, 2, 3
- **Estimate:** 0.5 d · confidence HIGH

## Objective

Prove the whole loop end-to-end on a real daemon before merge: file tick → fsnotify → WS → UI progress; lifecycle round-trip from both UI and CLI converging on the same filesystem state; and every repo gate green (Go tests + coverage floor, tsc build, shellcheck, neutrality, manifest JSON). Produce the verification artifact in `reports/`.

## Design

### 1. Automated repo gates (all must pass)

Run from the repo root unless noted:

```bash
cd tools/swarmery && make test                      # go vet + go test ./... — green
cd tools/swarmery && make build                     # single-binary build works
cd tools/swarmery/web && npm run build              # tsc --noEmit + vite bundle — green
find plugins scripts -name '*.sh' -exec bash -n {} \;
find plugins scripts -name '*.sh' -print0 | xargs -0 shellcheck -S error   # clean
bash scripts/scan-flavor.sh                         # ✓ clean
bash scripts/tests/protect-sensitive-files.test.sh  # hook behavioral tests — green
node -e "JSON.parse(require('fs').readFileSync('plugins/core/.claude-plugin/plugin.json'))"
node -e "JSON.parse(require('fs').readFileSync('.claude-plugin/marketplace.json'))"
```

Coverage: `swarmery-ci.yml` gates Go coverage at 70 % (excluding `cmd/swarmery`, `web`, `internal/docsfs`). Check locally before pushing:

```bash
cd tools/swarmery && go test ./... -coverprofile=/tmp/cover.out \
  && go tool cover -func=/tmp/cover.out | tail -1
```

If the new `epic_lifecycle.go` / watcher code drags the total under 70 %, add unit tests there (not elsewhere) until the floor holds.

### 2. E2E smoke against a throwaway daemon (scripted, curl-only)

Run a built daemon against a temp workspace + temp DB on a spare port, then walk the loop. Sketch (adapt flags to the actual CLI — `./swarmery serve --help` is authoritative; the workspace root comes from `AGENT_WORKSPACE_ROOT`):

```bash
cd tools/swarmery && make build
TMPWS=$(mktemp -d); TMPDB=$(mktemp -d)/smoke.db; PORT=7799
mkdir -p "$TMPWS/smoke/workspace/working/2026/07/26/demo-plan/plan" \
         "$TMPWS/smoke/workspace/archive"
cat > "$TMPWS/smoke/workspace/working/2026/07/26/demo-plan/README.md" <<'EOF'
# demo plan
- **ID**: 2026-07-26-demo-plan
- **Статус**: active
- **Старт**: 2026-07-26 · **Завершено**: —
EOF
cat > "$TMPWS/smoke/workspace/working/2026/07/26/demo-plan/plan/README.md" <<'EOF'
# demo — plan
| # | Phase | Doc | Depends on |
|---|-------|-----|------------|
| 1 | One | `phase-1-one.md` | — |
EOF
printf '# Phase 1 — One\n- [ ] criterion A\n- [ ] criterion B\n' \
  > "$TMPWS/smoke/workspace/working/2026/07/26/demo-plan/plan/phase-1-one.md"
AGENT_WORKSPACE_ROOT="$TMPWS" ./swarmery serve --port "$PORT" --db "$TMPDB" &   # adapt flags
```

Checks (each is a numbered PASS/FAIL line in the artifact):

1. `GET :7799/api/epics` lists `demo-plan` with `status:"active"`, 1 phase, rollup `0/2`.
2. Flip a checkbox **in the file** (`sed -i '' 's/- \[ \] criterion A/- [x] criterion A/' …/phase-1-one.md`); within ≤ 3 s `GET /api/epics` shows `1/2` (fsnotify path, no 60 s wait).
3. Flip via API (`PATCH /api/epics/{id}/docs?path=phase-1-one.md` `{line,done}`) → `2/2` and derived `status:"done"`.
4. `POST /api/epics/{id}/lifecycle {"action":"pause"}` → 200; README status line reads `paused`, and `GET /api/epics` reports `status:"paused"` even though the rollup is full — README beats rollup per the Phase 1 `planStatus` precedence (zone > README > rollup).
5. `{"action":"archive"}` → task dir physically under `archive/2026/07/26/demo-plan`, `GET /api/epics` status `archived`.
6. `{"action":"restore"}` → back under `working/`, status recomputed.
7. CLI parity: `AGENT_WORKSPACE_ROOT="$TMPWS" AGENT_PROJECT=smoke bash plugins/core/bin/agent-work.sh pause 2026-07-26-demo-plan` produces the same README edit the API produced.
8. WS: `websocat ws://localhost:7799/api/ws` (or a 10-line Node script with the `ws` package if websocat is absent) receives a `plan_updated` frame when step 2's file flip lands.

Kill the daemon, remove `$TMPWS`/`$TMPDB`.

### 3. Live UI verification (manual, on the real daemon)

After `make install` (user-approved deploy step — ask before swapping the launchd binary): on `http://localhost:7777/p/-Volumes-Work-swarmery/plans` verify the Phase 2 acceptance list once against real plans (row click, chips, tabs, lifecycle buttons, live tick).

### 4. Artifact

Write `reports/verification.md` in the task dir (`/Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/26/plans-page-lifecycle/reports/`): PASS/FAIL per gate + smoke check, coverage number, deviations. Verdict block: PASS / PARTIAL / FAIL.

## Copy-paste agent prompt

```
Repo: /Volumes/Work/swarmery (branch feat/plans-lifecycle — Phases 1-3 complete). You are the verification gate; you fix nothing except test-coverage shortfalls in code the branch added.

Read first:
1. The three phase docs in /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/07/26/plans-page-lifecycle/plan/ (their acceptance criteria are your checklist)
2. .github/workflows/swarmery-ci.yml (coverage gate) and .github/workflows/ci.yml (marketplace gates)
3. tools/swarmery/cmd/swarmery — `./swarmery serve --help` output for real flag names before writing the smoke script

Tasks:
1. Run every automated gate from the design §1; record outputs.
2. Script and run the E2E smoke from design §2 (adapt serve flags; keep the numbered checks). Use a spare port; clean up temp dirs and kill the daemon in a trap.
3. If coverage < 70%, add unit tests ONLY in the new phase-1 code paths until the floor holds; re-run.
4. Write reports/verification.md in the task dir with PASS/FAIL per check, the coverage %, and a final PASS/PARTIAL/FAIL verdict.
5. Do NOT run make install or touch the launchd daemon — that is the user's call; note it as a pending manual step in the report.

Report back: the verdict block, coverage number, any FAIL with its evidence. Then flip the acceptance-criteria checkboxes below to [x] in THIS phase doc for every criterion that passed.
```

## Acceptance criteria

- [x] All automated gates green: `make test`, `make build`, web `npm run build`, `bash -n` + `shellcheck -S error`, `scan-flavor.sh` ✓, hook behavioral tests, both JSON manifests parse
- [x] Go coverage ≥ 70 % under the CI exclusion rules, evidenced by `go tool cover -func` output <!-- gated total 78.8% -->
- [x] E2E smoke checks 1–8 all PASS, including: file-flip visible in `/api/epics` within ≤ 3 s, `plan_updated` WS frame observed, lifecycle round-trip moves the dir both ways, CLI `pause` matches API `pause` byte-for-byte on the README status line <!-- fsnotify latency 0.58 s; 5 plan_updated frames; restore on a full rollup derives "done" per planStatus precedence -->
- [x] `reports/verification.md` exists in the task dir with per-check PASS/FAIL and a final verdict <!-- verdict: PASS -->

- [x] Manual UI pass on the deployed daemon confirmed by the user (post-`make install`; recorded as a checked box only after the user confirms) <!-- user delegated ("Доробляй", 2026-07-26); executed as a Playwright browser pass against the deployed :7777 daemon: live progress both legs (file edit + drawer tick, no reload), lifecycle badge round-trip (pause/resume, UI = disk), Archive confirm dialog, Activate visibility rules, tabs with counts, 0 console errors -->
