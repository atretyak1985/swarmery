package settings_test

// The golden test: with nothing stored, routing a read through the resolver
// changes nothing. For every registered daemon key —
//
//   - with the env set to a sentinel, Get / Getenv / LookupEnv return the
//     sentinel (what os.Getenv returned at the old call site);
//   - with the env unset, Get returns Spec.Default and Getenv / LookupEnv
//     report nothing (what os.Getenv / os.LookupEnv reported);
//   - Spec.Default equals the fallback the old call site used when the env was
//     unset, as listed in oldFallback below (the engine's own constant where it
//     exports one, so a moved default fails here, else the literal with the call
//     site that held it).
//
// Both the pre-store resolver (settings.Default() before SetDefault) and a
// store-backed one over an empty, fully migrated store are checked.

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/approvals"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/automode"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/claudeflags"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/decide"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/dispatch"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/extract"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/handoff"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/improve"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/ingest"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/lessons"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/notify"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/phaserun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/plainsum"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planning"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/planrun"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/poolcfg"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/probe"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/provision"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/prune"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/quota"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/redact"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/retroanalysis"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/route"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/routines"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/runcore"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/settings"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/surprise"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/sysscan"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/taskcap"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/term"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/trajjudge"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/triage"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/verify"
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/wtjanitor"
)

func itoa(n int) string           { return strconv.Itoa(n) }
func ftoa(f float64) string       { return strconv.FormatFloat(f, 'g', -1, 64) }
func dtoa(d time.Duration) string { return d.String() }
func minutes(d time.Duration) string {
	return strconv.Itoa(int(d / time.Minute))
}

