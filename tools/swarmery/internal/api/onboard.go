package api

// phase: onboarding — POST /api/projects/onboard bootstraps a NEW consumer
// project from the dashboard, reusing internal/onboard (the same code the
// `swarmery onboard` CLI and scripts/init.sh run). This is the ONLY write
// surface that touches a caller-supplied filesystem path outside ~/.claude, so
// it is fenced twice: requireLocalOrigin at the route, and an explicit
// allow-list of parent roots here — with an empty allow-list the endpoint is
// DISABLED (opt-in, safe default on shared machines).

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/ingest"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/onboard"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planhome"
)

// onboardCfg is attached once at daemon startup. The zero value (no Roots)
// keeps the endpoint disabled until the operator opts in via
// SWARMERY_ONBOARD_ROOTS.
var onboardCfg OnboardConfig

// OnboardConfig fences and parameterises the onboarding endpoint.
type OnboardConfig struct {
	// Roots is the allow-list of parent directories a project may be onboarded
	// under. Empty → the endpoint is disabled (403).
	Roots []string
	// WorkspaceRoot is the shared workspace repo where the namespace is carved.
	WorkspaceRoot string
	// StatuslineSrc, when set, is the plugins/core/statusline dir the statusline
	// scripts are copied from. Empty skips the (opt-in) statusline step.
	StatuslineSrc string
}

// AttachOnboard wires the onboarding config; call once at startup.
func AttachOnboard(cfg OnboardConfig) { onboardCfg = cfg }

// maxOnboardBody bounds the request — a slug, a path, and a short pack list.
const maxOnboardBody = 1 << 16

type onboardRequest struct {
	Slug  string   `json:"slug"`
	Path  string   `json:"path"`
	Packs []string `json:"packs"`
	// WorkspaceRoot overrides the server default for this one project; empty
	// falls back to onboardCfg.WorkspaceRoot (AGENT_WORKSPACE_ROOT baked in it).
	WorkspaceRoot string `json:"workspaceRoot"`
}

type onboardResponse struct {
	Slug string `json:"slug"`
	Path string `json:"path"`
	// WorkspaceRoot is where the project's service data landed: its own
	// <path>/.swarmery namespace (workspace/ + wiki/), which onboarding now
	// scaffolds in place of a namespace under the separate workspace root. The
	// field keeps its name so the UI shows the new location unchanged.
	WorkspaceRoot string   `json:"workspaceRoot"`
	Steps         []string `json:"steps"`
}

// onboardConfigResponse feeds the dashboard modal its default values and the
// enabled state, so it can prefill placeholders and disable the form up front
// instead of only discovering the 403 on submit.
type onboardConfigResponse struct {
	Enabled       bool     `json:"enabled"`
	WorkspaceRoot string   `json:"workspaceRoot"`
	Roots         []string `json:"roots"`
}

// onboardConfig handles GET /api/projects/onboard/config (read-only, no fence).
func (h *Handler) onboardConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, onboardConfigResponse{
		Enabled:       len(onboardCfg.Roots) > 0,
		WorkspaceRoot: onboardCfg.WorkspaceRoot,
		Roots:         onboardCfg.Roots,
	}, nil)
}

