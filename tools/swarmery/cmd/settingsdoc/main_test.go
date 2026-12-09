package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"
)

func TestRenderListsEveryScope(t *testing.T) {
	machine := []settings.Spec{
		{Env: "SWARMERY_A", Kind: settings.KindDaemon, Group: settings.GroupRuns, Type: settings.TypeEnum,
			Enum: []string{"on", "off"}, Default: "on", Reload: settings.ReloadLive, Editable: true, Description: "A | pipe."},
		{Env: "SWARMERY_S", Kind: settings.KindDaemon, Group: settings.GroupNotifications, Type: settings.TypeString,
			Reload: settings.ReloadRestart, Secret: true, Description: "Secret."},
		{Env: "SWARMERY_P", Kind: settings.KindDaemon, Group: settings.GroupResources, Type: settings.TypeInt,
			Reload: settings.ReloadLive, PoolKey: "sessions.max", Description: "Pool."},
	}
	project := []settings.Spec{{Env: "tdd", Type: settings.TypeString, Description: "TDD.", Link: "project-settings#tdd"}}
	phase := []settings.Spec{{Env: "**TDD:**", Type: settings.TypeEnum, Enum: []string{"on", "off"}, Default: "off", Description: "Claim."}}
	doc := string(Render(machine, project, phase))
	for _, want := range []string{
		"default → machine → project → phase",
		"`SWARMERY_A`", "`on` \\| `off`", "A \\| pipe.", "| yes |",
		"`SWARMERY_S`", "| secret |",
		"Resources (`sessions.max`)",
		"`tdd`", "project-settings#tdd",
		"`**TDD:**`",
		"### Runs", "### Notifications", "### Resources",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("rendered doc lacks %q", want)
		}
	}
	if !bytes.Equal(Render(machine, project, phase), []byte(doc)) {
		t.Error("Render is not deterministic")
	}
}

func TestRunWritesThenChecks(t *testing.T) {
	dir := t.TempDir()
	req := filepath.Join(dir, "requirements.json")
	pf := filepath.Join(dir, "plan-format.md")
	out := filepath.Join(dir, "settings.md")
	if err := os.WriteFile(req, []byte(`{"version":1,"projectConfig":[{"key":"tdd","title":"T","why":"W","schema":{"type":"object"}}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pf, []byte("| Row | Values | Meaning | Default |\n|---|---|---|---|\n| `**TDD:**` | `on` \\| `off` | Claim. A missing value means `off`. | Omit. |\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	args := []string{"-out", out, "-requirements", req, "-plan-format", pf}
	var so, se bytes.Buffer
	if code := run(append(args, "-check"), &so, &se); code != 1 {
		t.Fatalf("-check without the file = %d, want 1", code)
	}
	if code := run(args, &so, &se); code != 0 {
		t.Fatalf("write = %d (%s)", code, se.String())
	}
	if code := run(append(args, "-check"), &so, &se); code != 0 {
		t.Fatalf("-check after write = %d (%s)", code, se.String())
	}
	if err := os.WriteFile(out, []byte("stale\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	se.Reset()
	if code := run(append(args, "-check"), &so, &se); code != 1 || !strings.Contains(se.String(), "stale") {
		t.Fatalf("-check on a stale file = %d (%s), want 1 naming it stale", code, se.String())
	}
	if code := run([]string{"-requirements", filepath.Join(dir, "missing.json")}, &so, &se); code != 1 {
		t.Fatalf("missing requirements = %d, want 1", code)
	}
	if code := run([]string{"-nope"}, &so, &se); code != 2 {
		t.Fatalf("bad flag = %d, want 2", code)
	}
}
