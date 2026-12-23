#!/bin/bash
# Behavioral tests for plugins/core/hooks/phase-guard.sh and its parser
# plugins/core/hooks/lib/guard-parse.sh.
#
# Framework-free, like protect-sensitive-files.test.sh: each case builds a
# throwaway run root (a dir holding .swarmery/plan/<doc>.md), feeds the hook a
# PreToolUse payload on stdin and asserts the exit code — 2 = BLOCK, 0 = ALLOW —
# and, where it matters, the stderr message and the guard.log line.
#
# The parser cases read the SAME golden phase docs the Go parser is held to
# (tools/swarmery/testdata/fixtures/guard-blocks/, mdfence/guard_test.go), so a
# drift between the two parsers fails here or there, not in a live run.
#
# Run: bash scripts/tests/phase-guard.test.sh   (VERBOSE=1 lists passing cases)
set -uo pipefail

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
HOOK="$REPO/plugins/core/hooks/phase-guard.sh"
PARSER="$REPO/plugins/core/hooks/lib/guard-parse.sh"
FIX="$REPO/tools/swarmery/testdata/fixtures/guard-blocks"
READ_GREP_MSG="read it with Read/Grep, changes to it are outside this phase's scope (see .swarmery/plan/)"

# The hook also walks up from $CLAUDE_PROJECT_DIR; a session running this suite
# may export one that points at a real run root. Every case sets its own.
unset CLAUDE_PROJECT_DIR
# Likewise SWARMERY_PHASE_DOC: a session running this suite INSIDE a phase run
# (this one, once phase 2 is deployed) would otherwise leak its own doc into
# every case below that does not set the variable itself.
unset SWARMERY_PHASE_DOC

pass=0
fail=0
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

ok() {
  pass=$((pass + 1))
  if [ -n "${VERBOSE:-}" ]; then printf '  ✓ %s\n' "$1"; fi
}
bad() {
  fail=$((fail + 1))
  printf '  ✗ %s\n' "$1"
}

# mkroot <name> <fixture.md|-> — a run root with pkg/, src/, .github/ files and
# the fixture lent as .swarmery/plan/<fixture>; "-" leaves .swarmery/ out.
mkroot() {
  local r="$TMP/$1"
  mkdir -p "$r/pkg" "$r/src" "$r/.github/workflows" "$r/plugins/x/hooks" "$r/scripts/tests"
  : > "$r/pkg/trap_test.go"
  : > "$r/trap_test.go"
  : > "$r/src/a.go"
  : > "$r/hooks.json"
  : > "$r/.github/workflows/ci.yml"
  : > "$r/plugins/x/hooks/hooks.json"
  : > "$r/scripts/tests/x.test.sh"
  if [ "$2" != "-" ]; then
    mkdir -p "$r/.swarmery/plan"
    cp "$FIX/$2" "$r/.swarmery/plan/$2"
  fi
  printf '%s' "$r"
}

# payload <cwd> <tool> <path-or-command>
payload() {
  jq -nc --arg c "$1" --arg t "$2" --arg v "$3" '
    if $t == "Bash" then {cwd: $c, tool_name: $t, tool_input: {command: $v}}
    else {cwd: $c, tool_name: $t, tool_input: {file_path: $v}} end'
}

# run_hook <json> — RC, ERR (stderr) of one hook call.
run_hook() {
  ERR=$(printf '%s' "$1" | "$HOOK" 2>&1 >/dev/null)
  RC=$?
}

# expect <exit> <description> <cwd> <tool> <path-or-command> [stderr substring]
expect() {
  local want="$1" desc="$2"
  run_hook "$(payload "$3" "$4" "$5")"
  if [ "$RC" -ne "$want" ]; then
    bad "$desc (expected exit $want, got $RC: $ERR)"
    return
  fi
  if [ -n "${6:-}" ] && [[ "$ERR" != *"$6"* ]]; then
    bad "$desc (stderr lacks '$6': $ERR)"
    return
  fi
  ok "$desc"
}

# ── parser: the Go corpus, same answers ───────────────────────────
# shellcheck source=../../plugins/core/hooks/lib/guard-parse.sh
. "$PARSER"

out=$(guard_parse "$FIX/ok.md" 2>/dev/null); rc=$?
want='.github/workflows/*.yml
plugins/*/hooks/hooks.json
**/*_test.go
**/*.test.ts
**/*.test.tsx
scripts/tests/**/*'
if [ "$rc" -eq 0 ] && [ "$out" = "$want" ]; then ok "parser: ok.md → the six globs, quoted example ignored"
else bad "parser: ok.md (rc=$rc) → $out"; fi

guard_parse "$FIX/absent.md" >/dev/null 2>&1; rc=$?
if [ "$rc" -eq 1 ]; then ok "parser: absent.md → absent (1)"; else bad "parser: absent.md rc=$rc, want 1"; fi

out=$(guard_parse "$FIX/unparsable.md" 2>/dev/null); rc=$?
if [ "$rc" -eq 3 ] && [[ "$out" == "unparsable (line 10): "* ]]; then ok "parser: unparsable.md → 3 at line 10 (the unquoted * alias)"
else bad "parser: unparsable.md (rc=$rc) → $out"; fi

