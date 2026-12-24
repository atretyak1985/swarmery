package mdfence

import (
	"fmt"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// StopKind is the `kind:` value of the block an executor writes when one of its
// phase's stop triggers fires (verify-not-trust phase 10, D4/D28): instead of
// working around the obstacle, it stops and hands the operator two options.
//
//	```yaml
//	kind: stop
//	trigger: protected-path
//	reason: the fix needs pkg/export/writer_test.go, which the guard protects
//	paths:
//	  - pkg/export/writer_test.go
//	options:
//	  - id: allow-add-to-scope
//	    label: Let me edit the test
//	    consequence: the test changes with the code it covers
//	  - id: skip-test-change
//	    label: Leave the test alone
//	    consequence: the criterion about the writer stays open
//	```
//
// The block is read from the executor's FINAL output, not from the phase doc.
const StopKind = "stop"

// The closed trigger vocabulary. The list stays short by design: a trigger is a
// reason to stop and ask, and every new one is a new way to stall a run.
const (
	StopTriggerOutOfScope          = "out-of-scope"
	StopTriggerProtectedPath       = "protected-path"
	StopTriggerAccessError         = "access-error"
	StopTriggerCriterionImpossible = "criterion-impossible"
	// StopTriggerBudget is the daemon's own: a run it stopped at its dollar cap.
	// Not in StopTriggers, so an agent cannot declare it.
	StopTriggerBudget = "budget"
	// StopTriggerMergeConflict is the daemon's own: the autopilot's merge of the
	// phase's change request was refused because it conflicts with its base.
	// Not in StopTriggers, so an agent cannot declare it.
	StopTriggerMergeConflict = "merge-conflict"
)

// StopTriggers is the closed vocabulary, in the order the prompt lists it.
var StopTriggers = []string{
	StopTriggerOutOfScope, StopTriggerProtectedPath, StopTriggerAccessError, StopTriggerCriterionImpossible,
}

// StopOptionOther is the option id a free-text answer is recorded under. An
// executor cannot offer it: it is the operator's "neither of these".
const StopOptionOther = "other"

// StopOptionAccessRestored is the option id the daemon answers an access-error
// stop with once the operator has marked every one of its `needs:` done
// (phaserun.MarkNeed). It belongs to the daemon, like `other`: an executor that
// offers it has the option renamed and the block flagged stop_option_invalid.
const StopOptionAccessRestored = "access-restored"

// The daemon's own answers to a criterion-impossible stop (phaserun stopOptions):
// hand-over makes the stop's criteria [MANUAL] in place, split-off moves them
// into a new phase at the end of the plan. They act on the plan, so their label
// and consequence are the daemon's, and an executor that offers either id has
// the option renamed and the block flagged stop_option_invalid.
const (
	StopOptionHandOver = "hand-over"
	StopOptionSplitOff = "split-off"
)

// reservedStopOption reports whether id belongs to the daemon, never to an agent.
func reservedStopOption(id string) bool {
	switch id {
	case StopOptionOther, StopOptionAccessRestored, StopOptionHandOver, StopOptionSplitOff:
		return true
	}
	return false
}

// MaxStopCriteria is how many `criteria:` entries one stop may list; the rest
// are dropped and the block flagged stop_criteria_unmatched.
const MaxStopCriteria = 20

// Stop-block lints. A flagged block is still a stop: the run did stop and the
// operator still has to answer, so a contract slip is shown, never swallowed.
const (
	// LintStopTriggerUnknown: the trigger is missing or outside StopTriggers.
	LintStopTriggerUnknown = "stop_trigger_unknown"
	// LintStopOptionsCount: the block offers other than exactly two options.
	LintStopOptionsCount = "stop_options_count"
	// LintStopReasonMissing: the block gives no reason.
	LintStopReasonMissing = "stop_reason_missing"
	// LintStopOptionInvalid: an option has no id, an id that is not a bare token
	// (ValidOptionID), repeats an id, or uses a reserved id (reservedStopOption:
	// other, access-restored, hand-over, split-off); it was renamed so every
	// option stays answerable.
	LintStopOptionInvalid = "stop_option_invalid"
	// LintStopPathsRejected: one or more `paths:` entries were dropped — not a
	// literal repo-relative file path (LiteralRepoPath), or, once the daemon
	// checks it against the guard, under no protected glob. The executor is
	// untrusted: only what survives may reach the guard's `allow:` list.
	LintStopPathsRejected = "stop_paths_rejected"
	// LintStopNeedsInvalid: one or more `needs:` entries were dropped — a kind
	// outside StopNeedKinds, no label, a `command` on a kind other than login or
	// one that is too long, multi-line or carries a non-printable or format rune,
	// an external need without an https `ref`, an entry past MaxStopNeeds — or the
	// block carried `needs:` under a trigger other than access-error.
	LintStopNeedsInvalid = "stop_needs_invalid"
	// LintStopCriteriaUnmatched: one or more `criteria:` entries were dropped —
	// an entry past MaxStopCriteria, a list of the wrong shape, `criteria:` under
	// a trigger other than criterion-impossible, or (once the daemon checks it
	// against the phase doc) a text that names no open, unclassed criterion.
	LintStopCriteriaUnmatched = "stop_criteria_unmatched"
	// LintStopUnstructured: the run stopped without a readable `kind: stop`
	// block — a bare `PHASE BLOCKED:` line, a safeguard refusal, a block that did
	// not parse, or a question asked in prose — so the daemon synthesized the
	// stop (phaserun.synthesizeStop) and the agent offered no options of its own.
	// ParseStop never sets it.
	LintStopUnstructured = "stop_unstructured"
)

// stopLintOrder is the stable order Stop.Flags are reported in.
var stopLintOrder = []string{
	LintStopTriggerUnknown, LintStopOptionsCount, LintStopReasonMissing, LintStopOptionInvalid, LintStopPathsRejected,
	LintStopNeedsInvalid, LintStopCriteriaUnmatched, LintStopUnstructured,
}

// The kinds of thing an access-error stop may say the operator has to do.
const (
	// StopNeedLogin: the operator logs in somewhere (an SSO session, a CLI);
	// `command` may say how. The daemon never runs it.
	StopNeedLogin = "login"
	// StopNeedOperatorCheck: the operator checks something the executor cannot
	// reach (a production database, a console) and writes down what they saw.
	StopNeedOperatorCheck = "operator-check"
	// StopNeedExternal: something outside this phase has to happen first — a
	// change request elsewhere merged; `ref` is its https URL.
	StopNeedExternal = "external"
)

// StopNeedKinds is the closed `needs:` kind vocabulary.
var StopNeedKinds = []string{StopNeedLogin, StopNeedOperatorCheck, StopNeedExternal}

// Bounds of a stop's `needs:` list.
const (
	// MaxStopNeeds is how many needs one stop may list; the rest are dropped.
	MaxStopNeeds = 8
	// MaxStopNeedCommand bounds a login need's command, in characters.
	MaxStopNeedCommand = 300
)

// StopNeed is one thing an access-error stop says a human has to do before a
// re-run can get further: log in, check something by hand, or wait for an
// external change. The executor never receives the operator's credentials —
// the operator acts, and the next run learns what changed.
type StopNeed struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
	// Command is how to log in (kind login only): text for the operator to run
	// themself — the daemon never executes it.
	Command string `json:"command,omitempty"`
	// Ref is the external change's https URL (kind external only, required).
	Ref string `json:"ref,omitempty"`
}

