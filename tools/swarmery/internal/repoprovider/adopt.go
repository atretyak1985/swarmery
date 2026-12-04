package repoprovider

import (
	"context"
	"strings"
)

// existsNeedle is how both hosts refuse a second change request for one
// source branch:
//
//	gh:   a pull request for branch "x" into branch "main" already exists:
//	glab: Another open merge request already exists for this source branch: !7
const existsNeedle = "already exists"

// OpenOrAdoptChangeRequest opens req on p. When the host refuses because a
// change request for req.Head already exists, it looks that one up with
// FindChangeRequest and returns it as if it had just been opened. Landing is
// then idempotent: an operator's second land, or a PR someone opened by hand,
// records the existing change request instead of reporting a failure for work
// that is already in review.
//
// Any other failure, or a lookup that fails or finds nothing, returns the
// original open error unchanged, so callers keep their error branches.
func OpenOrAdoptChangeRequest(ctx context.Context, p Provider, t Target, req ChangeRequest) (ChangeRef, error) {
	ref, err := p.OpenChangeRequest(ctx, t, req)
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), existsNeedle) {
		return ref, err
	}
	found, ok, ferr := p.FindChangeRequest(ctx, t, req.Head)
	if ferr != nil || !ok || found.URL == "" {
		return ChangeRef{}, err
	}
	return found, nil
}
