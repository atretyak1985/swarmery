// Command genprofile writes the CPU-profile fixture the loadsim share tests
// read (testdata/labeled-cpu.pprof): three goroutines burn CPU for a few
// seconds under known pprof labels —
//
//   - subsystem=ingest: a plain arithmetic spin (no sqlite, no allocation);
//   - subsystem=api: modernc.org/sqlite evaluating a recursive CTE;
//   - no label at all: an allocation loop, so the GC shows up.
//
// It lives under testdata so `go test ./...` and `go vet ./...` never build it.
// Regenerate (then refresh the expected numbers in report_test.go with
// `go tool pprof -tags` / `-raw`) from tools/swarmery:
//
//	go run ./internal/loadsim/testdata/genprofile internal/loadsim/testdata/labeled-cpu.pprof
package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"runtime/pprof"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

var sink any

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: genprofile <out.pprof>")
		os.Exit(2)
	}
	f, err := os.Create(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer f.Close()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer db.Close()
	if err := pprof.StartCPUProfile(f); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	deadline := time.Now().Add(3 * time.Second)
	var wg sync.WaitGroup
	wg.Add(3)
	go pprof.Do(context.Background(), pprof.Labels("subsystem", "ingest"), func(context.Context) {
		defer wg.Done()
		x := uint64(1)
		for time.Now().Before(deadline) {
			for i := 0; i < 1_000_000; i++ {
				x = x*6364136223846793005 + 1442695040888963407
			}
		}
		sink = x
	})
	go pprof.Do(context.Background(), pprof.Labels("subsystem", "api"), func(context.Context) {
		defer wg.Done()
		for time.Now().Before(deadline) {
			var n int64
			if err := db.QueryRow(`WITH RECURSIVE c(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM c WHERE x < 200000)
				SELECT SUM(x) FROM c`).Scan(&n); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
		}
	})
	go func() {
		defer wg.Done()
		for time.Now().Before(deadline) {
			buf := make([][]byte, 0, 256)
			for i := 0; i < 256; i++ {
				buf = append(buf, make([]byte, 256))
			}
			sink = buf
			time.Sleep(200 * time.Microsecond)
		}
	}()
	wg.Wait()
	pprof.StopCPUProfile()
}