// StopOption is one answer a stop block offers the operator.
type StopOption struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Consequence string `json:"consequence"`
}

// Stop is an executor's `kind: stop` block.
type Stop struct {
	Trigger string
	Reason  string
	Options []StopOption
	// Paths are the files a protected-path stop is about (optional): what an
	// allow answer may add to the guard's `allow:` list. Only literal
	// repo-relative file paths are kept (LiteralRepoPath); the rest are dropped
	// and flagged stop_paths_rejected.
	Paths []string
	// Needs are what an access-error stop says the operator has to do (optional,
	// at most MaxStopNeeds). Only valid entries are kept (vetStopNeed); the rest,
	// and any `needs:` under another trigger, are dropped and flagged
	// stop_needs_invalid.
	Needs []StopNeed
	// Criteria are the acceptance criteria a criterion-impossible stop says it
	// cannot close (optional, at most MaxStopCriteria): each the criterion's text
	// as the doc writes it, without the `- [ ] ` box, flattened onto one line.
	// The daemon matches them against the phase doc when it raises the decision
	// (phaserun.vetStopCriteria); entries past the cap, a list of the wrong shape
	// and `criteria:` under any other trigger are dropped and flagged
	// stop_criteria_unmatched.
	Criteria []string
	// Flags are the lints the block raised (Lint* constants), in a stable order.
	Flags []string
	// Line is the 1-based line of the block's opening fence in the output.
	Line int
}

