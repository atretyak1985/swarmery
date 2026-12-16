package api

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"
)

// SC-12: a case variant of a secret path is still a secret. On a
// case-insensitive filesystem ".ENV" opens the real .env, so /source/file
// must refuse it with 403 secret_file and no content key — and must answer
// the same where the variant does not exist, so the reply never depends on
// the filesystem's case rules.
func TestSource_SecretFile_CaseVariants_SC12(t *testing.T) {
	f := newSourceFixture(t)
	id := f.rootID(t)
	for _, p := range []string{
		".ENV",
		".Env",
		"CONFIG/creds.json",
		"config/CREDS.JSON",
		"Config/Creds.Json",
		"./CONFIG/CREDS.JSON",
	} {
		status, body := f.get(t, srcURL("file", id, p))
		if status != http.StatusForbidden {
			t.Errorf("file %s: status = %d %s, want 403", p, status, body)
			continue
		}
		m := decodeSourceObj(t, body)
		if m["code"] != "secret_file" {
			t.Errorf("file %s: code = %v, want secret_file", p, m["code"])
		}
		if _, has := m["content"]; has {
			t.Errorf("file %s: a secret answer carries a content key: %s", p, body)
		}
	}

	// A file stored on disk with an upper-case secret name is flagged in the
	// tree and refused by content.
	writeSourceFixture(t, filepath.Join(f.proj, "apps", "x", ".ENV.PRODUCTION"), "TOKEN=hunter2\n")
	status, body := f.get(t, srcURL("tree", id, "apps/x"))
	if status != http.StatusOK {
		t.Fatalf("tree apps/x: status = %d %s", status, body)
	}
	var got struct {
		Entries []struct {
			Name   string `json:"name"`
			Secret bool   `json:"secret"`
		} `json:"entries"`
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("tree body: %v\n%s", err, body)
	}
	found := false
	for _, e := range got.Entries {
		if e.Name == ".ENV.PRODUCTION" {
			found = true
			if !e.Secret {
				t.Errorf(`tree: .ENV.PRODUCTION not marked "secret": true`)
			}
		}
	}
	if !found {
		t.Fatalf("tree apps/x has no .ENV.PRODUCTION: %s", body)
	}
	status, body = f.get(t, srcURL("file", id, "apps/x/.ENV.PRODUCTION"))
	if status != http.StatusForbidden || decodeSourceObj(t, body)["code"] != "secret_file" {
		t.Errorf("file apps/x/.ENV.PRODUCTION: status = %d %s, want 403 secret_file", status, body)
	}
}

// SC-6: ".GIT/config" reaches the git directory on a case-insensitive
// filesystem; it is refused like ".git/config".
func TestSource_GitDirAnyCase_SC6(t *testing.T) {
	f := newSourceFixture(t)
	id := f.rootID(t)
	for _, c := range []struct{ route, path string }{
		{"file", ".GIT/config"},
		{"tree", ".Git"},
	} {
		status, body := f.get(t, srcURL(c.route, id, c.path))
		if status != http.StatusBadRequest {
			t.Errorf("%s %q: status = %d %s, want 400", c.route, c.path, status, body)
		}
	}
}
