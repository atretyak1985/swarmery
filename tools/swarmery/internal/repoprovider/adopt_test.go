package repoprovider

import (
	"context"
	"errors"
	"testing"
)

// adoptFake is a Provider whose OpenChangeRequest and FindChangeRequest answer
// from fields; the rest is unused by OpenOrAdoptChangeRequest.
type adoptFake struct {
	Provider // nil: any other method panics, proving it is never called

	openRef  ChangeRef
	openErr  error
	findRef  ChangeRef
	findOK   bool
	findErr  error
	findHead string
	finds    int
}

func (f *adoptFake) OpenChangeRequest(context.Context, Target, ChangeRequest) (ChangeRef, error) {
	return f.openRef, f.openErr
}

func (f *adoptFake) FindChangeRequest(_ context.Context, _ Target, head string) (ChangeRef, bool, error) {
	f.finds++
	f.findHead = head
	return f.findRef, f.findOK, f.findErr
}

func TestOpenOrAdoptChangeRequest(t *testing.T) {
	existing := ChangeRef{URL: "https://github.com/o/r/pull/836", Number: 836, Provider: KindGitHub}
	ghExists := Classify(`a pull request for branch "swarm/phase-78610" into branch "main" already exists:
https://github.com/o/r/pull/836`, errors.New("exit status 1"))
	glabExists := Classify("Another open merge request already exists for this source branch: !7", errors.New("exit status 1"))
	other := Classify("GraphQL: something broke", errors.New("exit status 1"))
	req := ChangeRequest{Head: "swarm/phase-78610", Base: "main", Title: "T"}

	cases := []struct {
		name      string
		fake      adoptFake
		wantRef   ChangeRef
		wantErr   error // compared with errors.Is; nil = success
		wantFinds int
	}{
		{name: "opened", fake: adoptFake{openRef: existing}, wantRef: existing},
		{name: "gh exists adopts", fake: adoptFake{openErr: ghExists, findRef: existing, findOK: true}, wantRef: existing, wantFinds: 1},
		{name: "glab exists adopts", fake: adoptFake{openErr: glabExists, findRef: existing, findOK: true}, wantRef: existing, wantFinds: 1},
		{name: "other failure untouched", fake: adoptFake{openErr: other, findRef: existing, findOK: true}, wantErr: other},
		{name: "exists but none found", fake: adoptFake{openErr: ghExists}, wantErr: ghExists, wantFinds: 1},
		{name: "exists but lookup fails", fake: adoptFake{openErr: ghExists, findErr: ErrNotAuthenticated}, wantErr: ghExists, wantFinds: 1},
		{name: "exists but found has no URL", fake: adoptFake{openErr: ghExists, findOK: true}, wantErr: ghExists, wantFinds: 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := c.fake
			ref, err := OpenOrAdoptChangeRequest(context.Background(), &f, Target{RepoDir: "/r"}, req)
			if c.wantErr == nil && err != nil {
				t.Fatalf("err = %v, want nil", err)
			}
			if c.wantErr != nil && !errors.Is(err, c.wantErr) {
				t.Fatalf("err = %v, want %v", err, c.wantErr)
			}
			if ref != c.wantRef {
				t.Fatalf("ref = %+v, want %+v", ref, c.wantRef)
			}
			if f.finds != c.wantFinds {
				t.Fatalf("finds = %d, want %d", f.finds, c.wantFinds)
			}
			if f.finds > 0 && f.findHead != req.Head {
				t.Fatalf("find head = %q, want %q", f.findHead, req.Head)
			}
		})
	}
}