// KnownStopTrigger reports whether trigger is in the closed vocabulary.
func KnownStopTrigger(trigger string) bool {
	for _, t := range StopTriggers {
		if t == trigger {
			return true
		}
	}
	return false
}

// ParseStop reads the LAST `kind: stop` yaml block of an executor's output — the
// last one, because it is the executor's final word on why it stopped.
//
// No block returns (nil, nil). A block that is not valid yaml, is not a mapping,
// or holds `options` / `paths` of the wrong shape returns a *ParseError
// (ErrUnparsable, with the output line). Everything softer is a flag on a parsed
// block: an unknown or missing trigger (stop_trigger_unknown — the trigger is
// kept, flattened), a count of options other than two (stop_options_count), a
// missing reason (stop_reason_missing), an option without an id, with an id that
// is not a bare token, with a repeated id or with a reserved id — `other`,
// `access-restored`, `hand-over`, `split-off` (stop_option_invalid — renamed
// option-<n>), a `paths:` entry that is not a literal repo-relative file path as
// written (stop_paths_rejected — dropped), a `needs:` entry that fails
// vetStopNeed or any `needs:` under a trigger other than access-error
// (stop_needs_invalid — dropped), a `criteria:` entry past MaxStopCriteria, a
// `criteria:` list of the wrong shape or under a trigger other than
// criterion-impossible (stop_criteria_unmatched — dropped).
//
// The block is written by the executor, which is untrusted, and its scalars end
// up in the phase doc and in the next run's prompt: every scalar returned is
// flattened onto one line (flatScalar), and the trigger and option ids — the
// tokens printed bare — lose their backticks too (token).
//
// A block that fails to parse is retried once with every unquoted `criteria:` /
// `paths:` list item wrapped as a yaml double-quoted scalar (requoteStopLists):
// an executor copies criterion text verbatim, and a ": " inside it turns the
// item into a nested mapping yaml rejects. If that is not enough, the one-line
// free-text values (`reason:`, an option's `label:` / `consequence:`) are quoted
// the same way (requoteStopText). A block that is still broken after both
// reports the FIRST parse's error — the one at the agent's own text.
func ParseStop(output string) (*Stop, error) {
	blocks := kindBlocks(output, StopKind)
	if len(blocks) == 0 {
		return nil, nil
	}
	b := blocks[len(blocks)-1]
	st, err := parseStopBlock(b)
	if err == nil {
		return st, nil
	}
	content := b.Content
	for _, requote := range []func(string) (string, bool){requoteStopLists, requoteStopText} {
		fixed, changed := requote(content)
		if !changed {
			continue
		}
		content = fixed
		rb := b
		rb.Content = content
		if st2, err2 := parseStopBlock(rb); err2 == nil {
			return st2, nil
		}
	}
	return nil, err
}

// stopTextKeyRe matches a one-line free-text value of the block: the top-level
// `reason:` and an option's or a need's `label:` / `consequence:` / `command:`,
// with the indent and an optional list dash in front.
var stopTextKeyRe = regexp.MustCompile(`^(\s*(?:-\s+)?(?:reason|label|consequence|command):)\s+(.*?)\s*$`)

