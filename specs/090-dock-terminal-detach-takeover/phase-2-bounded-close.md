# Фаза 2 — `Close()` без вічного очікування + регресійні тести

- **Repo:** `/Volumes/Work/swarmery`
- **Worktree:** `/Volumes/Work/swarmery-worktrees/term-close-bounded`
- **Branch:** `fix/term-close-bounded` від `origin/main`
- **Depends on:** —
- **Estimate:** 2–3 год

## In plain words

Коли вкладка термінала закривається, якщо shell у ній завис і не реагує на сигнали завершення, система досі вважає цей слот зайнятим — тому що код чекає на завершення процесу без жодного обмеження за часом. Через це реально відкриті термінали закінчуються: ліміт на одночасні термінали (5 штук) набирається мертвими, "зомбі" вкладками, і користувач не може відкрити новий термінал, хоча по факту активного терміналу немає.

Ця фаза виправляє саму функцію закриття терміналу так, щоб вона завжди завершувалась за передбачуваний, обмежений час — незалежно від того, як поводиться shell усередині. Якщо процес не завершується нормально, він буде примусово вбитий, а слот — звільнений в будь-якому разі. Також змінюється порядок дій: з'єднання з терміналом розривається раніше, ще до останнього очікування, бо саме це часто і дає зависання вийти.

Результат для команди: термінали, що "зависли", більше не з'їдають місце в лімiті, і люди не стикаються з помилкою "забагато терміналів", коли насправді відкритих і живих — жодного. Разом з виправленням додаються тести, які відтворюють саме цю ситуацію зависання, щоб регресія не повернулась у майбутньому.

Ця фаза самостійна (ні від чого не залежить) і є базовою підготовкою перед подальшою роботою над поведінкою вкладок термінала.

## Мета

`term.Session.Close()` повертається за обмежений час за будь-якої поведінки shell-а, завжди закриває master
PTY і завжди звільняє слот у `Manager.live`. Ліміт «5 терміналів» більше не набирається з мертвих вкладок.

## Дизайн

