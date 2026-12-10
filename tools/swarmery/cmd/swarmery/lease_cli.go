// `swarmery lease acquire --want N --pid P` / `swarmery lease release <id>` —
// the CLI side of the heavy-command lease (Phase 4, heavy-command-lease): the
// cpu-cap shim execs this to ask the daemon for workers while a command runs,
// and to hand them back when it exits. Signed with the link token, the same
// credential `swarmery api` uses — see api_cli.go's header.
//
// Exit codes are the shim's fallback contract: 0 a lease was granted (acquire)
// or the release call completed (release, best-effort either way), 2 anything
// else — daemon unreachable, timed out without ever being granted, or a usage
// error. The shim's `try { … } catch { /* fail open */ }` means any non-zero
// exit — not a specific one — is what triggers the static-cap fallback, so
// acquire never needs to distinguish its failure modes on exit code alone;
// stderr carries which one it was.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/linksig"
)

const leaseUsage = "usage: swarmery lease acquire --want <n> --pid <p> [--min <n>] [--session <uuid>] [--timeout <d>] [--port <n>] [--key-file <path>]\n" +
	"       swarmery lease release <id> [--port <n>] [--key-file <path>]"

// leaseRequestTimeout bounds ONE HTTP call to the daemon (the server's own
// long-poll answers within maxLeaseWait, 60s); leaseOverallTimeout bounds how
// long `acquire` keeps re-polling before giving up and letting the shim fall
// back to its static cap.
const (
	leaseRequestTimeout = 65 * time.Second
	leaseOverallTimeout = 15 * time.Minute
)

type leaseAcquireResponse struct {
	ID      string `json:"id"`
	Workers int    `json:"workers"`
}

func cmdLease(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, leaseUsage)
		return 2
	}
	switch args[0] {
	case "acquire":
		return cmdLeaseAcquire(args[1:], stdout, stderr)
	case "release":
		return cmdLeaseRelease(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "swarmery lease: unknown subcommand %q\n", args[0])
		fmt.Fprintln(stderr, leaseUsage)
		return 2
	}
}

func cmdLeaseAcquire(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("lease acquire", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	want := fs.Int("want", 1, "workers wanted")
	min := fs.Int("min", 1, "minimum workers to accept a grant")
	pid := fs.Int("pid", 0, "the process the lease is for")
	session := fs.String("session", "", "the session's uuid")
	port := fs.Int("port", envPort(), "daemon port (env: SWARMERY_PORT)")
	overall := fs.Duration("timeout", leaseOverallTimeout, "give up and exit non-zero after this long with no grant")
	keyFile := fs.String("key-file", "", "link token file (default ~/.swarmery/link-token)")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintln(stderr, leaseUsage)
		return 2
	}
	if *pid <= 0 {
		fmt.Fprintln(stderr, "swarmery lease acquire: --pid is required")
		fmt.Fprintln(stderr, leaseUsage)
		return 2
	}

	kp := *keyFile
	if kp == "" {
		kp = linksig.DefaultKeyPath()
	}
	client := linksig.NewClient(kp, 0)
	base := fmt.Sprintf("http://127.0.0.1:%d", *port)
	body, err := json.Marshal(map[string]any{"want": *want, "min": *min, "pid": *pid, "session": *session})
	if err != nil {
		fmt.Fprintf(stderr, "swarmery lease acquire: %v\n", err)
		return 2
	}

	deadline := time.Now().Add(*overall)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), leaseRequestTimeout)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/api/lease/acquire", bytes.NewReader(body))
		if err != nil {
			cancel()
			fmt.Fprintf(stderr, "swarmery lease acquire: %v\n", err)
			return 2
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		cancel()
		if err != nil {
			fmt.Fprintf(stderr, "swarmery lease acquire: daemon unreachable at %s: %v\n", base, err)
			return 2
		}
		status := resp.StatusCode
		var out leaseAcquireResponse
		decodeErr := error(nil)
		if status == http.StatusOK {
			decodeErr = json.NewDecoder(resp.Body).Decode(&out)
		}
		io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		resp.Body.Close()

		switch {
		case status == http.StatusOK && decodeErr == nil:
			enc, _ := json.Marshal(out)
			fmt.Fprintln(stdout, string(enc))
			return 0
		case status == http.StatusOK:
			fmt.Fprintf(stderr, "swarmery lease acquire: decode answer: %v\n", decodeErr)
			return 2
		case status == http.StatusNoContent:
			// Nothing free before the server's own wait elapsed: re-poll, unless
			// our own overall deadline is up.
		default:
			fmt.Fprintf(stderr, "swarmery lease acquire: %s\n", resp.Status)
			return 2
		}
		if time.Now().After(deadline) {
			fmt.Fprintf(stderr, "swarmery lease acquire: timed out after %s with no grant\n", *overall)
			return 2
		}
	}
}

func cmdLeaseRelease(args []string, _, stderr io.Writer) int {
	fs := flag.NewFlagSet("lease release", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	port := fs.Int("port", envPort(), "daemon port (env: SWARMERY_PORT)")
	keyFile := fs.String("key-file", "", "link token file (default ~/.swarmery/link-token)")
	// The id positional may come before or after the flags; flag.Parse stops
	// at the first non-flag argument, so peel positionals off the front and
	// keep reparsing what follows, the same trick api_cli.go uses.
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			fmt.Fprintln(stderr, leaseUsage)
			return 2
		}
		args = fs.Args()
		for len(args) > 0 && !strings.HasPrefix(args[0], "-") {
			pos, args = append(pos, args[0]), args[1:]
		}
		if len(args) == 0 {
			break
		}
	}
	if len(pos) != 1 || pos[0] == "" {
		fmt.Fprintln(stderr, "swarmery lease release: want exactly one lease id")
		fmt.Fprintln(stderr, leaseUsage)
		return 2
	}

	kp := *keyFile
	if kp == "" {
		kp = linksig.DefaultKeyPath()
	}
	base := fmt.Sprintf("http://127.0.0.1:%d", *port)
	body, _ := json.Marshal(map[string]string{"id": pos[0]})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/api/lease/release", bytes.NewReader(body))
	if err != nil {
		fmt.Fprintf(stderr, "swarmery lease release: %v\n", err)
		return 2
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := linksig.NewClient(kp, 0).Do(req)
	if err != nil {
		// Best-effort: the shim ignores this error (the reaper is the backstop),
		// but exit non-zero so a script that does check can tell.
		fmt.Fprintf(stderr, "swarmery lease release: daemon unreachable at %s: %v\n", base, err)
		return 2
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	return 0
}