// requoteStopText rewrites a stop block body so every unquoted one-line value of
// a free-text key (stopTextKeyRe) becomes a yaml double-quoted scalar. It reports
// whether anything changed. An executor writes those values as prose, and prose
// holding ": " (`closes with "STAGE SAVED: <dir>"`) or " #" is not a plain yaml
// scalar. Block scalars (`|`, `>`) and already quoted values are left alone.
func requoteStopText(content string) (string, bool) {
	lines := strings.Split(content, "\n")
	changed := false
	for i, line := range lines {
		m := stopTextKeyRe.FindStringSubmatch(strings.TrimRight(line, " \t\r"))
		if m == nil {
			continue
		}
		v := m[2]
		if v == "" || strings.ContainsAny(v[:1], "\"'|>") {
			continue
		}
		lines[i] = m[1] + ` "` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(v) + `"`
		changed = true
	}
	return strings.Join(lines, "\n"), changed
}

// stopListKeyRe matches a top-level `criteria:` or `paths:` key opening a block
// list (nothing after the colon but an optional comment).
var stopListKeyRe = regexp.MustCompile(`^(criteria|paths):\s*(#.*)?$`)

// stopListItemRe matches a block-list item: indent, "- ", the text.
var stopListItemRe = regexp.MustCompile(`^(\s*)-\s+(.*?)\s*$`)

// requoteStopLists rewrites a stop block body so every item of a top-level
// `criteria:` / `paths:` block list that is not already quoted becomes a yaml
// double-quoted scalar (backslash and double quote escaped). It reports whether
// anything changed. Only those two lists are touched: their items are free text
// the agent copies, everything else in the block has a fixed shape.
func requoteStopLists(content string) (string, bool) {
	lines := strings.Split(content, "\n")
	inList, changed := false, false
	for i, line := range lines {
		trimmed := strings.TrimRight(line, " \t\r")
		if stopListKeyRe.MatchString(trimmed) {
			inList = true
			continue
		}
		if trimmed == "" {
			continue
		}
		if line[0] != ' ' && line[0] != '\t' && line[0] != '-' {
			inList = false // the next top-level key ends the list
			continue
		}
		if !inList {
			continue
		}
		m := stopListItemRe.FindStringSubmatch(trimmed)
		if m == nil {
			continue
		}
		item := m[2]
		if item == "" || item[0] == '"' || item[0] == '\'' {
			continue
		}
		q := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(item)
		lines[i] = m[1] + `- "` + q + `"`
		changed = true
	}
	return strings.Join(lines, "\n"), changed
}