// oldFallback is, per daemon key, what the pre-migration call site used when
// the env was unset, in the registry's vocabulary: "on"/"off" for a switch (the
// behaviour with nothing set), the display form of a computed path, and "" when
// unset means off, none or a value computed at runtime.
var oldFallback = map[string]string{
	"SWARMERY_AGENT_DENY_RULES":          "on",                                                     // claudeflags/tools.go:285 OptedOut("") = false
	"SWARMERY_AGENT_SCRUB_VCS_TOKENS":    "on",                                                     // runcore/scrub.go:46 OptedOut("") = false
	"SWARMERY_ALWAYS_ON_INFO_TOKENS":     itoa(sysscan.DefaultAlwaysOnInfoTokens),                  // sysscan/sysscan.go:103
	"SWARMERY_ALWAYS_ON_WARN_TOKENS":     itoa(sysscan.DefaultAlwaysOnWarnTokens),                  // sysscan/sysscan.go:106
	"SWARMERY_APPROVAL_TIMEOUT":          dtoa(approvals.DefaultTimeout),                           // cmd/swarmery/main.go:3392
	"SWARMERY_AUTOMODE_ALERT_MIN":        itoa(automode.DefaultAlertMin),                           // automode/automode.go:127
	"SWARMERY_AUTOPROVISION":             "on",                                                     // api/provision.go:22 only 0/false/off disable
	"SWARMERY_AUTOVERIFY":                "on",                                                     // verify/config.go:110 only 0/false/off disable
	"SWARMERY_BIN_DIR":                   "~/.swarmery/bin",                                        // claudebin/claudebin.go:46 home/.swarmery/bin
	"SWARMERY_BLOCKED_RERUN_COOLDOWN":    "24h",                                                    // phaserun/blocked.go:40 defaultBlockedCooldown
	"SWARMERY_CHANNEL_PROBE":             "on",                                                     // cmd/swarmery/main.go:2382 only "0" disables
	"SWARMERY_CLAUDE_BIN":                "",                                                       // claudebin/claudebin.go:159 PATH lookup
	"SWARMERY_CLOSURE_GATE":              "on",                                                     // phasegate/phasegate.go:650 only 0/false/off/no disable
	"SWARMERY_CMD_TIMEOUT":               dtoa(poolcfg.DefaultCmdTimeout),                          // runcore/testbudget.go:43
	"SWARMERY_CREDENTIALS_DIR":           "~/.swarmery/credentials",                                // usage/store.go:75 home/.swarmery/credentials
	"SWARMERY_DECIDE_CLAUDE":             "off",                                                    // decide/decide.go:554 only on/1/true enable
	"SWARMERY_DECIDE_MODEL":              decide.DefaultLocalModel,                                 // decide/decide.go:524
	"SWARMERY_DECIDE_R5":                 "off",                                                    // decide/decide.go:579
	"SWARMERY_DECIDE_SCHEMA":             "on",                                                     // decide/decide.go:540
	"SWARMERY_DECIDE_THRESHOLDS":         "",                                                       // decide/decide.go:587 no per-question floor
	"SWARMERY_DECIDE_TIMEOUT":            dtoa(decide.LocalTimeout),                                // decide/local.go:18
	"SWARMERY_DECIDE_URL":                "",                                                       // decide/decide.go:530 engine inert
	"SWARMERY_DECIDE_USER_SUFFIX":        "",                                                       // decide/decide.go:532
	"SWARMERY_DISPATCH":                  "on",                                                     // dispatch/config.go:87
	"SWARMERY_DISPATCH_EFFORT":           dispatch.DefaultEffort,                                   // dispatch/runner.go:104
	"SWARMERY_DISPATCH_PERMISSION_MODE":  claudeflags.DefaultMode,                                  // claudeflags/permission.go:99 executor site
	"SWARMERY_DISPATCH_TIMEOUT_MIN":      minutes(dispatch.DefaultRunTimeout),                      // dispatch/config.go:51
	"SWARMERY_DOCTOR_DIR":                "~/.swarmery/doctor",                                     // accountdoctor/firstsight.go:44
	"SWARMERY_EFFORT":                    "",                                                       // claudeflags/effort.go:125 each site's own default
	"SWARMERY_EXCLUDE":                   ingest.DefaultExclude,                                    // cmd/swarmery/main.go:601
	"SWARMERY_EXTRACT_EFFORT":            extract.DefaultEffort,                                    // extract/runner.go:35
	"SWARMERY_GITHUB_CLIENT_ID":          "",                                                       // api/vcs_login.go:240
	"SWARMERY_GITLAB_CLIENT_ID":          "",                                                       // api/vcs_login.go:240
	"SWARMERY_GUARDS":                    "",                                                       // guards/guards.go:78 embedded thresholds
	"SWARMERY_HANDOFF":                   "on",                                                     // cmd/swarmery/main.go:2295 only "off" disables
	"SWARMERY_HANDOFF_EFFORT":            handoff.DefaultEffort,                                    // handoff/runner.go:27
	"SWARMERY_HANDOFF_MODEL":             handoff.DefaultModel,                                     // cmd/swarmery/main.go:2302
	"SWARMERY_IMPROVE_EFFORT":            improve.DefaultEffort,                                    // improve/runner.go:31
	"SWARMERY_INBOX_TTL":                 dtoa(taskcap.DefaultInboxTTL),                            // cmd/swarmery/main.go:3406
	"SWARMERY_KILL_ESCALATION":           "5s",                                                     // api/prockill.go:30
	"SWARMERY_LANDPOLL_INTERVAL":         "3m",                                                     // cmd/swarmery/landpoll.go:29 landpollDefaultInterval
	"SWARMERY_LEASE_ENABLED":             "on",                                                     // poolcfg/resolver.go: new in Phase 4 (heavy-command-lease); defaults true
	"SWARMERY_LESSONS":                   "on",                                                     // lessons/lessons.go:77
	"SWARMERY_LESSON_AUTO_RETIRE_DAYS":   itoa(lessons.DefaultAutoRetireDays),                      // lessons/effectiveness.go:57
	"SWARMERY_LESSON_BUDGET_TOKENS":      itoa(lessons.DefaultBudgetTokens),                        // lessons/inject.go:72
	"SWARMERY_LESSON_EFFECT_EPSILON":     ftoa(lessons.DefaultEffectEpsilon),                       // lessons/effectiveness.go:58
	"SWARMERY_LESSON_EFFORT":             lessons.DefaultEffort,                                    // lessons/lessons.go:44
	"SWARMERY_LESSON_MODEL":              lessons.DefaultModel,                                     // lessons/lessons.go:43
	"SWARMERY_LESSON_MODEL_SHARE":        ftoa(lessons.DefaultModelShare),                          // lessons/effectiveness.go:59
	"SWARMERY_LESSON_STALE_CHURN":        ftoa(lessons.DefaultStaleChurn),                          // lessons/effectiveness.go:56
	"SWARMERY_LESSON_WINDOW_RUNS":        itoa(lessons.DefaultWindowRuns),                          // lessons/effectiveness.go:54
	"SWARMERY_LINT_MAX_CLAUDE_MD_TOKENS": itoa(sysscan.DefaultMaxClaudeMDTokens),                   // sysscan/lint.go:102
	"SWARMERY_LINT_MIN_DOCS_SECTION":     itoa(sysscan.DefaultMinDocsSection),                      // sysscan/docs.go:68
	"SWARMERY_LINT_MIN_SKILL_DESC":       itoa(sysscan.DefaultMinSkillDescription),                 // sysscan/lint.go:101
	"SWARMERY_MAX_CONCURRENT":            itoa(dispatch.DefaultMaxConcurrent),                      // dispatch/config.go:48
	"SWARMERY_MAX_RUNS":                  itoa(runcore.DefaultMaxRuns),                             // runcore/slots.go:24
	"SWARMERY_MAX_WORKTREES":             itoa(dispatch.DefaultMaxWorktrees),                       // dispatch/config.go:49
	"SWARMERY_MICRO_PLANS":               "on",                                                     // dispatch/service.go:1046
	"SWARMERY_NODE_DIR":                  "",                                                       // cmd/swarmery/nodepin.go:20 first node on PATH
	"SWARMERY_NOTIFY_EVENTS":             strings.Join(notify.DefaultEvents, ","),                  // notify/notify.go:69
	"SWARMERY_NOTIFY_TELEGRAM_CHAT":      "",                                                       // cmd/swarmery/main.go:1890
	"SWARMERY_NOTIFY_TEMPLATE":           notify.TemplateGeneric,                                   // cmd/swarmery/main.go:1888
	"SWARMERY_NOTIFY_URL":                "",                                                       // cmd/swarmery/main.go:1884 notifications off
	"SWARMERY_ONBOARD_ROOTS":             "",                                                       // cmd/swarmery/main.go:1568 endpoints off
	"SWARMERY_PERMISSION_MODE":           "",                                                       // claudeflags/permission.go:215 each site's default
	"SWARMERY_PHASERUN_EFFORT":           phaserun.DefaultEffort,                                   // phaserun/runner.go:154
	"SWARMERY_PHASERUN_MAX_USD":          "30",                                                     // phaserun/budget_usd.go DefaultMaxRunUSD
	"SWARMERY_PHASERUN_MODEL":            planning.DefaultModel,                                    // phaserun/service.go:680
	"SWARMERY_PHASERUN_PERMISSION_MODE":  claudeflags.DefaultMode,                                  // claudeflags/permission.go:99 executor site
	"SWARMERY_PHASERUN_RETRY_EFFORT":     phaserun.DefaultRetryEffort,                              // phaserun/retry_effort.go
	"SWARMERY_PHASERUN_TIMEOUT":          "4h",                                                     // phaserun/runner.go:136 phaseRunTimeout
	"SWARMERY_PLAIN_EFFORT":              plainsum.DefaultEffort,                                   // plainsum/runner.go:24
	"SWARMERY_PLAIN_FILL":                "on",                                                     // cmd/swarmery/main.go:2132 only "off" disables
	"SWARMERY_PLAIN_MODEL":               plainsum.DefaultModel,                                    // plainsum/runner.go:21
	"SWARMERY_PLANNING_EFFORT":           planning.DefaultEffort,                                   // planning/runner.go:90
	"SWARMERY_PLANNING_PERMISSION_MODE":  "dontAsk",                                                // claudeflags/permission.go:132 planner site
	"SWARMERY_PLANNING_STAGES":           "true",                                                   // SC-3, SC-4: the staged wizard (and its stage prompts) is on by default
	"SWARMERY_PLAN_BRANCH_MODE":          "on",                                                     // SC-21: plan branch mode is on by default since phase 14
	"SWARMERY_PLAN_RECORD_FLUSH_SECONDS": "300",                                                    // SC-21: planstate/record.go RecordFlushDelay
	"SWARMERY_PLANRUN_AGENT":             "tech-lead",                                              // planrun/runner.go:136 fallbackAgent
	"SWARMERY_PLANRUN_EFFORT":            planrun.DefaultEffort,                                    // planrun/runner.go:115
	"SWARMERY_PLANRUN_MODEL":             planning.DefaultModel,                                    // planrun/runner.go:127
	"SWARMERY_PLANRUN_PERMISSION_MODE":   claudeflags.DefaultMode,                                  // claudeflags/permission.go:99 executor site
	"SWARMERY_PLANRUN_TIMEOUT":           "8h",                                                     // planrun/runner.go:140 planRunTimeout
	"SWARMERY_POOL_MEM_MB":               "",                                                       // poolcfg/resolver.go:303 derived from RAM
	"SWARMERY_POOL_WORKERS":              "",                                                       // poolcfg/resolver.go:265 derived from CPUs
	"SWARMERY_PORT":                      itoa(claudeflags.DefaultDaemonPort),                      // cmd/swarmery/main.go:121 defaultPort
	"SWARMERY_PREFLIGHT_PING":            "on",                                                     // runcore/breaker.go:227
	"SWARMERY_PREFLIGHT_TTL":             dtoa(runcore.DefaultPreflightTTL),                        // runcore/breaker.go:55
	"SWARMERY_PRESSURE_ENABLED":          "on",                                                     // poolcfg/resolver.go: new in phase-5-pressure-gate; defaults true
	"SWARMERY_PRESSURE_LOAD_FACTOR":      ftoa(poolcfg.DefaultPressureLoadFactor),                  // poolcfg/resolver.go
	"SWARMERY_PRESSURE_MIN_FREE_MB":      itoa(poolcfg.DefaultPressureMinFreeMB),                   // poolcfg/resolver.go
	"SWARMERY_PRICING":                   "",                                                       // cost/cost.go:93 embedded table
	"SWARMERY_PROBES_DIR":                "~/.swarmery/probes",                                     // channelprobe/channelprobe.go:103
	"SWARMERY_PROBE_BENCH_EFFORT":        "medium",                                                 // probe/suite.go:92 opusTierEffort
	"SWARMERY_PROBE_BENCH_MAX_USD":       ftoa(probe.DefaultBenchMaxUSD),                           // probe/bench.go:50
	"SWARMERY_PROBE_BENCH_MODEL":         "claude-opus-5-5",                                        // probe/suite.go:91 opusTierModel
	"SWARMERY_PROBE_EFFORT":              "low",                                                    // api/project_config_probe.go:250 ProbeEffort
	"SWARMERY_PROBE_JUDGE_EFFORT":        probe.DefaultJudgeEffort,                                 // probe/judge.go:45
	"SWARMERY_PROBE_JUDGE_MODEL":         probe.DefaultJudgeModel,                                  // probe/judge.go:28
	"SWARMERY_PROBE_MAX_USD":             ftoa(probe.DefaultMaxUSD),                                // probe/probe.go:73
	"SWARMERY_PROBE_PROMPTFOO_BIN":       "",                                                       // probe/suite.go:182 npx at the pinned version
	"SWARMERY_PROBE_SCRIPT":              "",                                                       // accountdoctor/probe.go:176 embedded harness
	"SWARMERY_PROD_DEPLOY_PATTERNS":      "",                                                       // cmd/swarmery/main.go:1882 built-ins only
	"SWARMERY_PROJECTS_ROOT":             "~/.claude/projects",                                     // cmd/swarmery/main.go:494 defaultClaudeProjectsRoot
	"SWARMERY_PROJECTS_ROOTS":            "~/.claude/projects",                                     // cmd/swarmery/main.go:494 defaultClaudeProjectsRoot
	"SWARMERY_PROVISION_EFFORT":          provision.DefaultEffort,                                  // provision/runner.go:53
	"SWARMERY_PROVISION_PERMISSION_MODE": claudeflags.DefaultMode,                                  // claudeflags/permission.go:99 executor site
	"SWARMERY_QUALITY_GATES":             "on",                                                     // quality/level.go:62 only "off" disables
	"SWARMERY_QUOTA_FLOOR":               ftoa(runcore.DefaultQuotaFloor),                          // runcore/quota.go:27
	"SWARMERY_QUOTA_INTERVAL":            dtoa(quota.DefaultInterval),                              // quota/poller.go:36
	"SWARMERY_RESCRUB":                   "on",                                                     // redact/rescrub.go:57
	"SWARMERY_RESCRUB_BATCH":             itoa(redact.DefaultRescrubBatch),                         // redact/rescrub.go:39
	"SWARMERY_RESCRUB_SLEEP_MS":          itoa(int(redact.DefaultRescrubSleep / time.Millisecond)), // redact/rescrub.go:40
	"SWARMERY_RESUME_EFFORT":             "high",                                                   // api/resume_origin.go:97 ResumeEffort
	"SWARMERY_RESUME_PERMISSION_MODE":    "",                                                       // api/resume.go:70 the original site's default
	"SWARMERY_RETENTION_DAYS":            itoa(prune.DefaultRetentionDays),                         // prune/schedule.go:25
	"SWARMERY_RETROANALYSIS_EFFORT":      retroanalysis.DefaultEffort,                              // retroanalysis/runner.go:36
	"SWARMERY_REVIEW_PERMISSION_MODE":    "dontAsk",                                                // claudeflags/permission.go:132 read-only site
	"SWARMERY_REVIEW_TIMEOUT_MIN":        minutes(verify.DefaultRunTimeout),                        // cmd/swarmery/main.go:2894 the verifier's timeout
	"SWARMERY_ROUTE_DISPATCH":            string(route.ModeShadow),                                 // route/policy.go:43
	"SWARMERY_ROUTE_PHASERUN":            string(route.ModeShadow),                                 // route/policy.go:43
	"SWARMERY_ROUTE_POLICY":              "",                                                       // route/policy.go in-code DefaultPolicy
	"SWARMERY_ROUTINES":                  "on",                                                     // routines/config.go:32
	"SWARMERY_ROUTINES_EFFORT":           routines.DefaultEffort,                                   // routines/runner.go:36
	"SWARMERY_ROUTINES_PERMISSION_MODE":  claudeflags.DefaultMode,                                  // claudeflags/permission.go:99 executor site
	"SWARMERY_RUN_DIR":                   "~/.swarmery/run",                                        // runsettings/store.go:30
	"SWARMERY_SECRETS_DIR":               "~/.swarmery/secrets",                                    // claudeacct/secrets.go:112
	"SWARMERY_SESSION_MEM_MB":            "",                                                       // runcore/testbudget.go:242 derived
	"SWARMERY_SETTINGS_OVERLAYS":         "~/.swarmery/overlays.json",                              // settingsoverlay/settingsoverlay.go:74
	"SWARMERY_SPAWN_PATH":                "",                                                       // spawnpath/spawnpath.go:171 nothing prepended
	"SWARMERY_STALL":                     "on",                                                     // cmd/swarmery/main.go:3297 only "0" disables
	"SWARMERY_STATUSLINE_SRC":            "",                                                       // cmd/swarmery/main.go:2441 statusline copy skipped
	"SWARMERY_SURPRISE_AUTOVERIFY_AT":    "",                                                       // surprise/config.go:105 off
	"SWARMERY_SURPRISE_NOTIFY":           ftoa(surprise.DefaultNotifyAt),                           // surprise/config.go:29
	"SWARMERY_SURPRISE_WEIGHTS":          "",                                                       // surprise/config.go:75 default weights
	"SWARMERY_SYSTEM_READONLY":           "off",                                                    // sysedit/sysedit.go:158 only 1/true enable
	"SWARMERY_TERM_DETACH_GRACE":         dtoa(term.DefaultDetachGrace),                            // cmd/swarmery/main.go:3425
	"SWARMERY_TEST_WORKERS":              "",                                                       // runcore/testbudget.go:243 derived
	"SWARMERY_TRAJJUDGE_CAP":             "10",                                                     // cmd/swarmery/main.go:1939
	"SWARMERY_TRAJJUDGE_EFFORT":          trajjudge.DefaultEffort,                                  // trajjudge/trajjudge.go:235
	"SWARMERY_TRAJJUDGE_MODEL":           trajjudge.DefaultModel,                                   // cmd/swarmery/main.go:1934
	"SWARMERY_TRIAGE_AGENT_ERROR_RATE":   "0.5",                                                    // api/triage_agents.go:30 agentErrorRateDefault
	"SWARMERY_TRIAGE_EFFORT":             triage.DefaultEffort,                                     // triage/judge.go:26
	"SWARMERY_TRIAGE_MODEL":              triage.DefaultModel,                                      // triage/judge.go:72
	"SWARMERY_TRIAGE_SAMPLE":             "5",                                                      // triage/policy.go:33 classifier SampleMax
	"SWARMERY_TRUSTED_ORIGINS":           "",                                                       // cmd/swarmery/main.go:1587 own origin only
	"SWARMERY_USAGE_LIMITS":              "",                                                       // api/usage.go:347 no estimate card
	"SWARMERY_USAGE_OAUTH":               "",                                                       // usage/creds.go:144 on unless "0"
	"SWARMERY_VERIFY_CONCURRENCY":        itoa(verify.DefaultConcurrency),                          // verify/config.go:65
	"SWARMERY_VERIFY_EFFORT":             verify.DefaultEffort,                                     // verify/runner.go:119
	"SWARMERY_VERIFY_MAX_DIFF_FILES":     itoa(verify.DefaultMaxDiffFiles),                         // verify/config.go:72
	"SWARMERY_VERIFY_MEM_MB":             "",                                                       // runcore/testbudget.go VerifyMemBudget: unset = the session budget
	"SWARMERY_VERIFY_PERMISSION_MODE":    "",                                                       // verify/runner.go:247 dontAsk or bypass by allow-list
	"SWARMERY_VERIFY_TIMEOUT_MAX_MIN":    minutes(verify.DefaultMaxRunTimeout),                     // verify/config.go DefaultMaxRunTimeout
	"SWARMERY_VERIFY_TIMEOUT_MIN":        minutes(verify.DefaultRunTimeout),                        // verify/config.go:66
	"SWARMERY_WATCHDOG_INTERACTIVE":      "off",                                                    // cmd/swarmery/watchdog.go:22
	"SWARMERY_WORKSPACE_ROOT":            "~/swarmery-workspace",                                   // wsingest/wsingest.go:67 DefaultWorkspaceRoot
	"SWARMERY_WORKTREE_LEND":             "node_modules,.venv,vendor",                              // worktree/deplend.go:53 defaultLendPaths
	"SWARMERY_WTJANITOR":                 "on",                                                     // wtjanitor/config.go:58
	"SWARMERY_WTJANITOR_INTERVAL_MIN":    minutes(wtjanitor.DefaultTickInterval),                   // wtjanitor/config.go:14
	"SWARMERY_WTJANITOR_MIN_IDLE_MIN":    minutes(wtjanitor.DefaultMinIdle),                        // wtjanitor/service.go:15
	"SWARMERY_WTJANITOR_RETENTION_DAYS":  itoa(wtjanitor.DefaultRetentionDays),                     // wtjanitor/config.go:15

	// The strict test-writer stage (phaserun/testwriter.go): unset falls back to
	// the review's keys at runtime, so the registry default is "".
	"SWARMERY_TESTWRITER_PERMISSION_MODE": "", // testWriterPermKnob: unset → SWARMERY_REVIEW_PERMISSION_MODE
	"SWARMERY_TESTWRITER_TIMEOUT_MIN":     "", // testWriterTimeout: unset → the review's, the verifier's, 15
}

