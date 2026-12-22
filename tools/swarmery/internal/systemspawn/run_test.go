package systemspawn

// Run's contract: stdout comes back verbatim on success, and on failure the
// error quotes BOTH streams — the CLI reports some failures on stdout and exits
// 1 with an empty stderr, so an error built from stderr alone is "exit status 1;
// stderr:" and the reason is gone.

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// stub writes an executable shell script and returns its path.
func stub(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatalf("write stub: %v", err)
	}
	return path
}

func TestRunReturnsStdoutAndFeedsPrompt(t *testing.T) {
	bin := stub(t, `printf 'got:'; cat`)
	out, err := Run(context.Background(), exec.Command(bin), "hello")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if out != "got:hello" {
		t.Errorf("stdout = %q, want %q", out, "got:hello")
	}
}

// The regression: a failure reported on stdout with an empty stderr.
func TestRunFoldsStdoutIntoTheError(t *testing.T) {
	bin := stub(t, `echo 'Not logged in. Please run /login'; exit 1`)
	_, err := Run(context.Background(), exec.Command(bin), "p")
	if err == nil {
		t.Fatal("want an error for exit status 1")
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Errorf("error should wrap *exec.ExitError, got %T: %v", err, err)
	}
	msg := err.Error()
	for _, want := range []string{"exit status 1", "stderr: (empty)", "stdout: Not logged in. Please run /login"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error %q lacks %q", msg, want)
		}
	}
}

func TestRunQuotesStderrWhenPresent(t *testing.T) {
	bin := stub(t, `echo 'partial' ; echo 'boom' >&2; exit 2`)
	_, err := Run(context.Background(), exec.Command(bin), "p")
	if err == nil {
		t.Fatal("want an error for exit status 2")
	}
	msg := err.Error()
	for _, want := range []string{"exit status 2", "stderr: boom", "stdout: partial"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error %q lacks %q", msg, want)
		}
	}
}

// Only the tail of a stream survives, so a runaway child cannot push kilobytes
// of transcript into an error column.
func TestRunCapsEachStreamToItsTail(t *testing.T) {
	bin := stub(t, `head -c 6000 /dev/zero | tr '\0' 'x'; echo END; exit 1`)
	_, err := Run(context.Background(), exec.Command(bin), "p")
	if err == nil {
		t.Fatal("want an error")
	}
	msg := err.Error()
	if !strings.HasSuffix(msg, "END") {
		t.Errorf("error should end with the stream's tail, got …%q", msg[len(msg)-20:])
	}
	if got := strings.Count(msg, "x"); got > tailBytes {
		t.Errorf("stdout tail carries %d bytes, cap is %d", got, tailBytes)
	}
}

// expiringCtx is a context whose deadline the test fires by hand: Done closes
// and Err turns DeadlineExceeded exactly when expire is called, which is what
// Run and exec.CommandContext see when a real timeout lapses.
type expiringCtx struct {
	context.Context
	done chan struct{}
	once sync.Once
}

func newExpiringCtx() *expiringCtx {
	return &expiringCtx{Context: context.Background(), done: make(chan struct{})}
}

func (c *expiringCtx) Done() <-chan struct{} { return c.done }

func (c *expiringCtx) Err() error {
	select {
	case <-c.done:
		return context.DeadlineExceeded
	default:
		return nil
	}
}

func (c *expiringCtx) expire() { c.once.Do(func() { close(c.done) }) }

// The deadline fires only once the child has printed. A wall-clock timeout
// raced the child's own start: under load (the full suite beside it) the shell
// had not reached its echo within 1.5s, and stdout came back "(empty)".
func TestRunReportsATimeoutAsSuch(t *testing.T) {
	printed := filepath.Join(t.TempDir(), "printed")
	bin := stub(t, `echo 'still working'; : > '`+printed+`'; exec sleep 30`)
	ctx := newExpiringCtx()
	go func() {
		// Bounded, so a stub that never prints fails the assertions below
		// instead of hanging the package.
		for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			if _, err := os.Stat(printed); err == nil {
				break
			}
		}
		ctx.expire()
	}()
	_, err := Run(ctx, exec.CommandContext(ctx, bin), "p")
	if err == nil {
		t.Fatal("want a timeout error")
	}
	msg := err.Error()
	if !strings.Contains(msg, "timed out after") {
		t.Errorf("error %q should say the run timed out", msg)
	}
	if !strings.Contains(msg, "stdout: still working") {
		t.Errorf("error %q should carry what the child printed before the deadline", msg)
	}
}

// Every System run is one text-in, text-out request: no tools, and no cache
// write that nothing reads. An operator's own caching value is left alone.
func TestRunSpawnsAOneShot(t *testing.T) {
	bin := stub(t, `for a in "$@"; do printf '<%s>' "$a"; done; printf '|%s' "${DISABLE_PROMPT_CACHING-unset}"`)
	t.Setenv(cachingEnv, "")
	os.Unsetenv(cachingEnv) // t.Setenv restores it
	for _, tc := range []struct{ set, want string }{{"", "1"}, {"0", "0"}} {
		if tc.set != "" {
			os.Setenv(cachingEnv, tc.set)
		}
		out, err := Run(context.Background(), exec.Command(bin, "-p"), "x")
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		if want := "<-p><--tools><>|" + tc.want; out != want {
			t.Errorf("child saw %q, want %q", out, want)
		}
	}
}