// parseStopBlock is ParseStop's reading of one block, without the re-quote retry.
func parseStopBlock(b Block) (*Stop, error) {
	m, perr := decodeMapping(b)
	if perr != nil {
		return nil, perr
	}
	keys := mappingKeys(m)
	st := &Stop{Line: b.Start + 1}
	flags := map[string]bool{}

	st.Trigger, _ = scalar(keys["trigger"])
	st.Trigger = strings.ToLower(token(st.Trigger))
	if !KnownStopTrigger(st.Trigger) {
		flags[LintStopTriggerUnknown] = true
	}
	st.Reason, _ = scalar(keys["reason"])
	st.Reason = flatScalar(st.Reason)
	if st.Reason == "" {
		flags[LintStopReasonMissing] = true
	}
	paths, perr := stringList(b, "paths", keys["paths"])
	if perr != nil {
		return nil, perr
	}
	for _, p := range paths {
		// Vetted as written, never flattened first: a path the agent wrote with a
		// newline in it is not the file the flattened spelling names.
		if LiteralRepoPath(p) {
			st.Paths = append(st.Paths, p)
		} else {
			flags[LintStopPathsRejected] = true
		}
	}

	needs, perr := mapList(b, "needs", keys["needs"])
	if perr != nil {
		return nil, perr
	}
	if len(needs) > 0 && st.Trigger != StopTriggerAccessError {
		flags[LintStopNeedsInvalid] = true
		needs = nil
	}
	for _, it := range needs {
		n, ok := vetStopNeed(it)
		if !ok || len(st.Needs) == MaxStopNeeds {
			flags[LintStopNeedsInvalid] = true
			continue
		}
		st.Needs = append(st.Needs, n)
	}

	st.Criteria, flags[LintStopCriteriaUnmatched] = stopCriteria(b, keys["criteria"], st.Trigger)

	items, perr := mapList(b, "options", keys["options"])
	if perr != nil {
		return nil, perr
	}
	seen := map[string]bool{}
	for i, it := range items {
		o := StopOption{
			ID:          strings.ToLower(token(it.str("id"))),
			Label:       flatScalar(it.str("label")),
			Consequence: flatScalar(it.str("consequence")),
		}
		if !ValidOptionID(o.ID) || reservedStopOption(o.ID) || seen[o.ID] {
			flags[LintStopOptionInvalid] = true
			o.ID = fmt.Sprintf("option-%d", i+1)
			for seen[o.ID] {
				o.ID += "x"
			}
		}
		seen[o.ID] = true
		if o.Label == "" {
			o.Label = o.ID
		}
		st.Options = append(st.Options, o)
	}
	if len(st.Options) != 2 {
		flags[LintStopOptionsCount] = true
	}
	for _, f := range stopLintOrder {
		if flags[f] {
			st.Flags = append(st.Flags, f)
		}
	}
	return st, nil
}

// stopCriteria reads a stop's optional `criteria:` list: every entry flattened
// onto one line, at most MaxStopCriteria of them, repeats dropped. Unlike
// `paths:` and `options:`, a list of the wrong shape does not make the block
// unparsable — the criteria only narrow what a hand-over or split-off acts on,
// and without them the daemon falls back to every open executable criterion —
// so it is dropped and reported as dropped=true, as are entries past the cap and
// a list under any trigger other than criterion-impossible.
func stopCriteria(b Block, n *yaml.Node, trigger string) (criteria []string, dropped bool) {
	list, perr := stringList(b, "criteria", n)
	if perr != nil {
		return nil, true
	}
	if len(list) > 0 && trigger != StopTriggerCriterionImpossible {
		return nil, true
	}
	seen := map[string]bool{}
	for _, c := range list {
		c = flatScalar(c)
		if c == "" || seen[c] {
			continue
		}
		if len(criteria) == MaxStopCriteria {
			dropped = true
			break
		}
		seen[c] = true
		criteria = append(criteria, c)
	}
	return criteria, dropped
}

// vetStopNeed reads one `needs:` entry. The executor is untrusted and every
// field ends up in the phase doc, the dashboard and the next prompt: the kind is
// a bare token from StopNeedKinds, the label is required, and every scalar is
// flattened onto one line. A command is allowed on a login need only and is
// vetted as written — one line, at most MaxStopNeedCommand characters, every
// rune printable and none a format rune (Cf: zero-width, bidi overrides) — so
// what the operator reads is exactly what they would run. An external need
// requires an https URL ref; any other kind carrying a ref is invalid too.
func vetStopNeed(it mapItem) (StopNeed, bool) {
	n := StopNeed{
		Kind:  strings.ToLower(token(it.str("kind"))),
		Label: flatScalar(it.str("label")),
	}
	if !slices.Contains(StopNeedKinds, n.Kind) || n.Label == "" {
		return StopNeed{}, false
	}
	command, ref := it.str("command"), it.str("ref")
	if command != "" {
		if n.Kind != StopNeedLogin || !oneLinePrintable(command) || utf8.RuneCountInString(command) > MaxStopNeedCommand {
			return StopNeed{}, false
		}
		n.Command = strings.TrimSpace(command)
	}
	switch {
	case n.Kind == StopNeedExternal:
		if !httpsURL(ref) {
			return StopNeed{}, false
		}
		n.Ref = ref
	case ref != "":
		return StopNeed{}, false
	}
	return n, true
}