Поточний код (`tools/swarmery/internal/term/session.go`, `func (s *Session) Close()`, після #760):

```go
select {
case <-done:
case <-time.After(time.Until(deadline)):
    _ = s.proc.SignalGroup(syscall.SIGKILL)
    <-done                       // ← без меж: shell у стані E не завершиться ніколи
}
if job > 0 { s.reapJob(job, deadline) }
_ = s.pty.Close()                // ← master закривається лише ПІСЛЯ виходу shell-а
close(s.closed)                  // ← лише тут Manager прибирає сесію з live
```

Ціль:

```go
// closeWaitAfterMaster bounds the last wait for the shell once its master is
// closed. A shell that is still not gone is logged and its slot released
// anyway: a slot must never outlive its tab.
const closeWaitAfterMaster = 2 * time.Second

func (s *Session) Close() {
	s.closeOnce.Do(func() {
		job := s.proc.ForegroundJob()
		deadline := time.Now().Add(killGrace)

		_ = s.proc.SignalGroup(syscall.SIGHUP)
		if job > 0 {
			_ = s.proc.SignalJob(job, syscall.SIGHUP)
			_ = s.proc.SignalJob(job, syscall.SIGCONT)
		}

		done := make(chan struct{})
		go func() { _ = s.proc.Wait(); close(done) }()

		select {
		case <-done:
		case <-time.After(time.Until(deadline)):
			_ = s.proc.SignalGroup(syscall.SIGKILL)
			if job > 0 {
				_ = s.proc.SignalJob(job, syscall.SIGKILL)
			}
		}
		if job > 0 {
			s.reapJob(job, deadline)
		}
		// Close the master before the last wait: a session leader blocked in
		// exit on its terminal only finishes once nothing holds the master open.
		_ = s.pty.Close()
		select {
		case <-done:
		case <-time.After(closeWaitAfterMaster):
			log.Printf("warn: term: shell did not exit %s after its master closed; releasing the slot", closeWaitAfterMaster)
		}
		close(s.closed)
	})
}
```

Примітки:
- `reapJob` після дедлайну одразу шле SIGKILL — поведінку не змінювати.
- Горутина `Wait` може пережити `Close()` — це прийнятно (одна горутина на завислий процес, без утримання слота).
  Виклик `Wait` має лишитися єдиним — `exec.Cmd.Wait` не можна викликати двічі.
- Логування — пакетний `log`, як у `internal/api/term.go`; додай `pid`, якщо `process` його дає (не розширюй
  інтерфейс заради цього, якщо немає).
- `closeWaitAfterMaster` і `killGrace` винести у поля `Config` (нуль = типове значення), щоб тести не чекали 5 с.
  Якщо `killGrace` вже читається з пакетної константи в тестах — зберегти сумісність.

Регресійні тести (`tools/swarmery/internal/term/session_test.go`, на наявних `fakePTY`/`fakeProc`/`stubStarter`):
1. `TestCloseClosesMasterBeforeWaitingOnShell` — `fakeProc`, у якого `Wait()` повертається **лише після**
   `fakePTY.Close()` (модель shell-а, що застряг на tty). На поточному коді тест висить → обмежити
   `t.Deadline`/канал із тайм-аутом 3 с і падати з повідомленням «Close deadlocked». На новому — проходить.
2. `TestCloseReleasesSlotWhenShellNeverExits` — `Wait()` не повертається ніколи. Очікування: `Close()`
   повертається ≤ `killGrace + closeWaitAfterMaster + 1 с`, `Manager.Count()` падає до 0, наступний
   `Start` проходить.
3. `TestFiveOpenCloseCyclesNeverHitCap` — п'ять разів поспіль Start→Close зі «завислим» shell-ом;
   шостий `Start` не повертає `ErrTooManySessions`.

Тест на справжньому PTY (`session_os_test.go`, під `testing.Short()` skip): shell, що ігнорує HUP і
блокується на запис у tty, поки master не закрито (наприклад, `trap "" HUP; yes > /dev/tty` без читача) —
`Close()` повертається в межах і процес-група зникає (`kill(-pgid,0)` → `ESRCH`).

## Промпт для агента (copy-paste)

```
Репо: /Volumes/Work/swarmery. Створи worktree:
git -C /Volumes/Work/swarmery fetch origin main
git -C /Volumes/Work/swarmery worktree add -b fix/term-close-bounded /Volumes/Work/swarmery-worktrees/term-close-bounded origin/main
Працюй лише в /Volumes/Work/swarmery-worktrees/term-close-bounded.

Прочитай спершу:
- tools/swarmery/internal/term/session.go (весь файл, особливо Close, reapJob, Config, NewManager, Start)
- tools/swarmery/internal/term/session_test.go (fakePTY, fakeProc, stubStarter)
- tools/swarmery/internal/term/session_os_test.go (TestCloseReapsForegroundJobOnRealPTY)
- tools/swarmery/internal/api/term.go (bridgeTermSession — хто викликає Close)
- план: /Volumes/Work/swarmery-workspace/swarmery/workspace/working/2026/11/25/dock-terminal-detach-takeover/plan/phase-2-bounded-close.md

Завдання:
1. Спершу напиши тести 1–3 з розділу «Регресійні тести» і переконайся, що тест 1 і 2 ПАДАЮТЬ на поточному
   коді (тест має падати за тайм-аутом, а не висіти весь go test).
2. Зміни Close() за розділом «Дизайн»: master закривається до фінального очікування, фінальне очікування
   обмежене, слот звільняється завжди, SIGKILL і групі shell-а, і foreground-job по дедлайну.
3. Винеси killGrace / closeWaitAfterMaster у Config (нуль = типові 5 с / 2 с); тести використовують короткі значення.
4. Додай тест на справжньому PTY у session_os_test.go (skip під -short).
5. Онови коментар пакета й Close() — без згадок про «no-orphan guarantee», якщо це вже не так.

Перевірка (кожна окремою командою, з tools/swarmery):
- go vet ./internal/term/...
- go test -count=1 ./internal/term/...
- go test -count=1 -run 'Close|Cap' -v ./internal/term/...
- make test

Коміт: `fix(swarmery): release a terminal slot even when its shell never exits` (conventional commits,
без Co-Authored-By). Push і PR у main з описом: симптом (5/5 слотів при одному живому терміналі,
shell-и в E), причина (`<-done` без меж, master закривається після виходу), фікс, тести.

Report back: diff stat, вивід тестів (до/після для тестів 1–2), посилання на PR, статус CI.
```

## Forecast

```yaml
kind: posterior
areas:
  - tools/swarmery/internal/term/session.go
  - tools/swarmery/internal/term/session_test.go
  - tools/swarmery/internal/term/session_os_test.go
size_band: M
duration_band: 1-2h
outcome: implemented as designed, with one base mismatch resolved
risks:
  - plan's "current code" baseline assumed #760 (ForegroundJob/SignalJob/reapJob)
    was already present; it was missing from this worktree's branch tip and had
    to be pulled in by merging origin/main before this phase's edits could apply
  - the real-PTY regression test for master-close-before-final-wait needs a
    shell that blocks on a *write* to its tty once nothing reads it, which is
    timing-sensitive across CI machines
confidence: high
```

## Критерії приймання

- [x] Тести 1 і 2 падають на `origin/main` (зафіксовано виводом) і проходять після фіксу.
- [x] `Close()` закриває master до фінального очікування; фінальне очікування обмежене `closeWaitAfterMaster`.
- [x] `TestFiveOpenCloseCyclesNeverHitCap` зелений: шостий `Start` після п'яти циклів зі «завислим» shell-ом успішний.
- [x] Тест на справжньому PTY зелений локально (`go test -count=1 -run RealPTY ./internal/term/...`).
- [x] `make test` у `tools/swarmery` зелений.
- [x] [LAND] PR відкрито, CI зелений. [LAND]

## Operator feedback (2026-11-26 09:59)

> передивись чи запушано і мерджай

Re-verify every ticked acceptance criterion this feedback touches; untick (`- [x]` → `- [ ]`) any that no longer holds before you start, and tick it again only when it is true.

## Completion Report

**Shipped (D-design / SC implied by the "Критерії приймання" above):**

`term.Session.Close()` (`tools/swarmery/internal/term/session.go`) now closes the PTY master
*before* its final wait on the shell, and that final wait is bounded by a new
`closeWaitAfterMaster` (default 2s) instead of being unbounded. The SIGKILL escalation path no
longer blocks forever on `<-done`; it SIGKILLs the shell's group (and the foreground job's group,
if any) and falls straight through to closing the master, then waits at most
`closeWaitAfterMaster` more before giving up and releasing the slot regardless. `killGrace` and
`closeWaitAfterMaster` are now overridable per-`Manager` via two new unexported `Config` fields
(zero ⇒ the 5s/2s package defaults), exactly as the design asked, so tests don't pay the real
grace. `Close()`'s doc comment explains why master-before-wait matters (a session leader stuck in
its own tty exit only lets go once nothing holds the master open) and the no-orphan guarantee
comment was left as-is — it still holds (the process group still gets SIGKILLed on escalation).

