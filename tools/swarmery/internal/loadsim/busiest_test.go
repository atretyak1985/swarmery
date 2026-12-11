package loadsim

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestBusiestProjectSkipsSystemAndIdleSeeds(t *testing.T) {
	path := filepath.Join(t.TempDir(), "copy.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	stmts := []string{
		`CREATE TABLE projects (id INTEGER PRIMARY KEY, slug TEXT, path TEXT)`,
		`CREATE TABLE sessions (id INTEGER PRIMARY KEY, project_id INTEGER)`,
		`INSERT INTO projects VALUES (1, '-Users-me-.swarmery', '/Users/me/.swarmery'),
		                             (2, '-loadsim-idle-project-0', '/loadsim/idle/project-0'),
		                             (3, '-Volumes-Work-app', '/Volumes/Work/app'),
		                             (4, '-Volumes-Work-big', '/Volumes/Work/big')`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	// System 9 sessions, idle seed 7, big 5, app 2.
	for p, n := range map[int]int{1: 9, 2: 7, 3: 2, 4: 5} {
		for i := 0; i < n; i++ {
			if _, err := db.Exec(`INSERT INTO sessions (project_id) VALUES (?)`, p); err != nil {
				t.Fatal(err)
			}
		}
	}
	got, err := BusiestProject(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != "-Volumes-Work-big" {
		t.Errorf("BusiestProject = %q, want -Volumes-Work-big (System and idle seeds left out)", got)
	}
}

func TestBusiestProjectEmptyCopy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE projects (id INTEGER PRIMARY KEY, slug TEXT, path TEXT); CREATE TABLE sessions (id INTEGER PRIMARY KEY, project_id INTEGER)`); err != nil {
		t.Fatal(err)
	}
	if got, err := BusiestProject(path); err == nil {
		t.Errorf("BusiestProject on a copy without sessions = %q, want an error", got)
	}
}
