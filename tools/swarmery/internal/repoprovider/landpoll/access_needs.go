package landpoll

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/repoprovider"
)

// External access needs (phase-state-one-place, phase 7). An access-error stop
// may say the run cannot get further until a change request elsewhere merges
// (`needs:` kind external, ref = its https URL). Each tick, after the landing
// passes, the poller reads the status of up to DefaultNeedsMax such open needs
// whose ref is a change request on the host of the provider the phase's own
// repo is configured for, and marks a merged one done (DoneBy provider) through
// AccessNeeds — production: phaserun.MarkNeedByProvider, which answers the stop
// access-restored when that was its last open need. A ref on any other host, or
// one that is not a change-request URL, is left for the operator to mark by
// hand. A failed read leaves the need open and is logged at most once per
// NeedErrorLogEvery per need.

// DefaultNeedsMax caps the external needs one RunOnce reads.
const DefaultNeedsMax = 10

// NeedErrorLogEvery is how often one need's failing read is logged at most.
const NeedErrorLogEvery = time.Hour

// ExternalNeed is one open external need of an open stop decision.
type ExternalNeed struct {
	DecisionRowID int64
	TaskID        int64
	PhaseID       int64
	Index         int
	Ref           string
}

// AccessNeeds lists and resolves the open external needs (production: an
// adapter over phaserun.OpenExternalNeeds / MarkNeedByProvider, so this package
// does not import phaserun). nil ⇒ the needs pass does not run.
type AccessNeeds interface {
	OpenExternalNeeds() ([]ExternalNeed, error)
	// ResolveExternalNeed marks n done by the provider; changed is false when the
	// need was no longer open (or no longer carries n.Ref).
	ResolveExternalNeed(n ExternalNeed, at time.Time) (changed bool, err error)
}

// needsPass reads the open external needs and resolves the merged ones. checked
// is how many host reads it made, changed how many needs it closed. err is
// non-nil only for a store failure or ctx ending.
func (p *Poller) needsPass(ctx context.Context, dets map[string]detection) (checked, changed int, err error) {
	if p.AccessNeeds == nil {
		return 0, 0, nil
	}
	needs, err := p.AccessNeeds.OpenExternalNeeds()
	if err != nil {
		return 0, 0, fmt.Errorf("landpoll: open access needs: %w", err)
	}
	rows := map[int64]*phaseRow{}
	for _, n := range needs {
		if err := ctx.Err(); err != nil {
			return checked, changed, err
		}
		if checked >= DefaultNeedsMax {
			break
		}
		r, ok := rows[n.PhaseID]
		if !ok {
			got, err := p.selectRows(ctx, "access need phase", selectColumns+` WHERE e.id = ?`, n.PhaseID)
			if err != nil {
				return checked, changed, err
			}
			if len(got) > 0 {
				r = &got[0]
			}
			rows[n.PhaseID] = r
		}
		if r == nil {
			continue // the phase is gone
		}
		prov, target, kind, err := p.resolve(ctx, *r, dets)
		if err != nil {
			p.needErr(n, err)
			continue
		}
		remote, number, ok := changeRequestOn(n.Ref, target.Remote.Host, kind)
		if !ok {
			continue // another host, or not a change request: the operator marks it
		}
		checked++
		target.Remote = remote
		st, err := prov.Status(ctx, target, repoprovider.ChangeRef{URL: n.Ref, Number: number, Provider: kind})
		if err != nil {
			p.needErr(n, err)
			continue
		}
		if st.State != repoprovider.StateMerged {
			continue
		}
		done, err := p.AccessNeeds.ResolveExternalNeed(n, p.now())
		if err != nil {
			return checked, changed, fmt.Errorf("landpoll: resolve access need %d/%d: %w", n.DecisionRowID, n.Index, err)
		}
		if done {
			changed++
			p.logf("landpoll: phase %d (task %d): external need %d (%s) merged — marked done", n.PhaseID, n.TaskID, n.Index, n.Ref)
			p.publish(n.TaskID)
		}
	}
	return checked, changed, nil
}

// needErr logs a failed need read at most once per NeedErrorLogEvery per need.
func (p *Poller) needErr(n ExternalNeed, err error) {
	key := fmt.Sprintf("%d/%d/%s", n.DecisionRowID, n.Index, n.Ref)
	now := p.now()
	p.needLogMu.Lock()
	if p.needLogged == nil {
		p.needLogged = map[string]time.Time{}
	}
	last, seen := p.needLogged[key]
	if seen && now.Sub(last) < NeedErrorLogEvery {
		p.needLogMu.Unlock()
		return
	}
	p.needLogged[key] = now
	p.needLogMu.Unlock()
	code, detail := Classify(err)
	p.logf("landpoll: phase %d (task %d): external need %d left open: %s: %s", n.PhaseID, n.TaskID, n.Index, code, detail)
}

// changeRequestOn parses ref as a change-request URL of kind on host: GitHub's
// https://<host>/<owner>/<repo>/pull/<n>, GitLab's
// https://<host>/<group>[/<sub>…]/<project>/-/merge_requests/<n> (anything after
// the number — /files, a fragment — is ignored). It returns the repository the
// change request lives in, which may differ from the phase's own, and its
// number. ok is false for another host (compared without the port, letter case
// ignored), another kind's shape, or anything that is not https.
func changeRequestOn(ref, host string, kind repoprovider.Kind) (remote repoprovider.Remote, number int, ok bool) {
	u, err := url.Parse(ref)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || host == "" {
		return repoprovider.Remote{}, 0, false
	}
	if !strings.EqualFold(hostOnly(u.Host), hostOnly(host)) {
		return repoprovider.Remote{}, 0, false
	}
	segs := strings.Split(strings.Trim(u.Path, "/"), "/")
	var owner, repo, num string
	switch kind {
	case repoprovider.KindGitHub:
		if len(segs) < 4 || segs[2] != "pull" {
			return repoprovider.Remote{}, 0, false
		}
		owner, repo, num = segs[0], segs[1], segs[3]
	case repoprovider.KindGitLab:
		// The group needs at least one segment and the project one, so `-` sits
		// at index 2 or later, with the number two segments after it.
		i := -1
		for j := 2; j+2 < len(segs); j++ {
			if segs[j] == "-" && segs[j+1] == "merge_requests" {
				i = j
				break
			}
		}
		if i < 0 {
			return repoprovider.Remote{}, 0, false
		}
		owner, repo, num = strings.Join(segs[:i-1], "/"), segs[i-1], segs[i+2]
	default:
		return repoprovider.Remote{}, 0, false
	}
	n, err := strconv.Atoi(num)
	if err != nil || n <= 0 || owner == "" || repo == "" {
		return repoprovider.Remote{}, 0, false
	}
	return repoprovider.Remote{
		URL: "https://" + u.Host + "/" + owner + "/" + repo, Host: u.Host,
		Owner: owner, Repo: repo, Protocol: "https",
	}, n, true
}

// hostOnly drops a port from host.
func hostOnly(host string) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		return h
	}
	return host
}
