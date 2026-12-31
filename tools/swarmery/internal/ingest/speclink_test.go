package ingest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// specStore writes a LeviSpec store with one project "orders" and the given
// repoLinks block, and returns the project's folder in it.
func specStore(t *testing.T, links string) string {
	t.Helper()
	store := t.TempDir()
	dir := filepath.Join(store, "projects", "orders")
	if err := os.MkdirAll(filepath.Join(dir, "changes"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"registry.yaml":       "formatVersion: 1\nprojects:\n  - id: orders\n    path: projects/orders\n",
		"settings.local.yaml": "formatVersion: 1\nrepoLinks:\n" + links,
	} {
		if err := os.WriteFile(filepath.Join(store, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestSpecStoreCwdAttributesToLinkedCheckout(t *testing.T) {
	db := testDB(t)
	code := t.TempDir()
	dir := specStore(t, "  orders/orders: "+code+"\n")
	want := seedProject(t, db, code)

	for _, cwd := range []string{dir, filepath.Join(dir, "changes")} {
		id, created, err := UpsertProject(db, cwd, "2026-12-31T00:00:00Z", "")
		if err != nil {
			t.Fatal(err)
		}
		if created || id != want {
			t.Errorf("%s: id=%d created=%v, want %d and no new row", cwd, id, created, want)
		}
		if got := CanonicalProjectPath(db, cwd); got != code {
			t.Errorf("CanonicalProjectPath(%s) = %s, want %s", cwd, got, code)
		}
	}
	if n := count(t, db, `SELECT COUNT(*) FROM projects`); n != 1 {
		t.Errorf("projects = %d, want 1", n)
	}
}

// A twin minted before the link was read stops collecting sessions, but its row
// and history stay; pinning it keeps it a project of its own.
func TestSpecStoreExistingRow(t *testing.T) {
	db := testDB(t)
	code := t.TempDir()
	dir := specStore(t, "  orders/orders: "+code+"\n")
	want := seedProject(t, db, code)
	twin, _, err := InsertProject(db, dir, SlugForPath(dir), "orders", "2026-12-25T00:00:00Z", nil)
	if err != nil {
		t.Fatal(err)
	}

	if id, _, err := UpsertProject(db, dir, "2026-12-31T00:00:00Z", ""); err != nil || id != want {
		t.Errorf("twin's cwd: id=%d err=%v, want %d", id, err, want)
	}
	if _, err := HealProjectAttribution(db); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, `SELECT COUNT(*) FROM projects`); n != 2 {
		t.Errorf("projects after heal = %d, want 2: the twin is never deleted", n)
	}

	if _, err := db.Exec(`UPDATE projects SET pinned = 1 WHERE id = ?`, twin); err != nil {
		t.Fatal(err)
	}
	if id, _, err := UpsertProject(db, dir, "2026-12-31T00:00:00Z", ""); err != nil || id != twin {
		t.Errorf("pinned twin: id=%d err=%v, want %d", id, err, twin)
	}
}

func TestSpecStoreCheckoutPicksOneOrNothing(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	for name, tc := range map[string]struct{ links, want string }{
		"the repository named like the project": {"  orders/orders: " + a + "\n  orders/docs: " + b + "\n", a},
		"the only repository":                   {"  orders/api: " + a + "\n  other/other: " + b + "\n", a},
		"several with no such name":             {"  orders/api: " + a + "\n  orders/web: " + b + "\n", ""},
		"a checkout that is gone":               {"  orders/orders: " + filepath.Join(a, "gone") + "\n", ""},
		"a relative link":                       {"  orders/orders: code/orders\n", ""},
		"another project's links only":          {"  other/other: " + b + "\n", ""},
	} {
		t.Run(name, func(t *testing.T) {
			if got := specStoreCheckout(specStore(t, tc.links)); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
	if got := specStoreCheckout(t.TempDir()); got != "" {
		t.Errorf("a folder outside any store: got %q", got)
	}
}

func TestReadYAMLRefusesOddFiles(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	var out map[string]string
	if !readYAML(write("ok.yaml", "a: b\n"), &out) || out["a"] != "b" {
		t.Errorf("a small regular file was not read: %v", out)
	}
	if readYAML(write("big.yaml", "a: "+strings.Repeat("x", maxSpecFileSize)), &out) {
		t.Error("a file over the limit was read")
	}
	if readYAML(dir, &out) {
		t.Error("a directory was read")
	}
}
