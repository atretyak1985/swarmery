package settings

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// Links to where project- and phase-scope settings are edited. Both scopes are
// catalogued read-only: a project key is edited in Project settings (the form
// rendered from plugins/core/requirements.json), a phase row in the phase doc.
const (
	ProjectLinkPrefix = "project-settings#"
	PhaseLink         = "plan-format#header-rows"
)

// requirementsDoc is the slice of plugins/core/requirements.json this package
// reads. Decoding is lenient on purpose: an unknown field is not an error.
type requirementsDoc struct {
	ProjectConfig []struct {
		Key    string `json:"key"`
		Title  string `json:"title"`
		Why    string `json:"why"`
		Schema struct {
			Type    string          `json:"type"`
			Default json.RawMessage `json:"default"`
			Enum    []any           `json:"enum"`
		} `json:"schema"`
	} `json:"projectConfig"`
}

// ProjectSpecs builds the project-scope specs from the bytes of
// plugins/core/requirements.json: one per `projectConfig` entry, in file
// order, read-only and linked to Project settings. Malformed JSON yields nil —
// the caller renders "no project settings" rather than failing.
func ProjectSpecs(requirementsJSON []byte) []Spec {
	var d requirementsDoc
	if err := json.Unmarshal(requirementsJSON, &d); err != nil {
		return nil
	}
	var out []Spec
	for _, e := range d.ProjectConfig {
		if strings.TrimSpace(e.Key) == "" {
			continue
		}
		s := Spec{
			Env:         e.Key,
			Group:       "project",
			Type:        schemaType(e.Schema.Type, len(e.Schema.Enum) > 0),
			Default:     rawDefault(e.Schema.Default),
			Description: joinSentence(e.Title, firstSentence(e.Why)),
			Reload:      ReloadLive,
			Scope:       ScopeProject,
			Link:        ProjectLinkPrefix + e.Key,
		}
		for _, v := range e.Schema.Enum {
			s.Enum = append(s.Enum, fmt.Sprint(v))
		}
		out = append(out, s)
	}
	return out
}

// schemaType maps a JSON-schema type onto the registry's vocabulary. An object
// (a block of nested keys) is TypeObject: the registry describes the key,
// Project settings edits its fields.
func schemaType(t string, hasEnum bool) string {
	if hasEnum {
		return TypeEnum
	}
	switch t {
	case "boolean":
		return TypeBool
	case "integer":
		return TypeInt
	case "number":
		return TypeFloat
	case "array":
		return TypeList
	case "object":
		return TypeObject
	default:
		return TypeString
	}
}

func rawDefault(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return string(raw)
}

func joinSentence(title, why string) string {
	title, why = strings.TrimSpace(title), strings.TrimSpace(why)
	switch {
	case title == "":
		return why
	case why == "":
		return title
	default:
		return strings.TrimRight(title, ".") + ": " + why
	}
}

var (
	// headerRowsHeading is the header line of plan-format.md's header-rows table.
	headerRowsHeading = regexp.MustCompile(`^\|\s*Row\s*\|\s*Values\s*\|\s*Meaning\s*\|\s*Default\s*\|\s*$`)
	// rowName is a phase-doc header row as the table spells it: `**TDD:**`.
	rowName = regexp.MustCompile("^`(\\*\\*[^`]+:\\*\\*)`$")
	// backticked picks every `value` out of the Values column.
	backticked = regexp.MustCompile("`([^`]+)`")
	// enumCell is a Values column made only of backticked values joined by
	// `\|` (`on` \| `off`); anything else (`workers=<n>` and/or …) is prose.
	enumCell = regexp.MustCompile("^`[^`]+`(\\s*\\\\\\|\\s*`[^`]+`)+$")
	// missingMeans finds the stated default: "A missing value means `off`",
	// "A missing or unrecognized value means `off`".
	missingMeans = regexp.MustCompile("[Mm]issing[^.]*?value means `([^`]+)`")
)

// PhaseSpecs builds the phase-scope specs from the bytes of
// plugins/core/skills/workspace-plans/resources/plan-format.md: one per row of
// the header-rows table (`| Row | Values | Meaning | Default |`), read-only and
// linked to the plan format. Values joined by `\|` become an enum; Default is
// the value the Meaning column says a missing row means ("" when it says none);
// Description is the Meaning column's first sentence.
func PhaseSpecs(planFormatMD []byte) []Spec {
	lines := strings.Split(string(planFormatMD), "\n")
	start := -1
	for i, l := range lines {
		if headerRowsHeading.MatchString(strings.TrimSpace(l)) {
			start = i
			break
		}
	}
	if start < 0 {
		return nil
	}
	var out []Spec
	for _, l := range lines[start+1:] {
		l = strings.TrimSpace(l)
		if !strings.HasPrefix(l, "|") {
			break
		}
		cells := splitRow(l)
		if len(cells) < 4 {
			continue
		}
		m := rowName.FindStringSubmatch(cells[0])
		if m == nil {
			continue // the |---| separator, or a row that is not a header row
		}
		s := Spec{
			Env:         m[1],
			Group:       "phase header",
			Type:        TypeString,
			Description: firstSentence(cells[2]),
			Reload:      ReloadLive,
			Scope:       ScopePhase,
			Link:        PhaseLink,
		}
		if enumCell.MatchString(cells[1]) {
			for _, v := range backticked.FindAllStringSubmatch(cells[1], -1) {
				s.Enum = append(s.Enum, v[1])
			}
			if len(s.Enum) > 0 {
				s.Type = TypeEnum
			}
		}
		if d := missingMeans.FindStringSubmatch(cells[2]); d != nil {
			s.Default = d[1]
		}
		out = append(out, s)
	}
	return out
}

// splitRow splits a markdown table row on unescaped pipes.
func splitRow(l string) []string {
	l = strings.TrimSuffix(strings.TrimPrefix(l, "|"), "|")
	var cells []string
	var b strings.Builder
	for i := 0; i < len(l); i++ {
		if l[i] == '\\' && i+1 < len(l) && l[i+1] == '|' {
			b.WriteString(`\|`)
			i++
			continue
		}
		if l[i] == '|' {
			cells = append(cells, strings.TrimSpace(b.String()))
			b.Reset()
			continue
		}
		b.WriteByte(l[i])
	}
	return append(cells, strings.TrimSpace(b.String()))
}

// firstSentence cuts at the first ". " outside backticks.
func firstSentence(s string) string {
	inTick := false
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '`':
			inTick = !inTick
		case '.':
			if !inTick && (i+1 == len(s) || s[i+1] == ' ') {
				return s[:i+1]
			}
		}
	}
	return s
}
