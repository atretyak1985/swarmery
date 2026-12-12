package loadsim

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"time"
)

// IngestedLines counts the complete lines the daemon has read from paths. Its
// persisted byte offset per transcript (file_offsets) bounds the prefix it has
// consumed — the tailer only ever advances past whole lines — so every '\n' in
// that prefix is one ingested line. A transcript it never saw counts 0.
func IngestedLines(db *sql.DB, paths []string) (int64, error) {
	var total int64
	for _, path := range paths {
		var off int64
		err := db.QueryRow(`SELECT byte_offset FROM file_offsets WHERE file_path = ?`, path).Scan(&off)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return 0, fmt.Errorf("loadsim: offset of %s: %w", path, err)
		}
		n, err := countLines(path, off)
		if err != nil {
			return 0, err
		}
		total += n
	}
	return total, nil
}

// countLines counts '\n' in the first limit bytes of path.
func countLines(path string, limit int64) (int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, fmt.Errorf("loadsim: %w", err)
	}
	defer f.Close()
	var n int64
	buf := make([]byte, 64<<10)
	r := io.LimitReader(f, limit)
	for {
		k, err := r.Read(buf)
		n += int64(bytes.Count(buf[:k], []byte{'\n'}))
		if err == io.EOF {
			return n, nil
		}
		if err != nil {
			return 0, fmt.Errorf("loadsim: read %s: %w", path, err)
		}
	}
}

// awaitIngested polls IngestedLines until it reaches want or settle passes,
// and returns the last count. The writers have stopped by then, so the gap
// the poll waits out is the daemon's own pickup lag (fsnotify flush, or the
// rescan net for a dropped event), not new lines.
func awaitIngested(ctx context.Context, db *sql.DB, paths []string, want int64, settle time.Duration) (int64, time.Duration, error) {
	start := time.Now()
	for {
		got, err := IngestedLines(db, paths)
		if err != nil || got >= want || time.Since(start) >= settle {
			return got, time.Since(start), err
		}
		if err := sleepCtx(ctx, 500*time.Millisecond); err != nil {
			return got, time.Since(start), err
		}
	}
}

// transcriptPaths lists every transcript the sessions write.
func transcriptPaths(ss []*Session) []string {
	var out []string
	for _, s := range ss {
		out = append(out, s.MainPath())
		if s.Subagent != nil && len(s.Subagent.Lines) > 0 {
			out = append(out, s.SubagentPath())
		}
	}
	return out
}