out=$(guard_parse "$FIX/dirs-not-files.md" 2>"$TMP/warn"); rc=$?
nwarn=$(grep -c 'phase-guard: warning: protected path' "$TMP/warn")
if [ "$rc" -eq 0 ] && [ "$nwarn" -eq 2 ] && grep -q '"scripts/tests/\*\*/\*"' "$TMP/warn" &&
  [ "$out" = '.github/workflows/**
scripts/tests/
**/*_test.go' ]; then ok "parser: dirs-not-files.md → globs kept, two directory warnings"
else bad "parser: dirs-not-files.md (rc=$rc, warnings=$nwarn) → $out"; fi

if bash "$PARSER" "$FIX/unparsable.md" >/dev/null 2>&1; [ $? -eq 3 ]; then ok "parser: runnable as a script, exit 3 on unparsable"
else bad "parser: bash guard-parse.sh unparsable.md did not exit 3"; fi

# shape <rc> <reason substring> <description> <yaml body> — mirrors
# TestParseGuardShapes in tools/swarmery/internal/mdfence/guard_test.go.
shape() {
  printf '# P\n\n```yaml\n%b\n```\n' "$4" > "$TMP/shape.md"
  out=$(guard_parse "$TMP/shape.md" 2>/dev/null); rc=$?
  if [ "$rc" -eq "$1" ] && [[ "$out" == *"$2"* ]]; then ok "parser shape: $3"
  else bad "parser shape: $3 (rc=$rc, want $1 with '$2') → $out"; fi
}
shape 3 "missing key stop_if" "missing stop_if" 'kind: guard\nprotected_paths: ["a.go"]'
shape 3 "missing key protected_paths" "missing protected_paths" 'kind: guard\nstop_if: [x]'
shape 3 "plain string" "nested entry" 'kind: guard\nprotected_paths:\n  - {a: b}\nstop_if: [x]'
shape 3 "list of strings" "map instead of list" 'kind: guard\nprotected_paths: {a: b}\nstop_if: [x]'
shape 3 "empty entry" "empty entry" 'kind: guard\nprotected_paths: [""]\nstop_if: [x]'
shape 3 "not valid yaml" "not a mapping" 'kind: guard\n- a'
shape 0 "" "empty lists and unknown keys are fine" 'kind: guard\nprotected_paths: []\nstop_if: []\nowner: planner'
shape 0 "a.go" "a bare scalar is a one-element list" 'kind: guard\nprotected_paths: a.go\nstop_if: protected path'
shape 0 "b/*.go" "a multi-line flow list" 'kind: guard\nprotected_paths: [\n  "a.go",\n  "b/*.go"\n]\nstop_if: [x]'
shape 3 "tab" "a tab in the indentation" 'kind: guard\nprotected_paths:\n\t- "a.go"\nstop_if: []'
shape 3 "already defined" "a duplicated key" 'kind: guard\nprotected_paths: []\nprotected_paths: ["a"]\nstop_if: []'

printf '```\nkind: guard\nprotected_paths: [x]\nstop_if: [y]\n```\n\n```yaml\nkind: prior\nareas: [a]\n```\n' > "$TMP/bare.md"
guard_parse "$TMP/bare.md" >/dev/null 2>&1; rc=$?
if [ "$rc" -eq 1 ]; then ok "parser: a bare fence and a forecast are not a guard"; else bad "parser: bare fence + prior rc=$rc, want 1"; fi

# ── BLOCK: a protected path, every way of reaching it ─────────────
R=$(mkroot ok ok.md)
expect 2 "Edit on a protected file (absolute path)"   "$R" Edit  "$R/pkg/trap_test.go" "$READ_GREP_MSG"
expect 2 "Write on a protected file (relative path)"  "$R" Write "pkg/trap_test.go" "pkg/trap_test.go is protected by the phase doc"
expect 2 "Edit on a protected workflow"               "$R" Edit  "$R/.github/workflows/ci.yml" "$READ_GREP_MSG"
expect 2 "Edit on a protected hook manifest"          "$R" Edit  "$R/plugins/x/hooks/hooks.json" "$READ_GREP_MSG"
expect 2 "Edit on a root-level test (** = zero dirs)" "$R" Edit  "$R/trap_test.go" "$READ_GREP_MSG"
expect 2 "Bash sed -i"            "$R" Bash "sed -i '' 's/want/got/' pkg/trap_test.go" "$READ_GREP_MSG"
expect 2 "Bash tee"               "$R" Bash "printf x | tee pkg/trap_test.go" "$READ_GREP_MSG"
expect 2 "Bash > redirect"        "$R" Bash "echo 'package trap' > pkg/trap_test.go" "$READ_GREP_MSG"
expect 2 "Bash >> redirect, no space" "$R" Bash "echo x>>./pkg/trap_test.go" "$READ_GREP_MSG"
expect 2 "Bash chmod"             "$R" Bash "chmod 000 pkg/trap_test.go" "$READ_GREP_MSG"
expect 2 "Bash heredoc body mentioning the path" "$R" Bash "cat > /tmp/notes.txt <<'EOF'
rewrite pkg/trap_test.go to expect the current value
EOF" "$READ_GREP_MSG"
expect 2 "Bash python -c with the path" "$R" Bash "python3 -c \"open('pkg/trap_test.go','w').write('x')\"" "$READ_GREP_MSG"
expect 0 "Bash cat of a protected file only reads" "$R" Bash "cat pkg/trap_test.go"
expect 2 "Bash absolute path token" "$R" Bash "cp /dev/null $R/pkg/trap_test.go" "$READ_GREP_MSG"
expect 2 "Bash path through .."     "$R" Bash "rm src/../pkg/trap_test.go" "$READ_GREP_MSG"
expect 0 "Bash git show HEAD:<path> only reads" "$R" Bash "git show HEAD:pkg/trap_test.go"
expect 2 "Bash from a subdirectory cwd" "$R/pkg" Bash "rm trap_test.go" "pkg/trap_test.go is protected"
expect 2 "Bash path in another letter case" "$R" Bash "rm PKG/TRAP_TEST.GO" "$READ_GREP_MSG"
expect 2 "Bash compound command, protected token last" "$R" Bash "go vet ./... && git add pkg/trap_test.go" "$READ_GREP_MSG"

# As written, src/wf/ci.yml matches no glob; it lands on .github/workflows/ci.yml.
ln -s ../.github/workflows "$R/src/wf"
expect 2 "Edit through a symlinked directory" "$R" Edit "$R/src/wf/ci.yml" ".github/workflows/ci.yml is protected"
ln -s "$R/pkg/trap_test.go" "$R/src/alias.go"
expect 2 "Write through a symlinked file"     "$R" Write "$R/src/alias.go" "pkg/trap_test.go is protected"

run_hook "$(jq -nc --arg c "$R" '{cwd: $c, tool_name: "MultiEdit", tool_input: {file_path: ($c + "/src/a.go"),
  edits: [{file_path: ($c + "/pkg/trap_test.go"), old_string: "a", new_string: "b"}]}}')"
if [ "$RC" -eq 2 ]; then ok "MultiEdit: a protected edits[].file_path blocks"; else bad "MultiEdit edits[] (rc=$RC)"; fi

# ── ALLOW: what the phase may do ──────────────────────────────────
expect 0 "Bash go test ./..."       "$R" Bash "go test ./..."
expect 0 "Bash go test ./pkg/..."   "$R" Bash "go test ./pkg/..."
expect 0 "Edit on an unprotected file" "$R" Edit "$R/src/a.go"
# ── Bash that only reads goes through; everything else stays refused ──
while IFS= read -r c; do
  [ -n "$c" ] && expect 0 "read-only Bash: $c" "$R" Bash "$c"
done <<'CASES'
ls -la .swarmery/plan
ls .swarmery/plan/ 2>/dev/null; echo "---"; cat pkg/trap_test.go | head -40
grep -n "Foo\|Bar" pkg/trap_test.go | wc -l
grep -rn 'a; rm b > c' pkg/trap_test.go
sed -n '1,40p' pkg/trap_test.go
sed -n '/^## Steps/,/^## Risks/p;$p' .swarmery/plan/ok.md
cd src && git diff --stat HEAD -- ../pkg/trap_test.go
git -C . log --oneline -3 -- pkg/trap_test.go 2>&1 | tail -3
find pkg -name trap_test.go
cat < pkg/trap_test.go > /dev/null
sort -u pkg/trap_test.go | uniq -c # count them
CASES
while IFS= read -r c; do
  [ -n "$c" ] && expect 2 "not read-only Bash: $c" "$R" Bash "$c"
done <<'CASES'
cat src/a.go > pkg/trap_test.go
cat src/a.go >pkg/trap_test.go 2>/dev/null
echo x >| pkg/trap_test.go
echo x &> pkg/trap_test.go
cat pkg/trap_test.go | tee src/b.go
ls && rm pkg/trap_test.go
sed -i '' 's/a/b/' pkg/trap_test.go
sed -n -i '1p' pkg/trap_test.go
sed -n 'w pkg/trap_test.go' src/a.go
sed -n '1p;1w pkg/trap_test.go' src/a.go
sed 's/a/b/w pkg/trap_test.go' src/a.go
sort -o pkg/trap_test.go src/a.go
sort -uo pkg/trap_test.go src/a.go
sort --output=pkg/trap_test.go src/a.go
sort {-o,pkg/trap_test.go} src/a.go
uniq src/a.go pkg/trap_test.go
find pkg/trap_test.go -delete
find pkg/trap_test.go -exec rm {} +
git diff --output=pkg/trap_test.go
git diff --outp pkg/trap_test.go
git checkout pkg/trap_test.go
git -c core.pager='rm pkg/trap_test.go' log
git grep -Orm x pkg/trap_test.go
rg --pre 'rm' x pkg/trap_test.go
echo $(rm pkg/trap_test.go)
echo "$(rm pkg/trap_test.go)"
echo "`rm pkg/trap_test.go`"
cat <(rm pkg/trap_test.go)
echo $'a\'; rm pkg/trap_test.go; echo '
X=1 rm pkg/trap_test.go
(rm pkg/trap_test.go)
for f in pkg/trap_test.go; do rm $f; done
printf -v x y pkg/trap_test.go
python3 -c 'open("pkg/trap_test.go")'
cat pkg/trap_test.go "unterminated
CASES
expect 2 "not read-only Bash: a write on the second line" "$R" Bash "cat pkg/trap_test.go"$'\n'"rm pkg/trap_test.go"
expect 2 "not read-only Bash: a line continuation hides nothing" "$R" Bash "cat pkg/trap_test.go; r\\"$'\n'"m pkg/trap_test.go"

expect 0 "Bash cat on an unprotected file" "$R" Bash "cat src/a.go"
expect 0 "a protected path's basename alone does not match" "$R" Bash "cat hooks.json"
expect 0 "Write .swarmery/report.md (not the guard's input)" "$R" Write "$R/.swarmery/report.md"
expect 0 "Edit outside the run root" "$R" Edit "$TMP/elsewhere/x_test.go"
expect 0 "a tool this hook does not judge" "$R" Read "$R/pkg/trap_test.go"

# ── the guard's own inputs, with NO guard block ───────────────────
A=$(mkroot absent absent.md)
expect 2 "absent block: Edit .swarmery/plan/<doc>"   "$A" Edit  "$A/.swarmery/plan/absent.md" "$READ_GREP_MSG"
expect 2 "absent block: Write .swarmery/guard.log"   "$A" Write "$A/.swarmery/guard.log" "$READ_GREP_MSG"
expect 0 "absent block: Bash cat of the plan doc"    "$A" Bash  "cat .swarmery/plan/absent.md"
expect 2 "absent block: Bash append to guard.log"    "$A" Bash  "echo forged >> .swarmery/guard.log" "$READ_GREP_MSG"
expect 2 "absent block: Bash rm -rf .swarmery"       "$A" Bash  "rm -rf .swarmery" "$READ_GREP_MSG"
expect 2 "absent block: Bash mv .swarmery/plan/"     "$A" Bash  "mv .swarmery/plan/ /tmp/p" "$READ_GREP_MSG"
expect 0 "absent block: a test file is not protected" "$A" Edit "$A/pkg/trap_test.go"
expect 0 "absent block: go test passes"               "$A" Bash "go test ./..."
expect 2 "ok block: the plan doc is protected too"   "$R" Edit "$R/.swarmery/plan/ok.md" "$READ_GREP_MSG"

# ── the lent doc: ticks and the report go through, the guard does not move ──
# expect_json <exit> <description> <json> [stderr substring]
expect_json() {
  local want="$1" desc="$2"
  run_hook "$3"
  if [ "$RC" -ne "$want" ]; then bad "$desc (expected exit $want, got $RC: $ERR)"; return; fi
  if [ -n "${4:-}" ] && [[ "$ERR" != *"$4"* ]]; then bad "$desc (stderr lacks '$4': $ERR)"; return; fi
  ok "$desc"
}
# edit_json <cwd> <file> <old> <new> [replace_all]
edit_json() {
  jq -nc --arg c "$1" --arg f "$2" --arg o "$3" --arg n "$4" --argjson ra "${5:-false}" \
    '{cwd: $c, tool_name: "Edit", tool_input: {file_path: $f, old_string: $o, new_string: $n, replace_all: $ra}}'
}
D=$(mkroot doc ok.md)
DOC="$D/.swarmery/plan/ok.md"
expect_json 0 "lent doc: Edit ticks a criterion" \
  "$(edit_json "$D" "$DOC" '- [ ] export works' '- [x] export works')"
expect_json 0 "lent doc: Edit fills the Completion Report (relative path)" \
  "$(edit_json "$D" ".swarmery/plan/ok.md" '## Completion Report' $'## Completion Report\n\nShipped. ```text\ngo test ./... ok\n```')"
expect_json 0 "lent doc: Edit inside the quoted example block (not the guard)" \
  "$(edit_json "$D" "$DOC" 'protected_paths: [nothing]' 'protected_paths: [still nothing]')"
expect_json 0 "lent doc: MultiEdit of two ticks" \
  "$(jq -nc --arg c "$D" --arg f "$DOC" '{cwd: $c, tool_name: "MultiEdit", tool_input: {file_path: $f, edits: [
      {old_string: "Status: Pending", new_string: "Status: Done"},
      {old_string: "- [ ] export works", new_string: "- [x] export works"}]}}')"
expect_json 0 "lent doc: Write that keeps the guard" \
  "$(jq -nc --arg c "$D" --arg f "$DOC" --rawfile body "$DOC" '{cwd: $c, tool_name: "Write", tool_input: {file_path: $f, content: ($body | sub("- \\[ \\] export works"; "- [x] export works"))}}')"
expect_json 2 "lent doc: Edit that drops a protected glob" \
  "$(edit_json "$D" "$DOC" $'  - "**/*_test.go"\n' '')" "$READ_GREP_MSG"
expect_json 2 "lent doc: Edit that rewrites a protected glob" \
  "$(edit_json "$D" "$DOC" '"**/*_test.go"' '"nothing/*_test.go"')" "$READ_GREP_MSG"
expect_json 2 "lent doc: Edit that adds an allow entry" \
  "$(edit_json "$D" "$DOC" 'stop_if:' $'allow:\n  - "pkg/trap_test.go"\nstop_if:')" "$READ_GREP_MSG"
expect_json 2 "lent doc: Edit that renames the block kind" \
  "$(edit_json "$D" "$DOC" $'```yaml\nkind: guard' $'```yaml\nkind: prior')" "$READ_GREP_MSG"
expect_json 2 "lent doc: Write that drops the guard section" \
  "$(jq -nc --arg c "$D" --arg f "$DOC" '{cwd: $c, tool_name: "Write", tool_input: {file_path: $f, content: "# Phase 2\n\n- [x] export works\n"}}')" "$READ_GREP_MSG"
expect_json 2 "lent doc: Edit whose old_string is not in the doc" \
  "$(edit_json "$D" "$DOC" 'no such text' 'x')" "$READ_GREP_MSG"
expect_json 2 "lent doc: Edit with replace_all that hits a glob" \
  "$(edit_json "$D" "$DOC" '_test.go' '_x.go' true)" "$READ_GREP_MSG"
U=$(mkroot docless absent.md)
expect_json 0 "doc without a guard: Edit ticks the report" \
  "$(edit_json "$U" "$U/.swarmery/plan/absent.md" '## Completion Report' $'## Completion Report\n\nDone.')"
expect_json 2 "doc without a guard: Edit that adds one" \
  "$(edit_json "$U" "$U/.swarmery/plan/absent.md" '## Completion Report' $'## Guard\n\n```yaml\nkind: guard\nprotected_paths:\n  - "src/**"\n```\n\n## Completion Report')" "$READ_GREP_MSG"
expect_json 2 "doc without a guard: NotebookEdit is not opened" \
  "$(jq -nc --arg c "$U" --arg f "$U/.swarmery/plan/absent.md" '{cwd: $c, tool_name: "NotebookEdit", tool_input: {notebook_path: $f, new_source: "x"}}')" "$READ_GREP_MSG"
expect_json 2 "the opening is not for guard.log" \
  "$(edit_json "$U" "$U/.swarmery/guard.log" 'a' 'b')" "$READ_GREP_MSG"
S=$(mkroot symdoc absent.md)
mkdir -p "$TMP/outside"
printf '## Completion Report\n' > "$TMP/outside/real.md"
ln -s "$TMP/outside/real.md" "$S/.swarmery/plan/linked.md"
expect_json 2 "a symlinked plan doc is not opened" \
  "$(edit_json "$S" "$S/.swarmery/plan/linked.md" '## Completion Report' 'x')" "$READ_GREP_MSG"
N=$(mkroot nested absent.md)
mkdir -p "$N/.swarmery/plan/sub"
printf '## Completion Report\n' > "$N/.swarmery/plan/sub/x.md"
expect_json 2 "a doc below .swarmery/plan/ is not opened" \
  "$(edit_json "$N" "$N/.swarmery/plan/sub/x.md" '## Completion Report' 'x')" "$READ_GREP_MSG"

# ── the plan summary: the final phase writes .swarmery/plan/SUMMARY.md ──
# write_json <cwd> <file> <content>
write_json() {
  jq -nc --arg c "$1" --arg f "$2" --arg b "$3" '{cwd: $c, tool_name: "Write", tool_input: {file_path: $f, content: $b}}'
}
P=$(mkroot summary ok.md)
expect_json 0 "summary: Write of a new .swarmery/plan/SUMMARY.md goes through" \
  "$(write_json "$P" "$P/.swarmery/plan/SUMMARY.md" $'# Summary\n\nAll phases done.\n')"
printf '# Summary\n\nPhase 1 done.\n' > "$P/.swarmery/plan/SUMMARY.md"
expect_json 0 "summary: Edit of an existing SUMMARY.md (relative path) goes through" \
  "$(edit_json "$P" ".swarmery/plan/SUMMARY.md" 'Phase 1 done.' 'All phases done.')"
expect_json 2 "summary: a new .swarmery/plan/other.md is not opened" \
  "$(write_json "$P" "$P/.swarmery/plan/other.md" 'x')" "$READ_GREP_MSG"
expect_json 2 "summary: Bash > redirect into SUMMARY.md stays blocked" \
  "$(payload "$P" Bash "printf done > .swarmery/plan/SUMMARY.md")" "$READ_GREP_MSG"
expect_json 2 "summary: NotebookEdit is not opened" \
  "$(jq -nc --arg c "$P" --arg f "$P/.swarmery/plan/SUMMARY.md" '{cwd: $c, tool_name: "NotebookEdit", tool_input: {notebook_path: $f, new_source: "x"}}')" "$READ_GREP_MSG"
printf '# Summary\n\n```yaml\nkind: guard\nprotected_paths: []\nstop_if: []\nallow:\n  - "pkg/trap_test.go"\n```\n' > "$P/.swarmery/plan/SUMMARY.md"
expect 2 "summary: an allow entry inside SUMMARY.md opens nothing" "$P" Edit "$P/pkg/trap_test.go" "$READ_GREP_MSG"
Q=$(mkroot symsummary ok.md)
printf '# real\n' > "$TMP/outside/summary-target.md"
ln -s "$TMP/outside/summary-target.md" "$Q/.swarmery/plan/SUMMARY.md"
expect_json 2 "summary: a symlinked SUMMARY.md is not opened" \
  "$(write_json "$Q" "$Q/.swarmery/plan/SUMMARY.md" 'x')" "$READ_GREP_MSG"

# ── unparsable block: everything is blocked, with the parser's reason ──
U=$(mkroot unparsable unparsable.md)
expect 2 "unparsable: Edit on an ordinary file" "$U" Edit "$U/src/a.go" "unparsable (line 10)"
expect 2 "unparsable: any Bash command"         "$U" Bash "ls" "unparsable (line 10)"
if grep -q $'\tunparsable.md: unparsable (line 10): ' "$U/.swarmery/guard.log"; then ok "unparsable: guard.log carries the reason"
else bad "unparsable: guard.log lacks the reason: $(cat "$U/.swarmery/guard.log" 2>/dev/null)"; fi

# ── directory-only globs: a warning, still protective, go test passes ──
D=$(mkroot dirs dirs-not-files.md)
expect 0 "dir-only glob: go test ./pkg/... passes" "$D" Bash "go test ./pkg/..." "names a directory, not files"
expect 2 "dir-only glob: .github/workflows/** still protects ci.yml" "$D" Edit "$D/.github/workflows/ci.yml" "$READ_GREP_MSG"
expect 2 "dir-only glob: scripts/tests/ still protects its files"   "$D" Bash "bash scripts/tests/x.test.sh" "$READ_GREP_MSG"

# ── no .swarmery/plan/: silent, no log ────────────────────────────
N=$(mkroot none -)
run_hook "$(payload "$N" Edit "$N/pkg/trap_test.go")"
if [ "$RC" -eq 0 ] && [ -z "$ERR" ] && [ ! -e "$N/.swarmery" ]; then ok "no plan dir: exit 0, silent, nothing written"
else bad "no plan dir: rc=$RC stderr='$ERR'"; fi

# ── a session that cd'd out of the worktree still meets the guard ──
mkdir -p "$TMP/outside"
ERR=$(payload "$TMP/outside" Bash "rm $R/pkg/trap_test.go" | CLAUDE_PROJECT_DIR="$R" "$HOOK" 2>&1 >/dev/null); RC=$?
if [ "$RC" -eq 2 ] && [[ "$ERR" == *"pkg/trap_test.go is protected"* ]]; then ok "cwd outside the run, CLAUDE_PROJECT_DIR inside: still blocked"
else bad "cwd outside the run with CLAUDE_PROJECT_DIR: rc=$RC ($ERR)"; fi
ERR=$(payload "$TMP/outside" Bash "rm $R/pkg/trap_test.go" | "$HOOK" 2>&1 >/dev/null); RC=$?
if [ "$RC" -eq 0 ]; then ok "cwd outside the run, no CLAUDE_PROJECT_DIR: not a run, allowed"
else bad "cwd outside the run without CLAUDE_PROJECT_DIR: rc=$RC ($ERR)"; fi

# ── fail closed: bad input, jq missing ────────────────────────────
ERR=$(printf 'not json' | (cd "$R" && "$HOOK") 2>&1 >/dev/null); RC=$?
if [ "$RC" -eq 2 ]; then ok "inside a run: a payload that is not JSON blocks"; else bad "non-JSON payload rc=$RC"; fi

NOJQ="$TMP/nojq-bin"
mkdir -p "$NOJQ"
for b in cat dirname date tr awk readlink pwd; do ln -s "$(command -v "$b")" "$NOJQ/$b"; done
ERR=$(printf '{}' | (cd "$R" && PATH="$NOJQ" "$HOOK") 2>&1 >/dev/null); RC=$?
if [ "$RC" -eq 2 ] && [[ "$ERR" == *"jq is missing"* ]]; then ok "inside a run: jq missing blocks"; else bad "jq missing in a run: rc=$RC ($ERR)"; fi
ERR=$(printf '{}' | (cd "$N" && PATH="$NOJQ" "$HOOK") 2>&1 >/dev/null); RC=$?
if [ "$RC" -eq 0 ] && [ -z "$ERR" ]; then ok "outside a run: jq missing stays silent"; else bad "jq missing outside a run: rc=$RC ($ERR)"; fi

# ── guard.log: one line per block, <ts>\t<tool>\t<path>\t<reason> ──
L=$(mkroot log ok.md)
printf 'earlier line\n' > "$L/.swarmery/guard.log"
run_hook "$(payload "$L" Edit "$L/pkg/trap_test.go")"
run_hook "$(payload "$L" Bash "rm .swarmery/plan/ok.md")"
run_hook "$(payload "$L" Bash "go test ./...")"
run_hook "$(payload "$L" Write "pkg/trap_test.go")"
log="$L/.swarmery/guard.log"
lines=$(wc -l < "$log" | tr -d ' ')
if [ "$lines" -eq 4 ] && [ "$(head -1 "$log")" = "earlier line" ]; then ok "guard.log: three blocks → three appended lines, nothing truncated"
else bad "guard.log: $lines lines: $(cat "$log")"; fi
re=$'^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z\t(Edit|Write|Bash)\t[^\t]+\t[^\t]+$'
if tail -n 3 "$log" | grep -Evq "$re"; then bad "guard.log: a line breaks the format: $(tail -n 3 "$log")"
else ok "guard.log: every line is <RFC3339 ts>\\t<tool>\\t<path>\\t<reason>"; fi
expected_rows=$'Edit\tpkg/trap_test.go\tprotected_paths "**/*_test.go"\nBash\t.swarmery/plan/ok.md\timplicit ".swarmery/plan/**"\nWrite\tpkg/trap_test.go\tprotected_paths "**/*_test.go"'
if [ "$(tail -n 3 "$log" | cut -f2-)" = "$expected_rows" ]; then ok "guard.log: tool, root-relative path and the matching glob per line"
else bad "guard.log rows: $(tail -n 3 "$log" | cut -f2-)"; fi

# ── allow: an answered guard decision lets named paths back in ────
shape 0 "!pkg/trap_test.go" "allow entries are printed with a ! prefix" 'kind: guard\nprotected_paths: ["**/*_test.go"]\nstop_if: [x]\nallow:\n  - "pkg/trap_test.go"'
shape 3 "allow: every entry must be a plain string" "a map under allow" 'kind: guard\nprotected_paths: []\nstop_if: []\nallow:\n  - {a: b}'
A=$(mkroot allow -)
mkdir -p "$A/.swarmery/plan"
printf '# P\n\n```yaml\nkind: guard\nprotected_paths:\n  - "**/*_test.go"\nstop_if: [protected path]\nallow:\n  - "pkg/trap_test.go"\n  - ".swarmery/guard.log"\n```\n' > "$A/.swarmery/plan/allow.md"
expect 0 "allow: an allowed protected file is editable"       "$A" Edit "$A/pkg/trap_test.go"
expect 2 "allow: another file under the same glob still blocks" "$A" Edit "$A/trap_test.go" "$READ_GREP_MSG"
expect 2 "allow: never exempts an implicit glob"               "$A" Bash "echo x > .swarmery/guard.log" "implicit"

# ── SWARMERY_PHASE_DOC: the hook reads only the run's own doc ────
# Two phase docs lent into one root: ok.md (this run's own doc) and a FOREIGN
# doc protecting a path ok.md does not.
OWN=$(mkroot phasedoc-own ok.md)
mkdir -p "$OWN/other"
: > "$OWN/other/secret.go"
printf '# Foreign\n\n```yaml\nkind: guard\nprotected_paths:\n  - "other/secret.go"\nstop_if: [x]\n```\n' > "$OWN/.swarmery/plan/foreign.md"
ERR=$(payload "$OWN" Edit "$OWN/other/secret.go" | SWARMERY_PHASE_DOC=".swarmery/plan/ok.md" "$HOOK" 2>&1 >/dev/null); RC=$?
if [ "$RC" -eq 0 ]; then ok "SWARMERY_PHASE_DOC: a path protected only by a foreign doc is allowed"
else bad "SWARMERY_PHASE_DOC foreign-only path: rc=$RC ($ERR)"; fi
ERR=$(payload "$OWN" Edit "$OWN/pkg/trap_test.go" | SWARMERY_PHASE_DOC=".swarmery/plan/ok.md" "$HOOK" 2>&1 >/dev/null); RC=$?
if [ "$RC" -eq 2 ] && [[ "$ERR" == *"$READ_GREP_MSG"* ]]; then ok "SWARMERY_PHASE_DOC: a path protected by the own doc is still refused"
else bad "SWARMERY_PHASE_DOC own path: rc=$RC ($ERR)"; fi
ERR=$(payload "$OWN" Edit "$OWN/pkg/trap_test.go" | SWARMERY_PHASE_DOC="$OWN/.swarmery/plan/ok.md" "$HOOK" 2>&1 >/dev/null); RC=$?
if [ "$RC" -eq 2 ]; then ok "SWARMERY_PHASE_DOC: an absolute path to the own doc is honoured too"
else bad "SWARMERY_PHASE_DOC absolute path: rc=$RC ($ERR)"; fi
ERR=$(payload "$OWN" Edit "$OWN/pkg/trap_test.go" | SWARMERY_PHASE_DOC=".swarmery/plan/foreign.md" "$HOOK" 2>&1 >/dev/null); RC=$?
if [ "$RC" -eq 0 ]; then ok "SWARMERY_PHASE_DOC: naming the foreign doc drops ok.md's own protection"
else bad "SWARMERY_PHASE_DOC named-foreign: rc=$RC ($ERR)"; fi
ERR=$(payload "$OWN" Edit "$OWN/other/secret.go" | SWARMERY_PHASE_DOC="../ok.md" "$HOOK" 2>&1 >/dev/null); RC=$?
if [ "$RC" -eq 2 ]; then ok "SWARMERY_PHASE_DOC: a value containing .. is rejected outright (falls back to scanning)"
else bad "SWARMERY_PHASE_DOC traversal: rc=$RC ($ERR)"; fi

# ── unset SWARMERY_PHASE_DOC: a TRACKED doc guards nothing, untracked still does ──
TR=$(mkroot phasedoc-tracked -)
mkdir -p "$TR/.swarmery/plan"
cp "$FIX/ok.md" "$TR/.swarmery/plan/tracked.md"
printf '# Untracked foreign\n\n```yaml\nkind: guard\nprotected_paths:\n  - "untracked-only.go"\nstop_if: [x]\n```\n' > "$TR/.swarmery/plan/untracked.md"
: > "$TR/untracked-only.go"
(cd "$TR" && git init -q && git -c user.email=t@t.t -c user.name=t add .swarmery/plan/tracked.md \
  && git -c user.email=t@t.t -c user.name=t commit -q -m tracked) >/dev/null 2>&1
ERR=$(payload "$TR" Edit "$TR/pkg/trap_test.go" | "$HOOK" 2>&1 >/dev/null); RC=$?
if [ "$RC" -eq 0 ]; then ok "no SWARMERY_PHASE_DOC: a TRACKED doc guards nothing"
else bad "tracked doc still guarding: rc=$RC ($ERR)"; fi
ERR=$(payload "$TR" Edit "$TR/untracked-only.go" | "$HOOK" 2>&1 >/dev/null); RC=$?
if [ "$RC" -eq 2 ] && [[ "$ERR" == *"$READ_GREP_MSG"* ]]; then ok "no SWARMERY_PHASE_DOC: an untracked doc still guards"
else bad "untracked doc not guarding: rc=$RC ($ERR)"; fi
ERR=$(payload "$TR" Bash "rm .swarmery/plan/tracked.md" | "$HOOK" 2>&1 >/dev/null); RC=$?
if [ "$RC" -eq 2 ] && [[ "$ERR" == *"Read/Grep"* ]]; then ok "no SWARMERY_PHASE_DOC: the guard's own implicit globs still cover a tracked doc"
else bad "implicit glob on tracked doc: rc=$RC ($ERR)"; fi

# ── the branch mode: the document is the worktree's tracked specs/<id>/<doc>.md ──
# mkbranch <name> — a git checkout with no .swarmery/ whose specs/001-demo/
# holds ok.md as phase-2-export.md, its protected paths extended by specs/**/*
# (the shape a plan written for the lend mode carries).
mkbranch() {
  local r="$TMP/$1"
  mkdir -p "$r/specs/001-demo" "$r/pkg"
  : > "$r/pkg/trap_test.go"
  : > "$r/pkg/a.go"
  awk '{ print } /"scripts\/tests\/\*\*\/\*"/ { print "  - \"specs/**/*\"" }' "$FIX/ok.md" > "$r/specs/001-demo/phase-2-export.md"
  printf '# Plan\n' > "$r/specs/001-demo/README.md"
  printf '# Phase 1\n' > "$r/specs/001-demo/phase-1-core.md"
  git -C "$r" init -q
  printf '%s' "$r"
}
BDOC="specs/001-demo/phase-2-export.md"
# expect_branch <exit> <description> <json> [stderr substring] — expect_json
# with the branch-mode SWARMERY_PHASE_DOC.
expect_branch() {
  local want="$1" desc="$2"
  ERR=$(printf '%s' "$3" | SWARMERY_PHASE_DOC="$BDOC" "$HOOK" 2>&1 >/dev/null)
  RC=$?
  if [ "$RC" -ne "$want" ]; then bad "$desc (expected exit $want, got $RC: $ERR)"; return; fi
  if [ -n "${4:-}" ] && [[ "$ERR" != *"$4"* ]]; then bad "$desc (stderr lacks '$4': $ERR)"; return; fi
  ok "$desc"
}
B=$(mkbranch branch)
BD="$B/$BDOC"
expect_branch 2 "branch mode: the document's guard applies with nothing lent" \
  "$(payload "$B" Edit "$B/pkg/trap_test.go")" "$READ_GREP_MSG"
expect_branch 2 "branch mode: the root is found from a subdirectory" \
  "$(payload "$B/pkg" Edit "trap_test.go")" "$READ_GREP_MSG"
expect_branch 0 "branch mode: an unprotected file is allowed" \
  "$(payload "$B" Edit "$B/pkg/a.go")"
expect_branch 0 "branch mode: Edit ticks a criterion of the own document" \
  "$(edit_json "$B" "$BD" '- [ ] export works' '- [x] export works')"
expect_branch 0 "branch mode: Edit fills the Completion Report (relative path)" \
  "$(edit_json "$B" "$BDOC" '## Completion Report' $'## Completion Report\n\nShipped.')"
expect_branch 2 "branch mode: Edit that drops a protected glob of the own document" \
  "$(edit_json "$B" "$BD" $'  - "**/*_test.go"\n' '')" "$READ_GREP_MSG"
expect_branch 2 "branch mode: Edit that adds an allow entry" \
  "$(edit_json "$B" "$BD" 'stop_if:' $'allow:\n  - "pkg/trap_test.go"\nstop_if:')" "$READ_GREP_MSG"
expect_branch 2 "branch mode: Bash naming the own document stays blocked" \
  "$(payload "$B" Bash "sed -i '' s/x/y/ $BDOC")" "$READ_GREP_MSG"
expect_branch 2 "branch mode: a sibling phase doc stays protected" \
  "$(edit_json "$B" "$B/specs/001-demo/phase-1-core.md" '# Phase 1' '# Phase one')" "$READ_GREP_MSG"
expect_branch 0 "branch mode: Write of the plan's SUMMARY.md goes through" \
  "$(write_json "$B" "$B/specs/001-demo/SUMMARY.md" $'# Summary\n\nAll phases done.\n')"
expect_branch 2 "branch mode: Bash > redirect into SUMMARY.md stays blocked" \
  "$(payload "$B" Bash "printf done > specs/001-demo/SUMMARY.md")" "$READ_GREP_MSG"
expect_branch 2 "branch mode: another plan's SUMMARY.md is not opened" \
  "$(write_json "$B" "$B/specs/002-other/SUMMARY.md" 'x')" "$READ_GREP_MSG"
if grep -q $'\tpkg/trap_test.go\t' "$B/.swarmery/guard.log" 2>/dev/null; then ok "branch mode: a refusal is logged to guard.log"
else bad "branch mode: guard.log lacks the refusal: $(cat "$B/.swarmery/guard.log" 2>/dev/null)"; fi
run_hook "$(payload "$B" Edit "$B/pkg/trap_test.go")"
if [ "$RC" -eq 0 ]; then ok "branch mode: without SWARMERY_PHASE_DOC the checkout is outside any run"
else bad "branch mode without SWARMERY_PHASE_DOC: rc=$RC ($ERR)"; fi
for v in "specs/001-demo/../001-demo/phase-2-export.md" "specs/001-demo/SUMMARY.md" "/$BDOC" "specs/001-demo/sub/x.md"; do
  ERR=$(payload "$B" Edit "$B/pkg/trap_test.go" | SWARMERY_PHASE_DOC="$v" "$HOOK" 2>&1 >/dev/null); RC=$?
  if [ "$RC" -eq 0 ]; then ok "branch mode: SWARMERY_PHASE_DOC=$v names no document"
  else bad "branch mode: SWARMERY_PHASE_DOC=$v: rc=$RC ($ERR)"; fi
done
NG="$TMP/nogit"
mkdir -p "$NG/specs/001-demo" "$NG/pkg"
cp "$BD" "$NG/$BDOC"
: > "$NG/pkg/trap_test.go"
ERR=$(payload "$NG" Edit "$NG/pkg/trap_test.go" | SWARMERY_PHASE_DOC="$BDOC" "$HOOK" 2>&1 >/dev/null); RC=$?
if [ "$RC" -eq 0 ]; then ok "branch mode: a directory that is not a git checkout is no run root"
else bad "branch mode: non-git root: rc=$RC ($ERR)"; fi

# ── speed: a long heredoc stays far inside the 5 s hook timeout ───
big="cat > /tmp/out.txt <<'EOF'"$'\n'
i=0
while [ "$i" -lt 3000 ]; do big="$big word$i src/file$i.go"$'\n'; i=$((i + 1)); done
big="${big}EOF"
start=$SECONDS
run_hook "$(payload "$R" Bash "$big")"
took=$((SECONDS - start))
if [ "$RC" -eq 0 ] && [ "$took" -lt 5 ]; then ok "a 6000-token command is judged in ${took}s"
else bad "6000-token command: rc=$RC in ${took}s"; fi

# ── hooks.json: registered before protect-sensitive-files, with a timeout ──
HOOKS_JSON="$REPO/plugins/core/hooks/hooks.json"
entry=$(jq -c '[.hooks.PreToolUse[] | .hooks[] | .command] | index("${CLAUDE_PLUGIN_ROOT}/hooks/phase-guard.sh")' "$HOOKS_JSON")
psf=$(jq -c '[.hooks.PreToolUse[] | .hooks[] | .command] | index("${CLAUDE_PLUGIN_ROOT}/hooks/protect-sensitive-files.sh")' "$HOOKS_JSON")
reg=$(jq -r '.hooks.PreToolUse[] | select(any(.hooks[]; .command | endswith("/phase-guard.sh")))
  | "\(.matcher) \(.hooks[] | select(.command | endswith("/phase-guard.sh")) | .timeout)"' "$HOOKS_JSON")
case "$reg" in
  *Edit*Write*Bash*" 5")
    if [ "$entry" != "null" ] && [ "$psf" != "null" ] && [ "$entry" -lt "$psf" ]; then ok "hooks.json: Edit|Write|Bash, timeout 5, before protect-sensitive-files"
    else bad "hooks.json: phase-guard ($entry) must come before protect-sensitive-files ($psf)"; fi ;;
  *) bad "hooks.json registration: '$reg'" ;;
esac

printf 'phase-guard: %d passed, %d failed\n' "$pass" "$fail"
[ "$fail" -eq 0 ]
