package proflabel

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"runtime/pprof"
	"strings"
	"testing"
	"time"
)

func TestGoRunsUnderTheSubsystemLabel(t *testing.T) {
	got := make(chan string, 1)
	Go("ingest", func(ctx context.Context) {
		v, _ := pprof.Label(ctx, Key)
		got <- v
	})
	select {
	case v := <-got:
		if v != "ingest" {
			t.Errorf("label = %q, want ingest", v)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Go never ran fn")
	}
}

// The label is set on the goroutine itself (pprof.Do), so a CPU profile
// attributes the loop AND every goroutine it starts to the subsystem — the
// goroutine profile shows the labels the profiler would record.
func TestGoLabelsTheGoroutineAndItsChildren(t *testing.T) {
	release := make(chan struct{})
	started := make(chan struct{}, 2)
	Go("proflabel-test-subsys", func(ctx context.Context) {
		go func() {
			started <- struct{}{}
			<-release
		}()
		started <- struct{}{}
		<-release
	})
	defer close(release)
	<-started
	<-started

	var buf bytes.Buffer
	if err := pprof.Lookup("goroutine").WriteTo(&buf, 1); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(buf.String(), `"subsystem":"proflabel-test-subsys"`); n < 2 {
		t.Errorf("goroutine profile carries the label on %d goroutine groups, want ≥ 2 (the loop and its child)\n%s",
			n, buf.String())
	}
}

func TestRunIsSynchronousAndLabelled(t *testing.T) {
	var got string
	Run(context.Background(), "sweep", func(ctx context.Context) {
		got = Of(ctx)
	})
	if got != "sweep" {
		t.Errorf("Of(ctx) inside Run = %q, want sweep", got)
	}
	if Of(context.Background()) != "" {
		t.Error("Of(background) is not empty")
	}
}

func TestMiddlewareLabelsEveryRequest(t *testing.T) {
	var got string
	h := Middleware("api", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = Of(r.Context())
		w.WriteHeader(http.StatusTeapot)
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/sessions", nil))
	if rec.Code != http.StatusTeapot {
		t.Errorf("status = %d, want the inner handler's 418", rec.Code)
	}
	if got != "api" {
		t.Errorf("label in handler = %q, want api", got)
	}
}
