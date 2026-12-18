# Phase 16 — Redaction coverage, executor deny gaps, dompurify (M3, M4, M5)
Status: Done
**Covers:** SC-25
**Repo:** `/Volumes/Work/swarmery` · **Branch:** `fix/redaction-deny-gaps` (from `main`) · **Depends on:** — · **Estimate:** 4–6h
**Verify:** normal
**Review:** on

## In plain words

Three smaller gaps remain after the re-audit. First, the filter that hides passwords and tokens before they are saved misses some common forms: a password written as a named setting, a "Basic" login header, and some newer token formats. It also hides some harmless numbers it should leave alone. Second, events sent by the Claude Code add-on are saved without that filter at all. Third, the list of commands background agents are forbidden to run has holes: some ways of pushing code, and reading the file that holds the dashboard's secret. This phase fills all three. It also updates a web library used to draw diagrams, which has a newly published critical security advisory.

## Goal

Close re-audit **M3**, **M4** and **M5** (`../reaudit.md`), and the `npm audit --omit=dev` critical advisory for `dompurify <=3.4.16` (pulled in through mermaid).

## Files to Modify

- **M3: `tools/swarmery/internal/redact/`** (`payload.go`, `redact.go`, rules, tests):
  - Key-cued masking: when a JSON object key matches the secret-key pattern (case-insensitive `password|passwd|secret|token|api[_-]?key|access[_-]?key|private[_-]?key|client[_-]?secret|auth`), mask its **string** value, at any depth (`{"password":"hunter2"}`, `{"env":{"API_KEY":"abc"}}`). Numbers, booleans and arrays of numbers are not masked, so a `tokens` count stays visible.
  - New rules: `Authorization: Basic <b64>`; `--password <v>` / `--password=<v>` / `-p<v>` in a command line (only the `--password` forms, because `-p` is ambiguous); `sk-proj-…`, `sk-…` (OpenAI-shaped, length ≥ 20); `sk_live_…` / `rk_live_…` (Stripe-shaped).
  - Over-redaction: integer counts such as `tokens: 1234` and `input_tokens: 123` must not be masked by `generic_key_value` (`redact.go:53`). Add a golden test.
  - Keep D6: Write/Edit/MultiEdit content and diffs still get only the literal token shapes. Key-cued masking applies to JSON payload keys, not to source text inside a `content` string.
  - Bump `RulesVersion`, so the background rescrub re-runs over stored rows.
- **M4: `tools/swarmery/internal/link/events.go`** (`:379-382`, the `link_events` insert): mask the payload with `redact.Payload` before storing it, and add `link_events` to the rescrub table list (`internal/redact/rescrub.go`). Test both.
- **M5: `tools/swarmery/internal/claudeflags/tools.go`** (`DaemonDenyRules`, `remoteWriteDeny`, `AgentDenyRules`):
  - add `Bash(git * push*)` (catches `git -C <dir> push` and `git -c k=v push`);
  - add `Read(~/.swarmery/**)` and the absolute-home form the CLI needs (check the permissions docs for the `~` form; add both if unsure, and test the built argv);
  - add `Bash(command swarmery*)`, plus `Bash(*/curl *127.0.0.1:<port>*)` and `Bash(*/curl *localhost:<port>*)` (curl by path);
  - add `[::1]` as a third daemon host;
  - first confirm by grep that no executor prompt or flow needs an agent to `git push` (the daemon lands work itself, `internal/repoprovider`), and paste the grep output in the report;
  - document in the package comment that executors are trusted as the user and these rules are a speed bump, not a boundary. Phase 14 is what removes token-less API access.
- **dompurify:** `tools/swarmery/web/package.json` and the lockfile. Raise the resolved dompurify above 3.4.16, by a mermaid upgrade if one pins a fixed version, otherwise by an npm `overrides` entry. `npm audit --omit=dev` must report 0 critical and 0 high. The mermaid render tests stay green.

## Copy-paste Agent Prompt

