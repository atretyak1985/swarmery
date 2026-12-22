#!/usr/bin/env bash
# Static contract test for plugins/jira-pack/ (Phase 8 -- verification & release).
#
# This test NEVER runs a model. It asserts that the pack's shipped docs
# actually describe the contract the plan agreed to hold -- provider-agnostic
# tool resolution, the todo-column ban, the six dry-run markers, comment-
# before-transition ordering, the needs-info != cannot-reproduce rule, a
# well-formed agent frontmatter, no in-repo plan location, and no real
# Atlassian host. Cheap, deterministic, no ANTHROPIC_API_KEY required.
#
# Style matches scripts/tests/protect-sensitive-files.test.sh (pass/fail
# counters, one line per failure) and scripts/tests/eval-gate.test.sh
# (set -euo pipefail). No dependencies beyond grep/find.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
PACK="$ROOT/plugins/jira-pack"

pass=0
fail=0

ok()  { pass=$((pass + 1)); printf '  ok   - %s\n' "$1"; }
bad() { fail=$((fail + 1)); printf '  FAIL - %s\n' "$1"; }

# ── 1. No .mcp.json bundled -- provider-agnostic, no bundled MCP server ─────
if find "$PACK" -iname '.mcp.json' 2>/dev/null | grep -q .; then
  bad "check1: a .mcp.json file exists under plugins/jira-pack/"
else
  ok "check1: no .mcp.json under plugins/jira-pack/"
fi

# ── 2. Both MCP tool-prefix examples always appear together, per file, AND
#      co-occurrence alone is not enough -- neither prefix may be presented
#      as the one true/authoritative tool to call ──────────────────────────
prefix_a='mcp__plugin_atlassian_atlassian__'
prefix_b='mcp__claude_ai_Atlassian_Rovo__'
# A line naming a prefix may not also read as "this is the tool to call",
# unless that same line is clearly part of the "why we do NOT hardcode this"
# explanation (a negation cue sitting alongside the marker word).
markers='\b(call|calls|calling|use|uses|using|invoke|invokes|invoking|required|canonical|must|always)\b'
negations='\b(never|not|cannot|don.t|won.t|shouldn.t|isn.t|aren.t|doesn.t)\b'
files_with_either="$(grep -rlE "${prefix_a}|${prefix_b}" "$PACK" 2>/dev/null || true)"
check2_bad=0
if [ -z "$files_with_either" ]; then
  bad "check2: neither MCP prefix is mentioned anywhere in the pack (expected at least one illustrative mention)"
  check2_bad=1
else
  while IFS= read -r f; do
    [ -z "$f" ] && continue
    has_a="$(grep -c "$prefix_a" "$f" || true)"
    has_b="$(grep -c "$prefix_b" "$f" || true)"
    if [ "$has_a" -eq 0 ] || [ "$has_b" -eq 0 ]; then
      bad "check2: ${f#"$ROOT"/} mentions only one MCP prefix, not both"
      check2_bad=1
    fi
    while IFS= read -r line; do
      [ -z "$line" ] && continue
      if grep -qiE "$markers" <<< "$line" && ! grep -qiE "$negations" <<< "$line"; then
        bad "check2: ${f#"$ROOT"/} presents an MCP prefix as the authoritative tool to call: ${line:0:120}"
        check2_bad=1
      fi
    done <<< "$(grep -E "${prefix_a}|${prefix_b}" "$f" || true)"
  done <<< "$files_with_either"
fi
[ "$check2_bad" -eq 0 ] && ok "check2: every file mentioning an MCP prefix mentions both together, and neither is ever presented as the authoritative tool to call"

# ── 3. swarmery-board-card never sets boardColumn to todo in a real body ───
board_card="$PACK/skills/swarmery-board-card/SKILL.md"
check3_bad=0
if grep -qF '"boardColumn": "todo"' "$board_card"; then
  bad "check3: ${board_card#"$ROOT"/} sets boardColumn to \"todo\" in a real request body"
  check3_bad=1
