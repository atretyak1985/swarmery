package loadsim

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// LiveLineBytes is the mean transcript line of the live 8-run window the plan
// starts from (2026-12-10 22:49–23:00Z): 3 228 lines, 11.68 MB across the
// eight runs' main and subagent transcripts — 3 619 B a line, against ≈ 820 B
// in the largest fixture. Nearly all of the gap is tool output (file
// contents, command output), which ingest redacts, decodes and stores.
const LiveLineBytes = 3619

// padSource is the filler a padded tool result carries: Read-tool shaped
// source lines, so redaction, JSON decoding and FTS see ordinary code text.
const padSource = `func (s *Store) ListSessions(ctx context.Context, f Filter) ([]Session, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, project, started_at FROM sessions WHERE project = ? ORDER BY started_at DESC LIMIT ?", f.Project, f.Limit)
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}
	defer rows.Close()
	var out []Session
	for rows.Next() {
		var x Session
		if err := rows.Scan(&x.ID, &x.Project, &x.StartedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
`

// filler returns n bytes of numbered source lines ("  12→…", the Read
// tool's shape).
func filler(n int) string {
	if n <= 0 {
		return ""
	}
	var b strings.Builder
	b.Grow(n + 128)
	src := strings.Split(strings.TrimSuffix(padSource, "\n"), "\n")
	for i := 0; b.Len() < n; i++ {
		fmt.Fprintf(&b, "%6d→%s\n", i+1, src[i%len(src)])
	}
	return b.String()[:n]
}

// PadTo returns a copy of t whose tool-result lines carry extra tool output,
// so the template's mean line is about meanBytes. Each tool result grows in
// both places Claude Code writes it — the message's tool_result block and the
// toolUseResult payload (file.content, originalFile, content, stdout, or the
// bare string) — half and half. A template already at or above meanBytes, or
// without tool results, comes back as is.
func (t *Template) PadTo(meanBytes int) (*Template, error) {
	if t == nil || meanBytes <= 0 {
		return t, nil
	}
	total, tools := 0, []int{}
	for i, l := range t.Lines {
		total += len(l)
		if bytes.Contains(l, []byte(`"toolUseResult"`)) && bytes.Contains(l, []byte(`"tool_result"`)) {
			tools = append(tools, i)
		}
	}
	deficit := meanBytes*len(t.Lines) - total
	if deficit <= 0 || len(tools) == 0 {
		return t, nil
	}
	per := deficit / len(tools)
	out := *t
	out.Lines = append([][]byte(nil), t.Lines...)
	for _, i := range tools {
		padded, err := padToolLine(t.Lines[i], per)
		if err != nil {
			return nil, fmt.Errorf("loadsim: pad %s line %d: %w", t.Name, i+1, err)
		}
		out.Lines[i] = padded
	}
	return &out, nil
}

// meanLine is a template's mean line in bytes (0 for none).
func meanLine(t *Template) float64 {
	if t == nil || len(t.Lines) == 0 {
		return 0
	}
	n := 0
	for _, l := range t.Lines {
		n += len(l)
	}
	return float64(n) / float64(len(t.Lines))
}

// padToolLine grows one tool-result line by about n bytes.
func padToolLine(line []byte, n int) ([]byte, error) {
	var obj map[string]any
	if err := json.Unmarshal(line, &obj); err != nil {
		return nil, err
	}
	half := n / 2
	inResult := growToolUseResult(obj, filler(half))
	msg, _ := obj["message"].(map[string]any)
	blocks, _ := msg["content"].([]any)
	grown := false
	for _, b := range blocks {
		blk, _ := b.(map[string]any)
		if blk["type"] != "tool_result" {
			continue
		}
		extra := half
		if !inResult {
			extra = n
		}
		switch c := blk["content"].(type) {
		case string:
			blk["content"] = c + "\n" + filler(extra)
			grown = true
		case []any:
			blk["content"] = append(c, map[string]any{"type": "text", "text": filler(extra)})
			grown = true
		}
		break
	}
	if !grown && !inResult {
		return line, nil
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(obj); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// growToolUseResult appends pad to the toolUseResult field that holds the
// tool's output and reports whether one did.
func growToolUseResult(obj map[string]any, pad string) bool {
	switch r := obj["toolUseResult"].(type) {
	case string:
		obj["toolUseResult"] = r + "\n" + pad
		return true
	case map[string]any:
		if f, ok := r["file"].(map[string]any); ok {
			if s, ok := f["content"].(string); ok {
				f["content"] = s + "\n" + pad
				return true
			}
		}
		for _, k := range []string{"originalFile", "content", "stdout"} {
			if s, ok := r[k].(string); ok {
				r[k] = s + "\n" + pad
				return true
			}
		}
	}
	return false
}
