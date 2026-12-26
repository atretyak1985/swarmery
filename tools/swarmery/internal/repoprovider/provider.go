// Package repoprovider is the vendor-neutral boundary between the daemon and a
// code host: pushing a branch, opening a change request (a GitHub pull request,
// a GitLab merge request), reading its status, and asking whether the daemon is
// authenticated to do any of it.
//
// # Import rule (leaf-level)
//
// This package and its subpackages import ONLY the standard library,
// internal/claudeacct (for SecretsDir) and internal/pluginreq (for the project
// config). Never internal/api, never the store, never a DB handle: callers
// (board land, phase landing, the status poller) depend on repoprovider, not the
// other way round.
//
// Within the tree the direction is fixed too:
//
//	repoprovider/credstore  ← leaf: stdlib + claudeacct only
//	repoprovider            → credstore (Redact)
//	repoprovider/github     → repoprovider, credstore
//	repoprovider/gitlab     → repoprovider, credstore
//	repoprovider/providers  → repoprovider, github, gitlab (Factory)
//	repoprovider/landpoll   → repoprovider, credstore, database/sql
//
// landpoll (the PR/MR status poller) is the one subpackage that holds a DB
// handle: it reads and stamps epic_phases' landing columns. It still never
// imports internal/api or the store package — the daemon hands it the *sql.DB,
// the provider factory and its api-side hooks (publish, auth-expired) as funcs.
//
// credstore must never import repoprovider (it would close a cycle through
// Redact); it declares its own Runner interface, which Exec satisfies.
//
// # Process boundary
//
// Every `git`, `gh` and `glab` invocation goes through Exec, so tests script a
// FakeExec instead of reaching a network or a real account. Nothing in this
// package ever passes `--force` to a push.
//
// # Redaction
//
// Every string that leaves this package inside an error passes
// credstore.Redact (see Classify), so a token echoed by a CLI never reaches a
// log line or an HTTP body unmasked.
package repoprovider

import (
	"context"
	"fmt"
	"time"
)

// Kind names a code-host family.
type Kind string

const (
	KindGitHub  Kind = "github"
	KindGitLab  Kind = "gitlab"
	KindUnknown Kind = "unknown"
)

// Terms is the vocabulary a UI uses for a provider, so no surface ever
// branches on Kind to pick a label (SC-11).
type Terms struct {
	Provider    string `json:"provider"`    // "GitHub"
	Change      string `json:"change"`      // "Pull Request"
	ChangeShort string `json:"changeShort"` // "PR"
}

// TermsFor is the vocabulary for k. An unrecognised kind gets the neutral
// terms, never an empty label.
func TermsFor(k Kind) Terms {
	switch k {
	case KindGitHub:
		return Terms{Provider: "GitHub", Change: "Pull Request", ChangeShort: "PR"}
	case KindGitLab:
		return Terms{Provider: "GitLab", Change: "Merge Request", ChangeShort: "MR"}
	default:
		return Terms{Provider: "Repository", Change: "Change request", ChangeShort: "CR"}
	}
}

// Remote is a parsed remote URL.
type Remote struct {
	URL      string `json:"url"`
	Host     string `json:"host"`
	Owner    string `json:"owner"` // may contain "/" for GitLab subgroups
	Repo     string `json:"repo"`
	Protocol string `json:"protocol"` // "https" | "ssh"
}

// Slug is "owner/repo".
func (r Remote) Slug() string { return r.Owner + "/" + r.Repo }

// Auth statuses and sources.
const (
	AuthOK      = "ok"
	AuthMissing = "missing"
	AuthExpired = "expired"
	AuthUnknown = "unknown"

	SourceCLI   = "cli"
	SourceStore = "store"
	SourceNone  = "none"
)

// AuthStatus is whether the daemon can act on a host, and with whose
// credentials: the daemon's own store, the operator's CLI login (to be
// imported), or nothing.
type AuthStatus struct {
	Status string `json:"status"` // ok | missing | expired | unknown
	Login  string `json:"login,omitempty"`
	Source string `json:"source"` // cli | store | none
}