fi
if ! grep -qF 'never sets `boardColumn: "todo"`' "$board_card"; then
  bad "check3: ${board_card#"$ROOT"/} is missing the explicit todo-prohibition sentence"
  check3_bad=1
fi
[ "$check3_bad" -eq 0 ] && ok "check3: todo is never a real boardColumn value; the prohibition is explicit"

# ── 4. Each dry-run marker is documented in the specific file that owns it ─
# (not just "somewhere under the pack" -- a marker deleted from the doc that
# must actually emit it, but still surviving in some other file, e.g. a
# README, used to pass this check silently).
dryrun_markers=(
  "DRY-RUN board POST"
  "DRY-RUN board PATCH"
  "DRY-RUN jira comment"
  "DRY-RUN jira transition"
  "DRY-RUN git"
  "DRY-RUN gh pr create"
)
dryrun_owners=(
  "$PACK/skills/swarmery-board-card/SKILL.md"
  "$PACK/skills/swarmery-board-card/SKILL.md"
  "$PACK/skills/jira-writeback/SKILL.md"
  "$PACK/skills/jira-writeback/SKILL.md"
  "$PACK/skills/jira-delivery/SKILL.md"
  "$PACK/skills/jira-delivery/SKILL.md"
)
check4_bad=0
for i in "${!dryrun_markers[@]}"; do
  m="${dryrun_markers[$i]}"
  owner="${dryrun_owners[$i]}"
  if [ ! -f "$owner" ]; then
    bad "check4: owning file ${owner#"$ROOT"/} for marker '$m' does not exist"
    check4_bad=1
  elif ! grep -qF "$m" "$owner"; then
    bad "check4: marker '$m' not found in its owning file ${owner#"$ROOT"/}"
    check4_bad=1
  fi
done
[ "$check4_bad" -eq 0 ] && ok "check4: all six dry-run markers are documented in the specific file that owns them"

# ── 5. jira-writeback fixes the comment-then-transition order ──────────────
writeback="$PACK/skills/jira-writeback/SKILL.md"
if grep -qF '# Step 4 — post, in order: comment, then transition' "$writeback"; then
  ok "check5: jira-writeback documents the comment-before-transition ordering"
else
  bad "check5: jira-writeback is missing the comment-before-transition ordering heading"
fi

# ── 6. jira-triage documents needs-info != cannot-reproduce, explicitly ────
triage="$PACK/skills/jira-triage/SKILL.md"
check6_bad=0
grep -qE '^## The (rule that carries|two rules that carry) this skill' "$triage" \
  || { bad "check6: jira-triage is missing the 'rule(s) that carr(y|ies) this skill' section"; check6_bad=1; }
grep -qF 'is not the same verdict as' "$triage" \
  || { bad "check6: jira-triage is missing the needs-info != cannot-reproduce framing"; check6_bad=1; }
grep -qF 'Could not run it at all → `needs-info`' "$triage" \
  || { bad "check6: jira-triage is missing the needs-info classification rule"; check6_bad=1; }
[ "$check6_bad" -eq 0 ] && ok "check6: jira-triage explicitly distinguishes needs-info from cannot-reproduce"

# ── 6b. A change-class ticket can never be cannot-reproduce ─────────────────
# The failure this guards: a feature/task ticket's suite is green because
# nothing was implemented yet; reading that green as "did not reproduce"
# comments on and transitions UNIMPLEMENTED work into jira.qaStatus, and no
# part of this pack can undo a tracker write. Three docs have to agree, so
# all three are asserted -- triage (assigns it), the agent (forks on it), and
# writeback (would be the one to actually post it).
check6b_bad=0
grep -qF 'A `change` ticket can never be `cannot-reproduce`' "$triage" \
  || { bad "check6b: jira-triage does not state that a change ticket can never be cannot-reproduce"; check6b_bad=1; }
grep -qF 'Step 1b' "$triage" \
  || { bad "check6b: jira-triage has no Step 1b (class decision before the evidence step)"; check6b_bad=1; }
