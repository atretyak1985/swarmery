package phaserun

import (
	"os"
	"path/filepath"
	"testing"
)

// setQualityProject points the fixture's project at a directory whose
// .claude/project.json carries body ("" = no project.json at all).
func setQualityProject(t *testing.T, s *Service, body string) string {
	t.Helper()
	dir := t.TempDir()
	if body != "" {
		cdir := filepath.Join(dir, ".claude")
		if err := os.MkdirAll(cdir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(cdir, "project.json"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustExec(t, s.DB, `UPDATE projects SET path=? WHERE id=1`, dir)
	return dir
}

func setPhaseDocHeader(t *testing.T, s *Service, phaseID int64, header string) {
	t.Helper()
	var doc string
	if err := s.DB.QueryRow(`SELECT doc_path FROM epic_phases WHERE id=?`, phaseID).Scan(&doc); err != nil {
		t.Fatal(err)
	}
	body := "# Phase 1 — Schema\n" + header + "\n\n- [ ] a\n- [ ] b\n"
	if err := os.WriteFile(doc, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func stampedQuality(t *testing.T, s *Service, phaseID int64) (level, source string) {
	t.Helper()
	if err := s.DB.QueryRow(`SELECT quality_level, quality_source FROM epic_phases WHERE id=?`, phaseID).
		Scan(&level, &source); err != nil {
		t.Fatal(err)
	}
	return
}

// A phase run resolves the effective quality level at start — project block,
// the doc's `**Quality:**` row, the prior forecast's size band and the kill
// switch — and stamps it with its source on the phase row.
func TestStartStampsQualityLevel(t *testing.T) {
	cases := []struct {
		name       string
		project    string
		header     string
		band       string
		gates      string
		wantLevel  string
		wantSource string
	}{
		{"no configuration", "", "", "", "", "off", "default"},
		{"project without a quality block", `{"name":"p"}`, "", "", "", "off", "default"},
		{"project standard", `{"quality":{"level":"standard"}}`, "", "", "", "standard", "project"},
		{"auto with an L prior", `{"quality":{"level":"auto"}}`, "", "L", "", "strict", "auto"},
		{"auto with an S prior", `{"quality":{"level":"auto"}}`, "", "S", "", "standard", "auto"},
		{"auto with no prior", `{"quality":{"level":"auto"}}`, "", "", "", "standard", "auto"},
		{"header raises", `{"quality":{"level":"standard"}}`, "**Quality:** strict — D-3", "", "", "strict", "header"},
		{"floor holds", `{"quality":{"level":"strict"}}`, "**Quality:** standard", "", "", "strict", "project"},
		{"operator off", `{"quality":{"level":"strict"}}`, "**Quality:** off — operator", "", "", "off", "header"},
		{"kill switch", `{"quality":{"level":"strict"}}`, "**Quality:** strict", "XL", "off", "off", "disabled"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("SWARMERY_QUALITY_GATES", c.gates)
			db, _, p1, _ := fixture(t)
			s := newTestService(db, &stubRunner{}, &stubWt{})
			setQualityProject(t, s, c.project)
			if c.header != "" {
				setPhaseDocHeader(t, s, p1, c.header)
			}
			if c.band != "" {
				addForecast(t, db, p1, "prior", c.band, "[]", "[]", "[]", 0)
			}
			if _, err := s.Start(p1, "", ""); err != nil {
				t.Fatalf("Start: %v", err)
			}
			level, source := stampedQuality(t, s, p1)
			if level != c.wantLevel || source != c.wantSource {
				t.Fatalf("stamped %s/%s, want %s/%s", level, source, c.wantLevel, c.wantSource)
			}
		})
	}
}

// A refused start stamps nothing: the level is a fact about a run that started.
func TestRefusedStartStampsNoQuality(t *testing.T) {
	t.Setenv("SWARMERY_QUALITY_GATES", "")
	db, _, _, p2 := fixture(t)
	s := newTestService(db, &stubRunner{}, &stubWt{})
	setQualityProject(t, s, `{"quality":{"level":"strict"}}`)
	if _, err := s.Start(p2, "", ""); err == nil {
		t.Fatal("Start of a phase with an unmet dependency succeeded")
	}
	if level, source := stampedQuality(t, s, p2); level != "off" || source != "" {
		t.Fatalf("a refused start stamped %s/%s, want the defaults off/''", level, source)
	}
}
