// Package settings is the catalogue of every knob that shapes the daemon, at
// every scope: the SWARMERY_* environment variables the daemon reads (machine
// scope, this file's closed list), the `.claude/project.json` keys a project
// declares (project scope, built from plugins/core/requirements.json) and the
// phase-doc header rows (phase scope, built from plan-format.md's header-rows
// table) — see scoped.go.
//
// It is a catalogue only: nothing here reads a value or changes a read site.
// The ratchet test (ratchet_test.go) keeps the machine list closed in both
// directions — a SWARMERY_* token the code names without an entry fails, and
// an entry no code names fails — and cmd/settingsdoc renders docs/settings.md
// from it, so the docs cannot drift from the code either.
//
// Override order, lowest to highest: default → machine → project → phase.
package settings

import (
	"sort"
	"strings"
)

// Spec describes one setting.
type Spec struct {
	// Env is the variable name (machine), the project.json key (project) or
	// the header row as written in a phase doc, e.g. "**TDD:**" (phase).
	Env string
	// Group is the dashboard section (machine scope); one of Groups().
	Group string
	// Type is one of Types().
	Type string
	// Default is the value in force when the setting is unset, as text; "" when
	// unset means "off", "none" or a value computed at runtime (Description says
	// which).
	Default string
	// Description is one sentence on what the value does.
	Description string
	// Kind is daemon | child | family | dev (machine scope only).
	Kind string
	// Reload is live (read per launch/tick/request) | restart (read once at
	// startup). Every live claim cites its call site in a comment on the entry.
	Reload string
	// Editable reports whether a later dashboard editor may write it. False for
	// the AD-3 list (binaries, paths, trust, credentials), secrets, poolcfg-owned
	// keys and every non-daemon kind.
	Editable bool
	// Secret values are never shown, only "set" / "unset".
	Secret bool
	// Scope is machine | project | phase.
	Scope string
	// Link is where a project- or phase-scope setting is edited.
	Link string
	// Enum lists the accepted values when Type is enum.
	Enum []string
	// PoolKey is the internal/poolcfg key that owns this env variable (edited
	// on Settings → Resources); "" for every other setting.
	PoolKey string
}

// Kinds.
const (
	KindDaemon = "daemon" // the daemon reads it
	KindChild  = "child"  // the daemon sets it for the sessions it spawns
	KindFamily = "family" // a dynamic prefix; members are built at runtime
	KindDev    = "dev"    // debugging only
)

// Reload classes.
const (
	ReloadLive    = "live"
	ReloadRestart = "restart"
)

// Scopes.
const (
	ScopeMachine = "machine"
	ScopeProject = "project"
	ScopePhase   = "phase"
)

// Types.
const (
	TypeString   = "string"
	TypeInt      = "int"
	TypeFloat    = "float"
	TypeBool     = "bool"
	TypeDuration = "duration"
	TypeEnum     = "enum"
	TypeList     = "list"
	// TypeObject is a block of nested keys; only project-scope keys use it.
	TypeObject = "object"
)

// Groups, in display order.
const (
	GroupRuns          = "runs"
	GroupModels        = "models & effort"
	GroupPermissions   = "permissions"
	GroupVerification  = "verification"
	GroupLearning      = "learning"
	GroupNotifications = "notifications"
	GroupPaths         = "paths"
	GroupNetwork       = "network"
	GroupRetention     = "retention"
	GroupResources     = "resources"
)

// Types returns the closed type vocabulary.
func Types() []string {
	return []string{TypeString, TypeInt, TypeFloat, TypeBool, TypeDuration, TypeEnum, TypeList, TypeObject}
}

// Groups returns the closed group vocabulary in display order.
func Groups() []string {
	return []string{GroupRuns, GroupModels, GroupPermissions, GroupVerification, GroupLearning,
		GroupNotifications, GroupPaths, GroupNetwork, GroupRetention, GroupResources}
}

// All returns every machine-scope spec, sorted by Env. The slice is a copy.
func All() []Spec {
	out := make([]Spec, len(machine))
	copy(out, machine)
	for i := range out {
		out[i].Scope = ScopeMachine
		if len(out[i].Enum) > 0 {
			out[i].Enum = append([]string(nil), out[i].Enum...)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Env < out[j].Env })
	return out
}

var index = func() map[string]int {
	m := make(map[string]int, len(machine))
	for i, s := range machine {
		m[s.Env] = i
	}
	return m
}()

// Lookup returns the spec for env: the exact entry when there is one, else the
// family whose prefix env starts with (SWARMERY_DECIDE_<FAMILY> → the
// SWARMERY_DECIDE_ family).
func Lookup(env string) (Spec, bool) {
	if i, ok := index[env]; ok {
		return withScope(machine[i]), true
	}
	best := -1
	for i, s := range machine {
		if s.Kind != KindFamily || !strings.HasPrefix(env, s.Env) {
			continue
		}
		if best < 0 || len(s.Env) > len(machine[best].Env) {
			best = i
		}
	}
	if best < 0 {
		return Spec{}, false
	}
	return withScope(machine[best]), true
}

func withScope(s Spec) Spec {
	s.Scope = ScopeMachine
	if len(s.Enum) > 0 {
		s.Enum = append([]string(nil), s.Enum...)
	}
	return s
}