grep -qF 'class: change' "$PACK/agents/jira-task-runner.md" \
  || { bad "check6b: jira-task-runner never mentions class: change"; check6b_bad=1; }
grep -qF 'caller bug' "$PACK/skills/jira-writeback/SKILL.md" \
  || { bad "check6b: jira-writeback does not refuse a cannot-reproduce call on a change ticket"; check6b_bad=1; }
[ "$check6b_bad" -eq 0 ] && ok "check6b: cannot-reproduce is documented as unreachable for class: change"

# ── 6c. A change ticket gets a RED test before any implementation ───────────
# Without this, "verification" on a change ticket only ever proves the suite
# still runs -- it never proves the ticket's own behavior was delivered.
check6c_bad=0
delivery="$PACK/skills/jira-delivery/SKILL.md"
grep -qF 'the failing test comes FIRST' "$delivery" \
  || { bad "check6c: jira-delivery does not require the failing test before implementation"; check6c_bad=1; }
grep -qF 'comment-change-summary.md' "$delivery" \
  || { bad "check6c: jira-delivery does not route the change verdict to its own comment template"; check6c_bad=1; }
[ -f "$PACK/templates/comment-change-summary.md" ] \
  || { bad "check6c: templates/comment-change-summary.md does not exist"; check6c_bad=1; }
[ "$check6c_bad" -eq 0 ] && ok "check6c: change delivery is test-first and has its own writeback template"

# ── 7. Agent frontmatter: --- first line, name:/description: in first 15 ───
agent="$PACK/agents/jira-task-runner.md"
check7_bad=0
first_line="$(head -n1 "$agent")"
[ "$first_line" = "---" ] || { bad "check7: ${agent#"$ROOT"/} does not start with a --- line"; check7_bad=1; }
head -n15 "$agent" | grep -q '^name:' || { bad "check7: ${agent#"$ROOT"/} missing name: in first 15 lines"; check7_bad=1; }
head -n15 "$agent" | grep -q '^description:' || { bad "check7: ${agent#"$ROOT"/} missing description: in first 15 lines"; check7_bad=1; }
[ "$check7_bad" -eq 0 ] && ok "check7: jira-task-runner.md frontmatter is well-formed"

# ── 8. Plans go to specs/NNN-<slug>/, never to docs/plan or the frozen tree ──
check8_bad=0
if grep -rq 'docs/plan' "$PACK" 2>/dev/null; then
  bad "check8: the pack references docs/plan (an in-repo plan location) somewhere"
  check8_bad=1
fi
grep -qF 'specs/NNN-<slug>/' "$PACK/skills/jira-escalation/SKILL.md" \
  || { bad "check8: jira-escalation is missing the specs/NNN-<slug>/ plan path"; check8_bad=1; }
[ "$check8_bad" -eq 0 ] && ok "check8: escalation plans go to specs/NNN-<slug>/"

# ── 9. No real Atlassian host -- placeholders only ──────────────────────────
# Note: this check covers the syntactically-detectable half of Design check 9
# (a concrete *.atlassian.net hostname). Detecting a "real" Jira project key
# via static grep has no reliable oracle -- every project-key example in the
# pack today already uses the neutral <PROJECT-KEY> placeholder or a generic
# 3-letter example (ABC-142); scripts/scan-flavor.sh (run separately, already
# gated in CI) is this repo's actual backstop for real brand/identity tokens.
check9_bad=0
if grep -rEq '[A-Za-z0-9-]+\.atlassian\.net' "$PACK" 2>/dev/null; then
  bad "check9: a concrete *.atlassian.net host is referenced (placeholders only expected)"
  check9_bad=1
fi
[ "$check9_bad" -eq 0 ] && ok "check9: no concrete Atlassian host found (placeholders only)"

printf 'jira-pack-dry-run: %d passed, %d failed\n' "$pass" "$fail"
[ "$fail" -eq 0 ]
