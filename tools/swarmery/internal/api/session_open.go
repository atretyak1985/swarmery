// POST /api/session/open — the locked banner's "Unlock" button.
//
// The page cannot unlock itself: it never holds the link token, and nothing
// here hands it a ticket or a session. The daemon runs its own
// `swarmery open --url <this listener's origin>` instead, which opens the
// dashboard in the operator's default browser with a one-use ticket — the
// same thing the operator would type in a terminal. What a caller gets is a
// 204 and a browser tab on the operator's screen; the credential travels
// from the daemon to that browser and never to the caller.
//
// The route needs no session (it is how a locked page asks for one), so it
// runs its own fence, the unlock route's:
//
//	403  an exposed listener (a session is never a credential there)
//	403  no Origin, or one that is not this listener's own address-literal
//	     origin (selfUnlockOrigin)
//	409  {"code":"open_unavailable"} no link attached
//	429  {"code":"open_cooldown"} another open ran within openCooldown
//	502  {"code":"open_failed"} the browser could not be started here
//	204  the browser was asked to open the dashboard
package api

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const (
	// openCooldown is the least time between two opens: a caller cannot
	// flood the operator's browser with tabs.
	openCooldown = 10 * time.Second
	// openTimeout bounds one `swarmery open` run.
	openTimeout = 20 * time.Second

	openFailedMsg = "could not open a browser from the daemon: run `swarmery open` in a terminal"
)

var (
	openMu   sync.Mutex
	openLast time.Time
)

// claimOpen reports whether an open may run at now, and records it when so.
func claimOpen(now time.Time) bool {
	openMu.Lock()
	defer openMu.Unlock()
	if !openLast.IsZero() && now.Sub(openLast) < openCooldown {
		return false
	}
	openLast = now
	return true
}

// launchUnlockedDashboard runs this binary's `open` for the dashboard at
// origin, reading the link token from keyFile; a test replaces it.
var launchUnlockedDashboard = func(ctx context.Context, origin, keyFile string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	args := []string{"open", "--url", origin}
	if keyFile != "" {
		args = append(args, "--key-file", keyFile)
	}
	out, err := exec.CommandContext(ctx, exe, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (h *Handler) sessionOpen(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if isExposedListener(r) {
		writeJSONStatus(w, http.StatusForbidden, map[string]string{
			"error": "this daemon listens beyond loopback: the dashboard cannot be unlocked here",
		})
		return
	}
	origin, ok := selfUnlockOrigin(r)
	if !ok {
		writeJSONStatus(w, http.StatusForbidden, map[string]string{
			"error": "unlock needs the dashboard opened by the daemon's own address (http://127.0.0.1:<port>, as `swarmery open` does), not a name",
		})
		return
	}
	lh := linkHolder
	if lh == nil {
		writeJSONStatus(w, http.StatusConflict, map[string]string{
			"error": "link disabled: no link token to sign an unlock ticket with",
			"code":  "open_unavailable",
		})
		return
	}
	now := time.Now()
	if !claimOpen(now) {
		writeJSONStatus(w, http.StatusTooManyRequests, map[string]string{
			"error": "an unlocked dashboard was opened a moment ago: look for its browser tab",
			"code":  "open_cooldown",
		})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), openTimeout)
	defer cancel()
	if err := launchUnlockedDashboard(ctx, origin, lh.Path()); err != nil {
		log.Printf("session: open requested from %s failed: %v", r.RemoteAddr, err)
		writeJSONStatus(w, http.StatusBadGateway, map[string]string{
			"error": openFailedMsg,
			"code":  "open_failed",
		})
		return
	}
	log.Printf("session: unlocked dashboard opened at %s on a request from %s", now.UTC().Format(time.RFC3339), r.RemoteAddr)
	w.WriteHeader(http.StatusNoContent)
}