// onboardProject handles POST /api/projects/onboard.
func (h *Handler) onboardProject(w http.ResponseWriter, r *http.Request) {
	if len(onboardCfg.Roots) == 0 {
		writeJSONStatus(w, http.StatusForbidden, map[string]string{
			"error": "project onboarding is disabled — start the daemon with SWARMERY_ONBOARD_ROOTS set to the allowed parent directories",
		})
		return
	}

	var req onboardRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, maxOnboardBody)).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid JSON body"}`, http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.Path) == "" {
		http.Error(w, `{"error":"path is required"}`, http.StatusBadRequest)
		return
	}

	// Fence the target path under an allowed root (symlink-safe), THEN validate
	// slug/packs — so a caller can never write .claude/ outside the allow-list.
	target, err := resolveUnderRoots(req.Path, onboardCfg.Roots)
	if err != nil {
		writeJSONStatus(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		return
	}
	if info, statErr := os.Stat(target); statErr != nil || !info.IsDir() {
		writeJSONStatus(w, http.StatusBadRequest, map[string]string{
			"error": "path does not exist or is not a directory: " + target,
		})
		return
	}

	// Per-project workspace override; empty falls back to the server default.
	// The default is operator config and trusted as is. An override comes from
	// the request body and is fenced like the target path: it is baked into the
	// project's settings.json (AGENT_WORKSPACE_ROOT, additionalDirectories) that
	// the plugins still read, so an unfenced value would hand any caller's path
	// to every session the project runs.
	wsRoot := onboardCfg.WorkspaceRoot
	if override := strings.TrimSpace(req.WorkspaceRoot); override != "" {
		fenced, ferr := resolveUnderRoots(override, onboardCfg.Roots)
		if ferr != nil {
			writeJSONStatus(w, http.StatusForbidden, map[string]string{"error": "workspace root: " + ferr.Error()})
			return
		}
		wsRoot = fenced
	}

	cfg := onboard.Config{
		Slug:          req.Slug,
		ProjectDir:    target,
		Packs:         req.Packs,
		WorkspaceRoot: wsRoot,
		StatuslineSrc: onboardCfg.StatuslineSrc,
	}
	if err := onboard.Validate(cfg); err != nil {
		writeJSONStatus(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	res, err := onboard.Run(cfg)
	if err != nil {
		writeErr(w, err)
		return
	}

	// Register the project under the slug that was just onboarded. Without this
	// onboarding writes files and stops: the row is minted later by the ingester
	// under its path-derived slug, so the dashboard names the project one thing
	// while .claude/project.json, AGENT_PROJECT and the carved workspace name it
	// another. Non-fatal by design — the files are already on disk and correct,
	// so a registry stumble is reported as a step, never as a failed onboarding.
	steps := res.Steps
	outcome, rerr := setOnboardedSlugTx(h.DB, target, req.Slug, time.Now().UTC().Format("2006-01-02T15:04:05.000Z"))
	switch {
	case rerr != nil:
		steps = append(steps, fmt.Sprintf("⚠ registered on disk but not in swarmery: %v", rerr))
	case outcome == ingest.SlugConflict:
		steps = append(steps, fmt.Sprintf(
			"⚠ another project already answers to %q in swarmery — it keeps the name, this one stays on its path-derived slug", req.Slug))
	case outcome == ingest.SlugKept:
		// Never renamed in place: projects.slug names this project's worktree
		// folders, and worktree/session attribution resolves by it.
		steps = append(steps, fmt.Sprintf(
			"✓ already registered in swarmery — it keeps its existing slug (worktrees are named after it), not %q", req.Slug))
	default:
		steps = append(steps, fmt.Sprintf("✓ registered in swarmery as %q", req.Slug))
	}

	writeJSONStatus(w, http.StatusCreated, onboardResponse{
		Slug: req.Slug, Path: target, WorkspaceRoot: planhome.ServiceRoot(target), Steps: steps,
	})
}

// setOnboardedSlugTx wraps ingest.SetOnboardedSlug in its own transaction.
//
// SetOnboardedSlug is check-then-act (probe the slug's current owner, then
// INSERT) with no atomicity of its own — db is *sql.DB there, not *sql.Tx, by
// design (every other caller, including every test, passes a plain db). Two
// nearly-simultaneous onboards of DIFFERENT directories claiming the SAME slug
// can therefore both read "unclaimed" before either writes, and both pass the
// SlugConflict gate that exists to prevent exactly this — projects.slug carries
// no unique index, so nothing at the DB layer would catch it either. A single
// transaction here closes that window; nothing about the race is reachable
// through SetOnboardedSlug's own unit tests, which never open two connections.
func setOnboardedSlugTx(db *sql.DB, path, slug, now string) (ingest.SlugOutcome, error) {
	tx, err := db.Begin()
	if err != nil {
		return ingest.SlugConflict, err
	}
	outcome, err := ingest.SetOnboardedSlug(tx, path, slug, now)
	if err != nil {
		tx.Rollback()
		return outcome, err
	}
	if err := tx.Commit(); err != nil {
		return outcome, err
	}
	return outcome, nil
}

// resolveUnderRoots returns the cleaned absolute target path only if it lives
// under one of roots. It resolves symlinks on the nearest EXISTING ancestor
// (the target itself may not exist yet) so neither `..` traversal nor a symlink
// escape can point the write outside the allow-list.
func resolveUnderRoots(target string, roots []string) (string, error) {
	abs, err := filepath.Abs(target)
	if err != nil {
		return "", fmt.Errorf("invalid path: %v", err)
	}
	abs = filepath.Clean(abs)

	// Lexical pre-fence (path-injection barrier): reject any target that is not
	// textually nested under an allowed root before touching the filesystem.
	// filepath.Clean has already collapsed every ".." in the absolute path, so
	// this prefix test is a sound guard; the symlink-safe re-check below remains
	// the authoritative gate against symlink escapes on the existing ancestor.
	if !lexicallyUnderRoots(abs, roots) {
		return "", fmt.Errorf("path %s is not under any allowed onboarding root", abs)
	}

	anc := abs
	for {
		if _, err := os.Lstat(anc); err == nil {
			break
		}
		parent := filepath.Dir(anc)
		if parent == anc {
			break
		}
		anc = parent
	}
	realAnc, err := filepath.EvalSymlinks(anc)
	if err != nil {
		return "", fmt.Errorf("cannot resolve path: %v", err)
	}

	for _, root := range roots {
		realRoot, err := filepath.EvalSymlinks(root)
		if err != nil {
			continue
		}
		if !underDir(realAnc, realRoot) {
			continue
		}
		rel, err := filepath.Rel(anc, abs)
		if err != nil {
			return "", fmt.Errorf("invalid path: %v", err)
		}
		// Re-anchor the result on the trusted root: express it as a relative
		// path from realRoot (server config, not request data), reject any ".."
		// component, and rebuild via Join from realRoot. The value is identical
		// to Join(realAnc, rel), but the ".."-free relative segment joined onto
		// the configured root is the sanitization shape path-injection scanners
		// recognize — the request-derived string never reaches a sink directly.
		fromRoot, err := filepath.Rel(realRoot, filepath.Join(realAnc, rel))
		if err != nil || strings.Contains(fromRoot, "..") {
			return "", fmt.Errorf("path %s is not under any allowed onboarding root", abs)
		}
		return filepath.Join(realRoot, fromRoot), nil
	}
	return "", fmt.Errorf("path %s is not under any allowed onboarding root", abs)
}

// lexicallyUnderRoots reports whether the cleaned absolute path abs is textually
// nested under any root — matched against both the root as configured and its
// symlink-resolved form, so a caller may reference a root through either. It is a
// pre-filter only: the symlink-safe containment check in resolveUnderRoots stays
// authoritative for the accept decision.
func lexicallyUnderRoots(abs string, roots []string) bool {
	for _, root := range roots {
		bases := []string{filepath.Clean(root)}
		if real, err := filepath.EvalSymlinks(root); err == nil {
			bases = append(bases, real)
		}
		for _, base := range bases {
			if abs == base || strings.HasPrefix(abs, base+string(filepath.Separator)) {
				return true
			}
		}
	}
	return false
}

// underDir reports whether path is dir itself or nested inside it.
func underDir(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return false
	}
	return rel == "." || (!strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != ".." && !filepath.IsAbs(rel))
}