// oneLinePrintable reports whether s is valid UTF-8 on one line with every rune
// printable (unicode.IsPrint, which also rejects tabs and the line separators)
// and none a format rune.
func oneLinePrintable(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if !unicode.IsPrint(r) || unicode.Is(unicode.Cf, r) {
			return false
		}
	}
	return true
}

// httpsURL reports whether s is an absolute https URL with a host, written as
// one printable line without spaces or backticks (it is printed as a link).
func httpsURL(s string) bool {
	if !oneLinePrintable(s) || strings.ContainsAny(s, " `<>\"") || len(s) > 2048 {
		return false
	}
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil
}

// maxOptionIDLen bounds an option id; ids are short tokens, not sentences.
const maxOptionIDLen = 64

// ValidOptionID reports whether id is a bare option token: a lower-case letter
// or digit, then letters, digits, `.`, `_` or `-`. The daemon reads the chosen
// id back out of the recorded answer (`<id>` or `<id> — <note>`), so an id that
// could carry a space or a dash sequence would let an option that is not
// allow-add-to-scope read back as one.
func ValidOptionID(id string) bool {
	if id == "" || len(id) > maxOptionIDLen {
		return false
	}
	for i, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
		case i > 0 && (r == '.' || r == '_' || r == '-'):
		default:
			return false
		}
	}
	return true
}

// flatScalar puts s on one line: every run of whitespace — newlines, carriage
// returns, tabs, the Unicode line and paragraph separators — becomes one space.
func flatScalar(s string) string { return strings.Join(strings.Fields(s), " ") }

// token is a bare token (a trigger, an option id) flattened and without
// backticks, so it can neither break a line nor open a code span or a fence.
func token(s string) string { return flatScalar(strings.ReplaceAll(s, "`", "")) }

// LiteralRepoPath reports whether p names one file literally, relative to the
// repository root — the only kind of agent-supplied path that may become an
// entry of a guard's `allow:` list, where entries act as globs. It rejects an
// empty path, glob metacharacters (`*` `?` `[` `]` `{` `}`, and bash's extglob
// openers `+(` `@(` `!(`), a leading `/`, a `..` segment, a backslash, a path
// not in clean form (`./x`, `a//b`, or a trailing `/`, which a guard reads as a
// whole directory), and anything under `.swarmery` — the guard's own inputs,
// never on offer (letter case ignored, as the hook does).
//
// It also rejects invalid UTF-8 and every rune that is not printable
// (unicode.IsPrint: control characters, non-ASCII spaces, the line and
// paragraph separators) or is a format rune (category Cf: zero-width spaces
// and joiners, the bidi embeddings and overrides U+202A–U+202E, the isolates
// U+2066–U+2069). Such a path would make the hook's guard parser fail closed
// on every call, and a bidi override could make the "releases" line the
// operator reads spell a different file than the one released.
//
// Whether the path names a FILE rather than a directory is not knowable from
// the string: the daemon checks that against the run's worktree and changed
// files before an entry is stored or offered (phaserun.vetAllowPaths).
func LiteralRepoPath(p string) bool {
	if p == "" || strings.TrimSpace(p) != p || strings.ContainsAny(p, "*?[]{}\\") || strings.HasPrefix(p, "/") ||
		!utf8.ValidString(p) {
		return false
	}
	for _, opener := range []string{"+(", "@(", "!("} {
		if strings.Contains(p, opener) {
			return false
		}
	}
	for _, r := range p {
		if !unicode.IsPrint(r) || unicode.Is(unicode.Cf, r) {
			return false
		}
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." {
			return false
		}
	}
	if p == "." || path.Clean(p) != p {
		return false
	}
	return !strings.HasPrefix(strings.ToLower(p), ".swarmery")
}

// OptionIDs are the ids of the block's options, in order.
func (s *Stop) OptionIDs() []string {
	out := make([]string, 0, len(s.Options))
	for _, o := range s.Options {
		out = append(out, o.ID)
	}
	return out
}