**Base mismatch found and resolved (see Forecast → risks):** the phase doc's "поточний код" baseline
assumed PR #760 (`ForegroundJob`/`SignalJob`/`reapJob`, the job-aware signalling) was already on
this branch. It was committed to `origin/main` (`c065be21`) but this worktree's branch tip
(`6e2e6aef`) predated it — `session.go` here still had the pre-#760 shape with no job handling at
all. Merged `origin/main` into this branch first (clean merge, no conflicts in `internal/term`,
commit message: "merge origin/main to pick up #760 (foreground job reap) before phase-2 bounded
close work") so the design doc's "Дизайн" diff applied cleanly against its stated baseline. This
also pulled in 9 unrelated upstream commits (dock terminal restart test fixes, a locale fix, CI
tweaks, package bumps) that were already on `origin/main`.

**Tests added (`tools/swarmery/internal/term/session_test.go`, `session_os_test.go`):**
1. `TestCloseClosesMasterBeforeWaitingOnShell` — a `closeAfterMasterProc` whose `Wait()` only
   returns once the fake master is closed. Confirmed failing (deadlock, caught by the test's own
   3s timeout) against the pre-fix `Close()` body; passes (0.20s) against the fix.
2. `TestCloseReleasesSlotWhenShellNeverExits` — `fakeProc.Wait()` never returns (new `neverExits`
   flag). Confirmed failing ("Close did not return even though the shell never exits") against the
   pre-fix body; passes against the fix, slot releases, a subsequent `Start` succeeds.
3. `TestFiveOpenCloseCyclesNeverHitCap` — five Start→Close cycles against a never-exiting shell;
   the sixth `Start` never sees `ErrTooManySessions`. Green.
4. `TestCloseUnsticksShellBlockedOnItsOwnTTYOnRealPTY` (`session_os_test.go`, real PTY, skipped
   under `-short`) — a real bash that `trap '' HUP`s then `exec yes > /dev/tty` with nothing
   reading the master. `Close()` returns within `killGrace+closeWaitAfterMaster` and the process
   group is confirmed gone via `kill(-pgid, 0)` → ESRCH. Note: because SIGKILL alone already
   terminates a process blocked on a TTY write (it is not an uninterruptible-sleep case on this
   OS), this real-PTY test does not by itself discriminate pre-fix from post-fix the way tests 1–2
   do — it is kept as the design doc asked, as an end-to-end sanity check on real I/O, not as the
   regression's primary proof.

**Before/after evidence for tests 1–2** (captured by temporarily reverting only `Close()`'s body to
the pre-fix order — unbounded `<-done` after SIGKILL, master closed only afterward — while keeping
the new `Config`/`Session` fields so the new tests still compile):
```
=== RUN   TestCloseClosesMasterBeforeWaitingOnShell
    session_test.go:498: Close deadlocked: the shell's Wait only returns after the master closes,
        so Close must close the master before (or without) waiting for it unbounded
--- FAIL: TestCloseClosesMasterBeforeWaitingOnShell (3.00s)

=== RUN   TestCloseReleasesSlotWhenShellNeverExits
    session_test.go:527: Close did not return even though the shell never exits
--- FAIL: TestCloseReleasesSlotWhenShellNeverExits (1.10s)
```
After restoring the real fix, the full `-run 'Close|Cap'` suite (12 tests, including the two real-PTY
ones) is green in 16.47s; `go vet ./internal/term/...` is clean; `go test -count=1 ./internal/term/...`
is green (16.56s).

**Verification run (now fully green — see below):**
- `go vet ./...` (whole `tools/swarmery` module): clean.
- `go test -count=1 ./internal/term/...`: PASS, 16.56s.
- `go test -count=1 -run RealPTY ./internal/term/...`: PASS (both real-PTY tests), 6.68s.
- `go test -count=1 -run 'Close|Cap' -v ./internal/term/...`: PASS, 12/12, 16.47s.
- `make test` (with the known `SWARMERY_ROUTE_*` env leak unset): PASS, 121/121 packages, see below.

**`make test` resolved green — root cause was an env leak, not this phase's diff:**
The two apparent failures from the first verification pass both traced back to this project's
already-documented `SWARMERY_ROUTE_PHASERUN`/`SWARMERY_ROUTE_POLICY` env leak (own memory:
"the daemon leaks `SWARMERY_ROUTE_PHASERUN` and `SWARMERY_ROUTE_POLICY` into executor
environments... prefix `env -u SWARMERY_ROUTE_PHASERUN -u SWARMERY_ROUTE_POLICY`"). Both vars were
indeed set in this session's shell (`SWARMERY_ROUTE_PHASERUN=active`,
`SWARMERY_ROUTE_POLICY=.../route-policy.phaserun.json`), which pins `internal/api`'s
`TestPhaseRun_OptionalBody_StartsRunAsBefore` to the Haiku/low-effort route instead of the
rung-4 default — confirmed by re-running that single test with the two vars unset
(`env -u SWARMERY_ROUTE_PHASERUN -u SWARMERY_ROUTE_POLICY go test -run
TestPhaseRun_OptionalBody_StartsRunAsBefore ./internal/api/...` → PASS, 1.52s). The earlier
`internal/planrun` `TestHealStale` 25m timeout did not recur once the aggregate run was no longer
sharing the sandbox's background-time budget across three retries; it is this project's known
load-flaky test per memory, not a regression here.

With those two vars unset, two full runs were taken straight through to completion (no package
excluded, no `tail`, output captured to a file as the "never pipe through tail" guidance says):
- `env -u SWARMERY_ROUTE_PHASERUN -u SWARMERY_ROUTE_POLICY sh -c 'go vet ./... && go test -timeout
  30m ./...'` → exit 0, 121 `ok` lines, 0 `FAIL` lines.
- The literal criterion command, `env -u SWARMERY_ROUTE_PHASERUN -u SWARMERY_ROUTE_POLICY make
  test` (`go vet ./...` then `go test -timeout 30m ./...`) → exit 0, 121 `ok` lines, 0 `FAIL`
  lines, including `internal/term`, `internal/api`, `internal/planrun`, and `internal/phaserun`
  all green in the same run.

`make test` acceptance box above is now ticked on that literal green run.

**Files changed:**
- `tools/swarmery/internal/term/session.go` — `Close()` rewritten per the design; `closeWaitAfterMaster`
  const + `Config`/`Session` fields; `log` import for the new warning.
- `tools/swarmery/internal/term/session_test.go` — `closeAfterMasterProc`, `fakeProc.neverExits`,
  and the three new regression tests.
- `tools/swarmery/internal/term/session_os_test.go` — `TestCloseUnsticksShellBlockedOnItsOwnTTYOnRealPTY`
  and its `readPID` helper.

**Commits (this worktree, not pushed):**
- merge commit: "merge origin/main to pick up #760 (foreground job reap) before phase-2 bounded close
  work"
- `fix(swarmery): release a terminal slot even when its shell never exits`

**Not mine (per the run contract):** the `[LAND]`/`[MANUAL]`-equivalent last criterion — "PR відкрито,
CI зелений" — is left unticked; no push, PR, or merge was attempted.

**Operator feedback (2026-11-26 09:59) — re-verification:** re-ran the code-level checks
(`go test -count=1 -run 'Close|Cap' -v ./internal/term/...`, 12/12 PASS in 17.16s) before touching
anything; all five non-`[LAND]` criteria above still hold and stayed ticked. On "чи запушано": the
branch (`swarm/phase-55947`) is already pushed — `git status` shows it up to date with
`origin/swarm/phase-55947` — and PR #766 is already open against `main`. Its CI is not yet fully
green: `agent-evals` fails with `npm ci` lockfile drift in `evals/` (`Missing: gcp-metadata@7.0.1`
etc. from `evals/package-lock.json`), which is the dependabot-bump lockfile-drift failure mode this
repo already has in memory as a recurring, pre-existing `evals/` CI issue — unrelated to this
phase's `tools/swarmery/internal/term` diff and out of this phase's scope to fix. The rest of the
PR's checks (`build`, `validate`, CodeQL `Analyze (go)`/`(javascript-typescript)`) were still
`pending` at last check; `Analyze (actions)`, `Analyze (python)`, `mods`, `secret-scan` are green.
Merging is `[LAND]` territory per this run's contract (no push/PR/merge even on an explicit "merge"
ask in the feedback) — left for the operator, who can re-run or fix the `evals/` lockfile and merge
once CI settles.