```
Widen secret redaction (key-cued values, Basic auth, sk-/sk_live_ shapes, no masking of token counts), redact swarmery-link event payloads, close executor deny-list gaps, and clear the dompurify critical advisory. Repo: your isolated worktree of /Volumes/Work/swarmery, branch fix/redaction-deny-gaps, created from origin/main. Public repo: PR text describes "broader secret redaction and tighter agent deny rules", with no exploit recipe; never reference SECURITY-AUDIT-2026-10-22.md.

Read first: tools/swarmery/internal/redact/{redact.go,payload.go,rescrub.go} and their tests; tools/swarmery/internal/link/events.go; tools/swarmery/internal/claudeflags/tools.go and permission_site_test.go; tools/swarmery/web/package.json; the "Files to Modify" section of the phase doc you were given (pasted below the prompt).

Tasks:
1. Tests FIRST (internal/redact): each of {"password":"hunter2"}, {"env":{"API_KEY":"abc123def"}}, `mysql --password hunter2`, `--password=hunter2`, `Authorization: Basic dXNlcjpwYXNz`, an sk-proj- key, an sk- key (≥20 chars), an sk_live_ key: the secret is absent after Payload/String redaction. And `tokens: 1234` / {"input_tokens":1234} stay unchanged. And a Write tool's `content` holding `token = load()` is unchanged (D6). Build fake secrets at runtime (string concatenation) so the gitleaks scan never sees a literal. Paste the FAILING output.
2. Implement the rules plus key-cued masking; bump RulesVersion. Tests pass, including all existing redact/ingest/approvals tests.
3. M4: tests that a link event carrying a fake token is stored masked, and that rescrub covers link_events. Implement.
4. M5: grep for any prompt or flow that asks an agent to push (`grep -rn "git push" tools/swarmery/internal --include=*.go | grep -v _test`) and paste the output. Add the deny rules with argv tests in claudeflags (assert the exact built list) and a comment stating the trust model.
5. dompurify: upgrade so the resolved version is > 3.4.16; `npm --prefix tools/swarmery/web audit --omit=dev` reports no critical/high; `npm test` and `npm run build` are green. Never run npx prettier (biome is the formatter).

Do NOT: change D6's literal-only rule for code content; mask numbers; add Go dependencies; touch :7777 or ~/.swarmery.

Verify (each is one command, from your worktree root):
- gofmt -l tools/swarmery/internal tools/swarmery/cmd   (prints nothing)
- go -C tools/swarmery test ./internal/redact/... ./internal/link/... ./internal/claudeflags/... ./internal/ingest/... ./internal/approvals/... -timeout 30m
- make -C tools/swarmery test
- npm --prefix tools/swarmery/web audit --omit=dev
- npm --prefix tools/swarmery/web test
- npm --prefix tools/swarmery/web run build
- bash scripts/scan-flavor.sh

Commit on fix/redaction-deny-gaps (explicit paths only, conventional commit, Co-authored-by trailer). Do not push.

Report back: failing-then-passing test output, the push grep output, files changed, the commit hash, npm audit output, and list anything you could not confirm under Unverified:.
```

## Dependencies

None. This phase branches from `main` and touches no file that phases 11, 14 or 15 change. `claudeflags/tools.go` is only read by phase 11's verify deny list.

## Acceptance Criteria

- [x] the redaction tests (key-cued, Basic, `--password`, sk-/sk-proj-/sk_live_, counts untouched, D6 content untouched) failed before the change and pass now; `RulesVersion` bumped: `go -C /Volumes/Work/swarmery/tools/swarmery test ./internal/redact/... ./internal/ingest/... ./internal/approvals/...` exits 0
- [x] link event payloads are stored masked and `link_events` is a rescrub target (tests)
- [x] the executor deny list carries `Bash(git * push*)`, `Read(~/.swarmery/**)`, `Bash(command swarmery*)`, curl-by-path and `[::1]` rules (argv test), with the push grep pasted in the report — **deviation accepted:** `Bash(git -* push*)` beside `Bash(git push*)` instead of `Bash(git * push*)`, which would also refuse `git commit -m "… push …"`. The Read denies name `~/.swarmery/{link-token,credentials/**,secrets/**,swarmery.db*}` plus the Claude credential files, instead of `~/.swarmery/**`, which would lock executors out of their own worktrees under `~/.swarmery/worktrees`. Push grep: every push runs in the daemon process (`repoprovider`, `improve/apply.go`).
- [x] `npm --prefix /Volumes/Work/swarmery/tools/swarmery/web audit --omit=dev` reports 0 critical / 0 high, and web `test` + `run build` exit 0 — `found 0 vulnerabilities`; web 1242/1242, build ok
- [x] `make -C /Volumes/Work/swarmery/tools/swarmery test` exits 0 and scan-flavor is clean — `go test ./...` all ok on the branch rebased on #653; scan-flavor clean
- [x] [LAND] phase PR merged into main
- [x] [MANUAL] after deploy, the rescrub on the live daemon reaches `done` for the new `RulesVersion`, including `link_events`