// Target is where a provider operation runs: the repo checkout, the git remote
// name, and that remote's parsed URL.
type Target struct {
	RepoDir    string
	RemoteName string
	Remote     Remote
}

// ChangeRequest is what OpenChangeRequest opens.
type ChangeRequest struct {
	Head  string
	Base  string // "" = the host's default branch
	Title string
	Body  string
	Draft bool
}

// ChangeRef identifies an opened change request.
type ChangeRef struct {
	URL      string `json:"url"`
	Number   int    `json:"number"`
	Provider Kind   `json:"provider"`
}

// Merge methods a MergeRequest may name. "" means MergeSquash.
const (
	MergeSquash = "squash"
	MergeCommit = "merge"
	MergeRebase = "rebase"
)

// MergeRequest is what Merge merges: the head commit the caller checked
// (required — a merge is never issued without a pinned head) and the method.
type MergeRequest struct {
	HeadSHA string
	Method  string // MergeSquash (default when "") | MergeCommit | MergeRebase
}

// CheckMergeRequest validates req before any host call and returns the
// resolved method. An empty or malformed HeadSHA is ErrMergeHeadMoved (there
// is no head to pin the merge to); an unknown method is a plain error.
func CheckMergeRequest(req MergeRequest) (string, error) {
	if req.HeadSHA == "" {
		return "", fmt.Errorf("%w: no head SHA given", ErrMergeHeadMoved)
	}
	if !validSHA(req.HeadSHA) {
		return "", fmt.Errorf("%w: head SHA %q is not a hex commit id", ErrMergeHeadMoved, req.HeadSHA)
	}
	switch req.Method {
	case "", MergeSquash:
		return MergeSquash, nil
	case MergeCommit, MergeRebase:
		return req.Method, nil
	default:
		return "", fmt.Errorf("unknown merge method %q (want %s, %s or %s)", req.Method, MergeSquash, MergeCommit, MergeRebase)
	}
}

// validSHA is a 4–64 character hex commit id (abbreviated or full, SHA-1 or
// SHA-256), so nothing flag-shaped reaches the CLI's argv.
func validSHA(s string) bool {
	if len(s) < 4 || len(s) > 64 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
}

// Change-request states, CI and review summaries (provider-neutral). These are
// the ONLY values a Provider's Status may emit; they are stored verbatim in
// epic_phases.pr_status and rendered by the Plans UI, so they are wire values.
const (
	// State: the change request's lifecycle. A draft is State open + Draft true.
	StateOpen   = "open"
	StateClosed = "closed" // closed without merging
	StateMerged = "merged"

	// CI: the fold of every check on the change request's head commit.
	CISuccess = "success" // every check finished green (skipped/neutral count as green)
	CIFailure = "failure" // at least one check failed, errored, was cancelled or timed out
	CIPending = "pending" // nothing failed, but at least one check has not finished
	CINone    = "none"    // the change request has no checks at all

	// Review: the host's review verdict.
	ReviewApproved         = "approved"
	ReviewChangesRequested = "changes_requested"
	ReviewRequired         = "review_required" // a review is required and not yet given
	ReviewNone             = "none"            // no review policy / no verdict
)

// ChangeStatus is a change request's state as last read from the host. Every
// string field carries exactly one of the constants above.
type ChangeStatus struct {
	State     string    `json:"state"`     // open | merged | closed
	Draft     bool      `json:"draft"`     // the host marks it a draft / WIP
	CI        string    `json:"ci"`        // success | failure | pending | none
	Review    string    `json:"review"`    // approved | changes_requested | review_required | none
	CheckedAt time.Time `json:"checkedAt"` // when it was read (UTC)
	// MergedAt is when a merged change request merged, as the host reports it
	// (zero when unknown or not merged). Not part of the stored pr_status: the
	// poller writes it to landed_at on the merged flip.
	MergedAt time.Time `json:"-"`
	// URL and Base are the change request's page and its target branch as the
	// host reports them ("" when it did not). Not stored with pr_status either.
	URL  string `json:"-"`
	Base string `json:"-"`
}

