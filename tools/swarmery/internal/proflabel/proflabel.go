// Package proflabel attributes the daemon's CPU to its subsystems.
//
// Each long-running loop the daemon starts runs inside
// pprof.Do(ctx, pprof.Labels("subsystem", name), …): the label is set on the
// goroutine itself, so every CPU-profile sample taken while it — or any
// goroutine it starts — is on the CPU carries the subsystem's name. API
// requests are labelled the same way by Middleware. A profile then splits the
// daemon's cost per subsystem (`go tool pprof -tags`, internal/loadsim).
//
// Labels cost nothing when no profile is being taken.
package proflabel

import (
	"context"
	"net/http"
	"runtime/pprof"
)

// Key is the pprof label every subsystem is recorded under.
const Key = "subsystem"

// Go starts fn on a new goroutine labelled subsystem=name. fn receives a
// context carrying the label.
func Go(name string, fn func(ctx context.Context)) {
	go Run(context.Background(), name, fn)
}

// Run runs fn on the calling goroutine labelled subsystem=name, restoring the
// goroutine's previous labels when fn returns.
func Run(ctx context.Context, name string, fn func(ctx context.Context)) {
	pprof.Do(ctx, pprof.Labels(Key, name), fn)
}

// Of is the subsystem label ctx carries, "" when none.
func Of(ctx context.Context) string {
	v, _ := pprof.Label(ctx, Key)
	return v
}

// Middleware labels every request next serves subsystem=name — the handler,
// and any goroutine it starts (a WebSocket's reader and writer included).
func Middleware(name string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pprof.Do(r.Context(), pprof.Labels(Key, name), func(ctx context.Context) {
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	})
}