## Notes

The deny rules guard the commands a model writes. They are not a network or file-system boundary (they do not match `sh -c`, python or node). The real fix for token-less API access is phase 14.

## Forecast

```yaml
kind: prior
written_at: 2026-10-23T09:00:00Z
areas: [tools/swarmery/internal/redact, tools/swarmery/internal/link, tools/swarmery/internal/claudeflags, tools/swarmery/web]
files: [tools/swarmery/internal/redact/payload.go, tools/swarmery/internal/redact/redact.go, tools/swarmery/internal/link/events.go, tools/swarmery/internal/claudeflags/tools.go, tools/swarmery/web/package.json]
size_band: M
duration_band: 90m-4h
outcome: done
risks: ["key-cued masking hits an ordinary 'token' field the UI needs", "a mermaid upgrade changes rendering", "Read(~/...) rule form not honoured by the CLI"]
confidence: 0.65
```

## Completion Report

**What shipped** (branch `fix/redaction-deny-gaps`, **PR #658**, stacked on #653):
- **M3, redaction** (`internal/redact`):
  - key-cued masking matches whole words (`keycue.go`): password, secret and passphrase anywhere in a key; token, auth, credential, cookie, pass, a `pwd` that follows another word, and `<api|access|private|session|signing|encryption|master|client>_key` as the last word;
  - plurals mask only non-numeric strings, and string arrays are masked element by element;
  - new storage rules: `openai_key`, `stripe_key`, `auth_header` (Basic or Token) and `cli_secret` (`--password`, plus non-numeric `--token`, `--api-key` and `--secret` values);
  - a storage-only `generic_key_value` keeps purely numeric values;
  - D6 is kept, and the response layer and guard-pack parity sets keep their 11 classes;
  - `RulesVersion` is now 2.
- **M4, link storage:**
  - `link_events.payload` masked, both at ingest and by the rescrub;
  - `link_messages.body` and `reason` masked in `RecordMessage` and added to the rescrub. Send/receive pairing still works because both sides hash the masked body;
  - drift payloads masked;
  - `link_commands.payload` deliberately left verbatim (the mod must deliver the operator's text), as documented in `mods-link-protocol.md`.
- **M5, deny list** (`internal/claudeflags`):
  - `[::1]` as a daemon host, and curl/wget/http by path;
  - `command swarmery` and `swarmery link`;
  - Read denies for the link token, credentials, secrets, the DB and the Claude credential files;
  - `git -* push*`;
  - the package comment states the speed-bump model.
- **dompurify** 3.4.17, as a 3-line lockfile diff; integrity checked against the registry by the auditor.

**Commits:** ced4b420, 8385d279, 44e69ed4, 35ce0916 (round 0) and cec6c6ff, 40c12b9d, e895270e (fix round 1). They were rebased onto `fix/main-ci-red` before the push.

**Verification:**
- `go test ./...`: all ok;
- web 125/125 files, 1242 tests;
- `make build` ok;
- `npm audit --omit=dev`: `found 0 vulnerabilities`;
- scan-flavor clean; check-coverage 111/0; plugin versions consistent.

**Review:**
- Round 0: the code review FAILed on one P1 (swarm message bodies stored unmasked); the security audit PASSed with P2 gaps.
- Fix round 1 closed the P1 and the cheap P2s. The re-review PASSed.

**Deviations:** the push and read-deny shapes listed in the criteria; `link_commands.payload` kept raw.

**Follow-ups:**
- `settleMessage` writes the mod's ack text unmasked into `link_messages.reason`;
- string fields of objects nested under a secret key are not key-masked;
- a `~/.claude.<key>` account dir is not covered by the read deny;
- the response-layer and guard-pack rules lag behind the storage rules.

**Blocked calls:** none.

**Delegation cost:**

| agent | wall-clock |
|---|---|
| implementation-agent (two rounds) | ~93 min |
| code-reviewer | ~4 min |
| security-auditor | ~6 min |
| re-review | ~2 min |

**What would have made this cheaper:** the phase doc's deny-rule wording should have been checked against real executor paths before dispatch (`~/.swarmery/worktrees`, a commit message containing "push").

### Land + post-deploy check 2026-10-25
- PR #658 merged 2026-10-23T17:42Z. Rescrub at RulesVersion 2 is `done` for every table including `link_events` (last_rowid 30293). Count on a DB copy is 0. `npm audit --omit=dev` → 0 vulnerabilities.