// FoundChange is one change request a provider listed for a source branch:
// its reference, its neutral State and, for a merged one, when it merged
// (zero when unknown).
type FoundChange struct {
	Ref      ChangeRef
	State    string
	MergedAt time.Time
}

// MergedChange is a merged change request with the head commit it merged at.
type MergedChange struct {
	Ref      ChangeRef
	HeadSHA  string
	MergedAt time.Time
}

// MergedChangeFinder is the optional part of a Provider landing asks before it
// opens a change request: the most recently merged one whose source branch is
// head, with its head commit. found=false with a nil error when the host has
// none. Read-only. Optional so a Provider without it lands as before.
type MergedChangeFinder interface {
	FindMergedChange(ctx context.Context, t Target, head string) (m MergedChange, found bool, err error)
}

// LatestMerged is the most recently merged of cands (by MergedAt, then number).
// Pure, so both providers choose identically.
func LatestMerged(cands []MergedChange) (MergedChange, bool) {
	var best *MergedChange
	for i := range cands {
		c := &cands[i]
		if best == nil || c.MergedAt.After(best.MergedAt) ||
			(c.MergedAt.Equal(best.MergedAt) && c.Ref.Number > best.Ref.Number) {
			best = c
		}
	}
	if best == nil {
		return MergedChange{}, false
	}
	return *best, true
}

// PickChangeRequest is FindChangeRequest's choice among the change requests
// listed for one branch: an open one first (the highest number when several
// are open), else the most recently merged (by MergedAt, then number); closed
// without merging never counts. ok=false when nothing qualifies. Pure, so both
// providers choose identically.
func PickChangeRequest(cands []FoundChange) (ChangeRef, bool) {
	var open, merged *FoundChange
	for i := range cands {
		c := &cands[i]
		switch c.State {
		case StateOpen:
			if open == nil || c.Ref.Number > open.Ref.Number {
				open = c
			}
		case StateMerged:
			if merged == nil || c.MergedAt.After(merged.MergedAt) ||
				(c.MergedAt.Equal(merged.MergedAt) && c.Ref.Number > merged.Ref.Number) {
				merged = c
			}
		}
	}
	switch {
	case open != nil:
		return open.Ref, true
	case merged != nil:
		return merged.Ref, true
	default:
		return ChangeRef{}, false
	}
}

// Provider is one code host's implementation.
type Provider interface {
	Kind() Kind
	Terms() Terms
	// AuthStatus reports whether the daemon is authenticated to host.
	AuthStatus(ctx context.Context, host string) (AuthStatus, error)
	// Push publishes branch to t.RemoteName with upstream tracking. Never forced.
	Push(ctx context.Context, t Target, branch string) error
	// OpenChangeRequest opens a PR/MR and returns its reference.
	OpenChangeRequest(ctx context.Context, t Target, req ChangeRequest) (ChangeRef, error)
	// Status reads a change request's current state.
	Status(ctx context.Context, t Target, ref ChangeRef) (ChangeStatus, error)
	// FindChangeRequest returns the change request whose source branch is head:
	// an open one first, else the most recently merged; closed-unmerged ones are
	// ignored. found=false with a nil error when the host has none. Read-only:
	// it never opens anything.
	FindChangeRequest(ctx context.Context, t Target, head string) (ref ChangeRef, found bool, err error)
	// Merge merges the change request ref, only while its head is still
	// req.HeadSHA, by req.Method. Never forced, never with admin rights, never
	// queued as an auto-merge. A host refusal is one of ErrMergeDraft,
	// ErrMergeClosed, ErrMergeConflict, ErrMergeHeadMoved or ErrMergeBlocked
	// (errors.Is); an empty HeadSHA is refused before any call.
	Merge(ctx context.Context, t Target, ref ChangeRef, req MergeRequest) error
}
