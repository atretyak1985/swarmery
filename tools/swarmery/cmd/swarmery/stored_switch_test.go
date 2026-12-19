package main

// A stored value must reach its read site with the meaning the operator chose.
// Every site keeps the parse it had before the registry (so an env value reads
// exactly as it did), and the sites disagree on spellings: the stall detector
// and the channel probe switch off only on "0", the plain-text filler only on
// "off". These tests store each accepted spelling through the store-backed
// resolver and ask the site itself.

import (
	"slices"
	"testing"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/decide"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/dispatch"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/lessons"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phasegate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planning"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planstate"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/procbudget"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/quality"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/quota"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/redact"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/routines"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings/settingstest"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/surprise"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wtjanitor"
)

// switchSites is every editable switch whose site this package can call, as
// the site reads it: true = the switch is on.
var switchSites = map[string]func() bool{
	"SWARMERY_STALL":         stallEnabled,
	"SWARMERY_CHANNEL_PROBE": channelProbeEnabled,
	"SWARMERY_PLAIN_FILL":    plainFillEnabled,
	"SWARMERY_HANDOFF":       handoffEnabled,
	"SWARMERY_WATCHDOG_INTERACTIVE": func() bool {
		return watchdogInteractive(settings.Getenv(procbudget.InteractiveEnv))
	},
	"SWARMERY_QUALITY_GATES": func() bool { return !quality.GatesDisabled() },
	"SWARMERY_CLOSURE_GATE":  phasegate.ClosureGateEnabled,
	"SWARMERY_DISPATCH":      func() bool { return dispatch.ConfigFromEnv().Enabled },
	"SWARMERY_AUTOVERIFY":    func() bool { return verify.ConfigFromEnv().Enabled },
	"SWARMERY_ROUTINES":      routines.Enabled,
	"SWARMERY_WTJANITOR":     func() bool { return wtjanitor.ConfigFromEnv().Enabled },
	"SWARMERY_DECIDE_CLAUDE": func() bool { c, _ := decide.ConfigFromEnv(settings.Getenv); return c.Claude },
	"SWARMERY_DECIDE_R5":     func() bool { c, _ := decide.ConfigFromEnv(settings.Getenv); return c.R5PhaseRunFeature },
	"SWARMERY_DECIDE_SCHEMA": func() bool { c, _ := decide.ConfigFromEnv(settings.Getenv); return !c.NoSchema },
	"SWARMERY_LESSONS": func() bool {
		c, _ := lessons.ConfigFromEnv(settings.Getenv, nil)
		return c.Enabled
	},
	"SWARMERY_RESCRUB":          func() bool { c, _ := redact.RescrubConfigFromEnv(settings.Getenv); return !c.Disabled },
	"SWARMERY_PLANNING_STAGES":  planning.StagesEnabled,
	"SWARMERY_PLAN_BRANCH_MODE": planstate.BranchMode,
}

// switchSitesElsewhere are the editable switches whose site is unexported in
// its own package; each package tests it there with settingstest.Switch.
var switchSitesElsewhere = []string{
	"SWARMERY_AGENT_SCRUB_VCS_TOKENS", // internal/runcore: scrubVCSTokens
	"SWARMERY_PREFLIGHT_PING",         // internal/runcore: preflightPingEnabled
	"SWARMERY_AUTOPROVISION",          // internal/api: autoProvisionEnabled
	"SWARMERY_SYSTEM_READONLY",        // internal/sysedit: readonly; internal/api: memoryReadOnly
	"SWARMERY_MICRO_PLANS",            // internal/dispatch: microPlansEnabled
}

// TestStoredSwitch_ReachesItsSite: every accepted spelling of on and off,
// stored, reads at the site with that meaning.
func TestStoredSwitch_ReachesItsSite(t *testing.T) {
	for key, on := range switchSites {
		t.Run(key, func(t *testing.T) { settingstest.Switch(t, key, on) })
	}
}

// TestStoredSwitch_EverySwitchHasASiteCheck keeps the two lists above closed:
// a new editable switch fails here until its site is checked.
func TestStoredSwitch_EverySwitchHasASiteCheck(t *testing.T) {
	var want []string
	for _, s := range settings.All() {
		if s.Kind == settings.KindDaemon && s.Editable && s.PoolKey == "" && s.Type == settings.TypeBool {
			want = append(want, s.Env)
		}
	}
	var got []string
	for k := range switchSites {
		got = append(got, k)
	}
	got = append(got, switchSitesElsewhere...)
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("switches with a site check = %v\neditable switches in the registry = %v", got, want)
	}
}

// offSites is every editable number or duration whose site reads "off" as
// disabled, as the site reads it: true = disabled.
var offSites = map[string]func() bool{
	"SWARMERY_LESSON_BUDGET_TOKENS": func() bool {
		n, warn := lessons.BudgetFromEnv(settings.Getenv)
		return n == 0 && len(warn) == 0
	},
	"SWARMERY_LESSON_AUTO_RETIRE_DAYS": func() bool {
		c, warn := lessons.VerifyConfigFromEnv(settings.Getenv)
		return c.AutoRetireDays == 0 && len(warn) == 0
	},
	"SWARMERY_QUOTA_INTERVAL": func() bool {
		_, on, err := quota.ParseInterval(settings.Getenv("SWARMERY_QUOTA_INTERVAL"))
		return !on && err == nil
	},
	"SWARMERY_SURPRISE_NOTIFY": func() bool {
		c, warn := surprise.ConfigFromEnv(settings.Getenv)
		return c.NotifyAt == nil && len(warn) == 0
	},
	"SWARMERY_SURPRISE_AUTOVERIFY_AT": func() bool {
		c, warn := surprise.ConfigFromEnv(settings.Getenv)
		return c.AutoVerifyAt == nil && len(warn) == 0
	},
}

// TestStoredOff_ReachesItsSite: "off", stored for a number or a duration that
// accepts it, reads at the site as disabled.
func TestStoredOff_ReachesItsSite(t *testing.T) {
	for key, off := range offSites {
		t.Run(key, func(t *testing.T) { settingstest.StoredOff(t, key, off) })
	}
}

// TestStoredOff_OnlyWhereTheSiteReadsIt: the resolver accepts "off" for an
// editable number or duration only when offSites checks that key's site — any
// other numeric site parses "off" as a malformed number and falls back to its
// default, so storing it would silently mean something else.
func TestStoredOff_OnlyWhereTheSiteReadsIt(t *testing.T) {
	r := settingstest.Install(t)
	for _, s := range settings.All() {
		if s.Kind != settings.KindDaemon || !s.Editable || s.PoolKey != "" {
			continue
		}
		switch s.Type {
		case settings.TypeInt, settings.TypeFloat, settings.TypeDuration:
		default:
			continue
		}
		err := r.Set(s.Env, "off", settingstest.Origin)
		_, checked := offSites[s.Env]
		switch {
		case err == nil && !checked:
			t.Errorf("%s accepts a stored off, but no site check proves its site reads off", s.Env)
		case err != nil && checked:
			t.Errorf("%s refuses a stored off its site reads: %v", s.Env, err)
		}
	}
}