func daemonSpecs(t *testing.T) []settings.Spec {
	t.Helper()
	var out []settings.Spec
	for _, s := range settings.All() {
		if s.Kind == settings.KindDaemon {
			out = append(out, s)
		}
	}
	if len(out) < 100 {
		t.Fatalf("only %d daemon specs — the registry is broken, not the resolver", len(out))
	}
	return out
}

// TestGolden_FallbackTableIsClosed: the table names every daemon key and
// nothing else, so a new key cannot skip the golden check.
func TestGolden_FallbackTableIsClosed(t *testing.T) {
	daemon := map[string]bool{}
	for _, s := range daemonSpecs(t) {
		daemon[s.Env] = true
		if _, ok := oldFallback[s.Env]; !ok {
			t.Errorf("%s is a daemon key with no oldFallback entry — add its old call site's fallback", s.Env)
		}
	}
	for env := range oldFallback {
		if !daemon[env] {
			t.Errorf("oldFallback names %s, which is not a registered daemon key", env)
		}
	}
}

// sameValue compares a registry Default with an old fallback by the setting's
// type, so "10m" and "10m0s", or "10" and "10.0", agree.
func sameValue(typ, a, b string) bool {
	if a == b {
		return true
	}
	if a == "" || b == "" {
		return false
	}
	switch typ {
	case settings.TypeDuration:
		da, ea := time.ParseDuration(a)
		db, eb := time.ParseDuration(b)
		return ea == nil && eb == nil && da == db
	case settings.TypeInt, settings.TypeFloat:
		fa, ea := strconv.ParseFloat(a, 64)
		fb, eb := strconv.ParseFloat(b, 64)
		return ea == nil && eb == nil && fa == fb
	}
	return false
}

// TestGolden_DefaultMatchesOldFallback: Spec.Default is what the old call
// site fell back to.
func TestGolden_DefaultMatchesOldFallback(t *testing.T) {
	for _, s := range daemonSpecs(t) {
		want, ok := oldFallback[s.Env]
		if !ok {
			continue // reported by TestGolden_FallbackTableIsClosed
		}
		if !sameValue(s.Type, s.Default, want) {
			t.Errorf("%s: Spec.Default = %q, but the old call site fell back to %q", s.Env, s.Default, want)
		}
	}
}

// checkEmptyStoreMatchesEnv is the per-key equivalence for resolver r with
// nothing stored.
func checkEmptyStoreMatchesEnv(t *testing.T, name string, r *settings.Resolver) {
	t.Helper()
	for _, s := range daemonSpecs(t) {
		sentinel := "sentinel-" + strings.ToLower(s.Env)
		t.Setenv(s.Env, sentinel)
		if got := r.Get(s.Env); got != sentinel {
			t.Errorf("%s: %s env set: Get = %q, want %q", name, s.Env, got, sentinel)
		}
		if got := r.Getenv(s.Env); got != os.Getenv(s.Env) {
			t.Errorf("%s: %s env set: Getenv = %q, os.Getenv = %q", name, s.Env, got, os.Getenv(s.Env))
		}
		if got, ok := r.LookupEnv(s.Env); !ok || got != sentinel {
			t.Errorf("%s: %s env set: LookupEnv = %q, %v", name, s.Env, got, ok)
		}
		if v := r.Value(s.Env); s.PoolKey == "" && (v.Source != settings.SourceEnv || v.Effective != sentinel || v.EnvRaw != sentinel || v.Stored != nil) {
			t.Errorf("%s: %s env set: Value = %+v", name, s.Env, v)
		}

		os.Unsetenv(s.Env)
		if got := r.Get(s.Env); got != s.Default {
			t.Errorf("%s: %s env unset: Get = %q, want Spec.Default %q", name, s.Env, got, s.Default)
		}
		if got := r.Getenv(s.Env); got != "" {
			t.Errorf("%s: %s env unset: Getenv = %q, want \"\" as os.Getenv", name, s.Env, got)
		}
		if got, ok := r.LookupEnv(s.Env); ok {
			t.Errorf("%s: %s env unset: LookupEnv = %q, true; want false as os.LookupEnv", name, s.Env, got)
		}
		if v := r.Value(s.Env); s.PoolKey == "" && (v.Source != settings.SourceDefault || v.Effective != s.Default || v.Stored != nil) {
			t.Errorf("%s: %s env unset: Value = %+v", name, s.Env, v)
		}
	}
}

func TestGolden_EmptyStoreMatchesEnv(t *testing.T) {
	settings.SetDefault(nil)
	checkEmptyStoreMatchesEnv(t, "pre-store", settings.Default())

	r := newResolver(t, openDB(t))
	if w := r.Warnings(); len(w) != 0 {
		t.Errorf("empty store: Warnings = %q, want none", w)
	}
	checkEmptyStoreMatchesEnv(t, "empty store", r)

	useDefault(t, r)
	checkEmptyStoreMatchesEnv(t, "settings.Default", settings.Default())
}

// TestGolden_NonDaemonKeysReadTheEnvVerbatim: child, family and dev keys, and
// family members, are never stored and read exactly as os.Getenv would.
func TestGolden_NonDaemonKeysReadTheEnvVerbatim(t *testing.T) {
	r := newResolver(t, openDB(t))
	keys := []string{"SWARMERY_DECIDE_D1", "SWARMERY_DECIDE_D2_THRESHOLD", "SWARMERY_LINT_SOMETHING"}
	for _, s := range settings.All() {
		if s.Kind != settings.KindDaemon && s.Kind != settings.KindFamily {
			keys = append(keys, s.Env)
		}
	}
	slices.Sort(keys)
	for _, k := range keys {
		t.Setenv(k, "v-"+k)
		if got := r.Getenv(k); got != "v-"+k {
			t.Errorf("Getenv(%s) = %q, want the env value", k, got)
		}
		if got := r.Get(k); got != "v-"+k {
			t.Errorf("Get(%s) = %q, want the env value", k, got)
		}
		os.Unsetenv(k)
		if got := r.Getenv(k); got != "" {
			t.Errorf("Getenv(%s) unset = %q, want \"\"", k, got)
		}
	}
}
