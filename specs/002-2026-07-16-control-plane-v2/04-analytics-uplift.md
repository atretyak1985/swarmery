# Analytics Uplift Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (- [ ]) syntax for tracking.

**Goal**

Surface four analytics features from data already in SQLite (NO schema migrations — 0012–0015 are reserved by sibling plans): (1) a cache-efficiency metric (`cache`) in timeseries/breakdown with a hero card showing hit rate + estimated $ saved, (2) a per-tool usage endpoint + Tools panel with per-agent expand, (3) session-duration and approval-wait stat cards, (4) an error drill-down that groups error events by a normalized message key and links to sample sessions from the Overview triage rail.

**Architecture**

Backend extends `internal/api/analytics.go`'s existing patterns (the `parseRange` local-day window, `writeJSON`/`writeErr`, `normAgentType` folding, the NULL-cost honesty rule) and adds three small new handler files (`tools.go`, `durations.go`, `errors.go`) registered in `routes.go`. Frontend adds nullable/optional fields to the frozen contract in `web/src/api/types.ts`, fetchers in `web/src/api.ts` with `VITE_MOCK=1` fixtures, and panels on `Analytics.tsx` / a modal on `Overview.tsx`.

Key verified facts driving the design:

- **Cache pricing (finding):** `config/pricing.json` carries REAL per-model `cache_read` rates (every entry happens to be exactly 10% of the input rate) and `internal/cost` exposes `Default().PriceFor(model)` with longest-prefix fallback. So $ saved uses the real table — `saved = Σ_model cache_read_tokens × (input − cache_read) / 1e6` — and follows the honesty rule: models absent from the table contribute nothing; `saved_usd` is `null` when no cached token was priceable. The 10%-of-input fallback from the spec is NOT needed.
- **Tool→agent attribution (verified in `internal/ingest/ingest.go`):** `events.agent_id` is never populated (analytics.go header comment). Sidechain tool events are parented via `parent_event_id` to their `subagent_start` event whose payload carries `$.subagent_type` (`openToolCall`, `adoptOrphanSidechainEvents`); main-transcript tool events have a NULL parent → agent `"main"`. Do NOT join `events.turn_id → turns.agent_name`: `openToolCall` zeroes `turnID` for sidechain events, so turn-based attribution would mislabel every subagent tool call.
- **Error payload shapes (verified in `internal/ingest/ingest.go`):** system `api_error` → `events(type='error', status='error', payload={"error": <raw JSONL error>})` where the raw error is a string or an object with `message`; tool failures → `events(type='tool_call'…, status='error', payload={"input":…, "result": <string error text | object>})` (see `closeToolCall`).
- **p95 in Go, not SQL:** SQLite ships no percentile aggregate without extensions; a date-bounded range holds at most tens of thousands of events, so one fetch + per-tool sort is simpler and plenty fast.

**Tech Stack**

Go 1.x (`net/http` mux with `GET /path` patterns, `database/sql` on SQLite), httptest + hand-seeded fixture DBs for tests (pattern: `analyticsServer` in `analytics_test.go`, `getJSON` in `server_test.go:44`). React 18 + TypeScript strict + Tailwind + recharts + react-router-dom; web has NO test runner — frontend gates are `npm run build` (tsc) + a `VITE_MOCK=1` manual check.

## File Structure

```
tools/swarmery/
├── internal/api/
│   ├── analytics.go            MODIFY — cache metric in timeseries (+ cacheSummaryDTO), cache columns in breakdown
│   ├── analytics_test.go       MODIFY — seed cache tokens; TestStatsTimeseriesCache, TestStatsBreakdownCache
│   ├── routes.go               MODIFY — register /api/stats/{tools,durations,errors}
│   ├── tools.go                CREATE — GET /api/stats/tools (per-tool counts, avg/p95, agent split)
│   ├── tools_test.go           CREATE — httptest + fixture seed for tools
│   ├── durations.go            CREATE — GET /api/stats/durations (session avg/median, approval waits)
│   ├── durations_test.go       CREATE — httptest + fixture seed for durations
│   ├── errors.go               CREATE — GET /api/stats/errors (normalized error groups + samples)
│   └── errors_test.go          CREATE — httptest + fixture seed for error grouping
└── web/src/
    ├── api/types.ts            MODIFY — 'cache' metric, CacheSummary, cache breakdown fields, ToolsResp, DurationsResp, ErrorsResp
    ├── api.ts                  MODIFY — fetchToolStats, fetchDurations, fetchErrorGroups
    ├── mock/analytics.ts       MODIFY — cache magnitude/summary, mockToolStats, mockDurations, mockErrorGroups
    ├── mock/data.ts            MODIFY — mockApi.toolStats/durations/errorGroups delegates
    ├── pages/Analytics.tsx     MODIFY — Cache % metric + CacheHero, DurationCards, ToolsPanel
    └── pages/Overview.tsx      MODIFY — clickable TriageRail → ErrorDrilldown modal with session links
```

All Go commands run from `/Volumes/Work/swarmery/tools/swarmery`; all npm commands from `/Volumes/Work/swarmery/tools/swarmery/web`. Conventional commits per task; each of the 4 features (Tasks 1–3, 4–5, 6–7, 8–9) is independently shippable.

---

### Task 1: Backend — `metric=cache` in `/api/stats/timeseries` with pricing-backed savings summary

**Files:**
- Modify: `/Volumes/Work/swarmery/tools/swarmery/internal/api/analytics_test.go` (seed turns INSERT at ~lines 51–56; new test + helper appended at end of file)
- Modify: `/Volumes/Work/swarmery/tools/swarmery/internal/api/analytics.go` (imports ~line 21–27; `timeseriesDTO` ~line 134–144; `validTimeseries` ~line 149–157; `statsTimeseries` ~line 160–171; new `timeseriesCache` function appended after `statsTimeseries`, ~line 304)

- [x] **Step 1.1 — failing test.** In `analytics_test.go`, replace the turns seed (the `INSERT INTO turns` `mustExec` at ~line 51) with one that includes `tokens_cache_read`:

```go
	mustExec(`INSERT INTO turns (session_id, seq, role, model, started_at, tokens_in, tokens_out, tokens_cache_read, cost_usd) VALUES
		(1, 0, 'assistant', 'claude-fable-5', ?, 100, 50, 900,  0.5),
		(2, 0, 'assistant', 'cheap-model',    ?, 10,  5,  40,   0.25),
		(3, 0, 'assistant', 'mystery-model',  ?, 30,  20, NULL, NULL),
		(4, 0, 'assistant', 'claude-fable-5', ?, 7,   7,  100,  1.0)`,
		today, today, day3, day20)
```

(No existing assertion touches cache columns, so this is additive.) Then append to the file:

```go
func almostEq(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// Cache metric (analytics uplift): hit rate = cache_read / (cache_read + tokens_in)
// per day per pivot member, plus a range summary priced from config/pricing.json.
func TestStatsTimeseriesCache(t *testing.T) {
	srv := analyticsServer(t)

	t.Run("hit rate by project", func(t *testing.T) {
		var ts timeseriesDTO
		getJSON(t, srv.URL+"/api/stats/timeseries?metric=cache&group=project", &ts)
		byKey := map[string]seriesDTO{}
		for _, s := range ts.Series {
			byKey[s.Key] = s
		}
		alpha, ok := byKey["-work-alpha"]
		if !ok {
			t.Fatalf("no alpha series: %+v", ts.Series)
		}
		// alpha today: cache 900+40=940 vs input 100+10=110 → 940/1050
		want := 940.0 / 1050.0
		if got := alpha.Values[len(alpha.Values)-1]; !almostEq(got, want) {
			t.Errorf("alpha today hit rate = %v, want %v", got, want)
		}
		if !almostEq(alpha.Total, want) { // alpha's only in-range traffic is today
			t.Errorf("alpha range hit rate = %v, want %v", alpha.Total, want)
		}
		// beta day3: NULL cache over 30 input tokens → series present at rate 0
		beta, ok := byKey["-work-beta"]
		if !ok {
			t.Fatalf("no beta series: %+v", ts.Series)
		}
		if beta.Total != 0 {
			t.Errorf("beta hit rate = %v, want 0", beta.Total)
		}
	})

	t.Run("range summary with real cache pricing", func(t *testing.T) {
		var ts timeseriesDTO
		getJSON(t, srv.URL+"/api/stats/timeseries?metric=cache&group=model", &ts)
		if ts.Cache == nil {
			t.Fatal("cache summary missing")
		}
		if ts.Cache.CacheReadTokens != 940 || ts.Cache.InputTokens != 140 {
			t.Errorf("tokens = %d/%d, want 940/140", ts.Cache.CacheReadTokens, ts.Cache.InputTokens)
		}
		if !almostEq(ts.Cache.HitRate, 940.0/1080.0) {
			t.Errorf("hit rate = %v, want %v", ts.Cache.HitRate, 940.0/1080.0)
		}
		// Only claude-fable-5 is in pricing.json (input 10, cache_read 1):
		// saved = 900 × (10−1)/1e6 = 0.0081. cheap-model's 40 cached tokens are
		// unpriceable → excluded (honesty rule).
		if ts.Cache.SavedUSD == nil || !almostEq(*ts.Cache.SavedUSD, 0.0081) {
			t.Errorf("saved = %v, want 0.0081", ts.Cache.SavedUSD)
		}
	})

	t.Run("cache rejects agent pivot", func(t *testing.T) {
		res, err := http.Get(srv.URL + "/api/stats/timeseries?metric=cache&group=agent")
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", res.StatusCode)
		}
	})
}
```

Add `"math"` to the test file's imports (`"net/http"` is already there via the existing import block — if not present, add it too).

- [x] **Step 1.2 — run, expect failure.**
```bash
cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/api -run TestStatsTimeseriesCache
```
Expected: compile error `ts.Cache undefined (type timeseriesDTO has no field or method Cache)` — the DTO and metric don't exist yet.

- [x] **Step 1.3 — implement.** In `analytics.go`:

(a) Add the cost import to the import block:
```go
	"github.com/atretyak1985/swarmery/tools/swarmery/internal/cost"
```

(b) Extend `validTimeseries` (add a case before the closing `return false`):
```go
	case "cache":
		// hit rate lives on turns; agent pivot is deliberately excluded — the
		// orchestrator's cache dwarfs subagents and the ratio mix misleads.
		return group == "project" || group == "model"
```

(c) Add to `timeseriesDTO` (after the `Approx` field):
```go
	// Cache is set only for metric=cache: range-total cache economics.
	Cache *cacheSummaryDTO `json:"cache,omitempty"`
```

(d) In `statsTimeseries`, immediately after the `parseRange` error check, add:
```go
	if metric == "cache" {
		h.timeseriesCache(w, group, dr)
		return
	}
```

(e) Append after `statsTimeseries`:

```go
// cacheSummaryDTO is the range-total cache economics attached to a
// metric=cache timeseries. saved_usd follows the honesty rule: it sums only
// models present in the pricing table (REAL per-model cache_read rates from
// config/pricing.json via internal/cost); nil when no cached token was
// priceable — never a fabricated 10%-of-input guess.
type cacheSummaryDTO struct {
	HitRate         float64  `json:"hit_rate"`
	CacheReadTokens int64    `json:"cache_read_tokens"`
	InputTokens     int64    `json:"input_tokens"`
	SavedUSD        *float64 `json:"saved_usd"`
}

// timeseriesCache serves metric=cache: the per-day cache hit rate
// SUM(tokens_cache_read) / (SUM(tokens_cache_read)+SUM(tokens_in)) per group
// member. Values are 0..1 fractions — NOT additive, so the UI must not stack
// them. Savings: each cache-read token would have cost the input rate
// uncached → saved = Σ_model cache_read × (input − cache_read) / 1e6.
func (h *Handler) timeseriesCache(w http.ResponseWriter, group string, dr dateRange) {
	rows, err := h.DB.Query(`
		SELECT t.started_at, p.slug, p.name,
		       COALESCE(t.model, s.model, 'unknown') AS model,
		       COALESCE(t.tokens_cache_read, 0), COALESCE(t.tokens_in, 0)
		  FROM turns t
		  JOIN sessions s ON s.id = t.session_id
		  JOIN projects p ON p.id = s.project_id
		 WHERE t.started_at >= ? AND t.started_at < ? AND p.archived = 0`, dr.start, dr.end)
	if err != nil {
		writeErr(w, err)
		return
	}
	defer rows.Close()

	type acc struct {
		name       string
		num, den   []float64
		tNum, tDen float64
	}
	series := map[string]*acc{}
	var totCache, totIn int64
	modelCache := map[string]int64{}
	for rows.Next() {
		var startedAt, slug, model string
		var name sql.NullString
		var cr, tin int64
		if err := rows.Scan(&startedAt, &slug, &name, &model, &cr, &tin); err != nil {
			writeErr(w, err)
			return
		}
		day, ok := localDay(startedAt)
		if !ok {
			continue
		}
		idx, ok := dr.index[day]
		if !ok {
			continue
		}
		key, label := slug, projLabel(name, slug)
		if group == "model" {
			key, label = model, model
		}
		a := series[key]
		if a == nil {
			a = &acc{name: label, num: make([]float64, len(dr.days)), den: make([]float64, len(dr.days))}
			series[key] = a
		}
		a.num[idx] += float64(cr)
		a.den[idx] += float64(cr + tin)
		a.tNum += float64(cr)
		a.tDen += float64(cr + tin)
		totCache += cr
		totIn += tin
		modelCache[model] += cr
	}
	if err := rows.Err(); err != nil {
		writeErr(w, err)
		return
	}

	out := timeseriesDTO{
		From: dr.days[0], To: dr.days[len(dr.days)-1],
		Metric: "cache", Group: group, Buckets: dr.days,
		Series: make([]seriesDTO, 0, len(series)),
	}
	for key, a := range series {
		if a.tDen == 0 {
			continue // no token traffic at all — no rate to report
		}
		s := seriesDTO{Key: key, Name: a.name, Total: a.tNum / a.tDen, Values: make([]float64, len(dr.days))}
		for i := range a.num {
			if a.den[i] > 0 {
				s.Values[i] = a.num[i] / a.den[i]
			}
		}
		out.Series = append(out.Series, s)
	}
	sort.Slice(out.Series, func(i, j int) bool {
		if out.Series[i].Total != out.Series[j].Total {
			return out.Series[i].Total > out.Series[j].Total
		}
		return out.Series[i].Key < out.Series[j].Key
	})

	summary := &cacheSummaryDTO{CacheReadTokens: totCache, InputTokens: totIn}
	if d := totCache + totIn; d > 0 {
		summary.HitRate = float64(totCache) / float64(d)
	}
	table := cost.Default()
	saved, priced := 0.0, false
	for model, cr := range modelCache {
		if cr == 0 {
			continue
		}
		if p, ok := table.PriceFor(model); ok {
			saved += float64(cr) / 1e6 * (p.Input - p.CacheRead)
			priced = true
		}
	}
	if priced {
		summary.SavedUSD = &saved
	}
	out.Cache = summary
	writeJSON(w, out, nil)
}
```

- [x] **Step 1.4 — run, expect pass.**
```bash
cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/api -run 'TestStatsTimeseries|TestStatsTimeseriesCache' && go vet ./internal/api
```
Both the new test and the pre-existing `TestStatsTimeseries` must pass (the seed change is additive).

- [x] **Step 1.5 — commit.**
```bash
git add internal/api/analytics.go internal/api/analytics_test.go
git commit -m "feat(swarmery): cache hit-rate metric in stats timeseries with pricing-backed savings"
```

---

### Task 2: Backend — cache columns in `/api/stats/breakdown`

**Files:**
- Modify: `/Volumes/Work/swarmery/tools/swarmery/internal/api/analytics_test.go` (append test)
- Modify: `/Volumes/Work/swarmery/tools/swarmery/internal/api/analytics.go` (`breakdownRow` ~line 308–317; `breakdownTurns` ~line 349–395)

- [x] **Step 2.1 — failing test.** Append to `analytics_test.go`:

```go
func TestStatsBreakdownCache(t *testing.T) {
	srv := analyticsServer(t)
	var rows []breakdownRow
	getJSON(t, srv.URL+"/api/stats/breakdown?by=project", &rows)
	byKey := map[string]breakdownRow{}
	for _, r := range rows {
		byKey[r.Key] = r
	}
	alpha := byKey["-work-alpha"]
	if alpha.TokensCacheRead == nil || *alpha.TokensCacheRead != 940 {
		t.Errorf("alpha cache read = %v, want 940", alpha.TokensCacheRead)
	}
	if alpha.CacheHitRate == nil || !almostEq(*alpha.CacheHitRate, 940.0/1050.0) {
		t.Errorf("alpha hit rate = %v, want %v", alpha.CacheHitRate, 940.0/1050.0)
	}
	// beta: 0 cached over 30 input tokens → an honest 0.0, not null
	beta := byKey["-work-beta"]
	if beta.CacheHitRate == nil || *beta.CacheHitRate != 0 {
		t.Errorf("beta hit rate = %v, want 0", beta.CacheHitRate)
	}
}
```

- [x] **Step 2.2 — run, expect failure.**
```bash
cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/api -run TestStatsBreakdownCache
```
Expected: compile error `alpha.TokensCacheRead undefined`.

- [x] **Step 2.3 — implement.** In `analytics.go`:

(a) Add to `breakdownRow` after `TokensOut`:
```go
	// Cache columns (analytics uplift): populated for project|model rows,
	// null on agent|skill rows — same nullable contract as cost_usd.
	TokensCacheRead *int64   `json:"tokens_cache_read"`
	CacheHitRate    *float64 `json:"cache_hit_rate"`
```

(b) In `breakdownTurns`, add the cache sum to the SELECT (after the `tout` line):
```sql
			       COALESCE(SUM(t.tokens_cache_read), 0) AS tcr,
```
so the query reads:
```go
	rows, err := h.DB.Query(`
		SELECT `+keyExpr+` AS k, p.name,
		       COALESCE(SUM(t.cost_usd), 0)   AS cost,
		       COUNT(t.cost_usd)              AS priced,
		       COALESCE(SUM(t.tokens_in), 0)  AS tin,
		       COALESCE(SUM(t.tokens_out), 0) AS tout,
		       COALESCE(SUM(t.tokens_cache_read), 0) AS tcr,
		       COUNT(DISTINCT t.session_id)   AS sess
		  FROM turns t
		  JOIN sessions s ON s.id = t.session_id
		  JOIN projects p ON p.id = s.project_id
		 WHERE t.started_at >= ? AND t.started_at < ? AND p.archived = 0
		 GROUP BY k
		 ORDER BY cost DESC, k`, dr.start, dr.end)
```

(c) Extend the scan loop: declare `var tcr int64`, scan in order `(&key, &name, &cost, &priced, &tin, &tout, &tcr, &sess)`, and after building `row` add:
```go
		tcrV := tcr
		row.TokensCacheRead = &tcrV
		if den := tcr + tin; den > 0 {
			hr := float64(tcr) / float64(den)
			row.CacheHitRate = &hr
		}
```

- [x] **Step 2.4 — run, expect pass.**
```bash
cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/api -run 'TestStatsBreakdown|TestStatsBreakdownCache|TestStatsAgentCost'
```

- [x] **Step 2.5 — commit.**
```bash
git add internal/api/analytics.go internal/api/analytics_test.go
git commit -m "feat(swarmery): cache read tokens + hit rate columns in stats breakdown"
```

---

### Task 3: Frontend — "Cache %" metric toggle, CacheHero card, cache breakdown columns

**Files:**
- Modify: `/Volumes/Work/swarmery/tools/swarmery/web/src/api/types.ts` (analytics section ~lines 340–395)
- Modify: `/Volumes/Work/swarmery/tools/swarmery/web/src/mock/analytics.ts` (`magnitude` ~line 68–76; `mockTimeseries` ~line 76–101; `mockBreakdown` rows ~line 110–127)
- Modify: `/Volumes/Work/swarmery/tools/swarmery/web/src/pages/Analytics.tsx` (METRICS ~line 36; `pivotsFor` ~line 46; `fmtValue` ~line 75; `HeroInsight` call site ~line 693; `MainChart` Area ~line 385–400; `BreakdownPanel` ~line 456–504 and its call site ~line 717)

- [x] **Step 3.1 — types.** In `types.ts`:

(a) Replace `export type AnalyticsMetric = 'cost' | 'tokens' | 'runs';` with:
```ts
export type AnalyticsMetric = 'cost' | 'tokens' | 'runs' | 'cache';
```

(b) Add after the `AnalyticsDimension` line:
```ts
/** Range-total cache economics for metric=cache (analytics uplift). */
export interface CacheSummary {
  /** SUM(cache_read) / (SUM(cache_read) + SUM(tokens_in)) over the range, 0..1. */
  hit_rate: number;
  cache_read_tokens: number;
  input_tokens: number;
  /**
   * Estimated $ saved from REAL per-model cache_read pricing
   * (config/pricing.json); null when no cached model is in the pricing table.
   */
  saved_usd: number | null;
}
```

(c) Add to `TimeseriesResp` after `approx: boolean;`:
```ts
  /** Present only for metric=cache. Series values are 0..1 fractions — do not stack. */
  cache?: CacheSummary;
```

(d) Add to `BreakdownRow` after `tokens_out`:
```ts
  /** Cache columns (analytics uplift): set on project|model rows, null on agent|skill. */
  tokens_cache_read?: number | null;
  cache_hit_rate?: number | null;
```

- [x] **Step 3.2 — mock fixtures.** In `mock/analytics.ts`:

(a) In `magnitude`, add before the `if (metric === 'cost')` line:
```ts
  if (metric === 'cache') return Number((0.55 + base * 0.42).toFixed(3));
```

(b) In `mockTimeseries`, replace the `const total = …; return { key, name, total: …, values };` pair inside the `.map` with:
```ts
      const values = buckets.map((day) => magnitude(metric, key, day));
      const total =
        metric === 'cache'
          ? Number(
              (
                values.reduce((a, v) => a + v, 0) /
                Math.max(1, values.filter((v) => v > 0).length)
              ).toFixed(3),
            )
          : Number(values.reduce((a, v) => a + v, 0).toFixed(2));
      return { key, name, total, values };
```

(c) In `mockTimeseries`'s return object, add after `approx: false,`:
```ts
    ...(metric === 'cache'
      ? {
          cache: {
            hit_rate: 0.872,
            cache_read_tokens: 41_200_000,
            input_tokens: 6_050_000,
            saved_usd: 312.4,
          },
        }
      : {}),
```

(d) In `mockBreakdown`'s row object, add after `tokens_out`:
```ts
      tokens_cache_read: hasCost ? Math.round(tokens * 6.4) : null,
      cache_hit_rate: hasCost ? Number((0.6 + rand(`${key}|hr`) * 0.35).toFixed(3)) : null,
```

- [x] **Step 3.3 — Analytics.tsx.**

(a) METRICS:
```ts
const METRICS: { v: AnalyticsMetric; label: string }[] = [
  { v: 'cost', label: '$ Cost' },
  { v: 'tokens', label: 'Tokens' },
  { v: 'runs', label: 'Runs' },
  { v: 'cache', label: 'Cache %' },
];
```

(b) `pivotsFor`:
```ts
function pivotsFor(metric: AnalyticsMetric): AnalyticsDimension[] {
  if (metric === 'runs') return ['agent', 'skill'];
  if (metric === 'cache') return ['project', 'model'];
  return ['project', 'model', 'agent'];
}
```

(c) `fmtValue` — add before the runs fallback:
```ts
  if (metric === 'cache') return `${(n * 100).toFixed(1)}%`;
```

(d) `MainChart` — hit rates are not additive; render cache series unstacked. The component already receives `metric`; change the `<Area …>` props `stackId="1"` and `fillOpacity={0.22}` to:
```tsx
                stackId={metric === 'cache' ? s.key : '1'}
                fillOpacity={metric === 'cache' ? 0.08 : 0.22}
```
(a per-series `stackId` means every series is its own one-member stack — overlaid lines, not a sum).

(e) Add a `CacheHero` component after `HeroInsight`:
```tsx
function CacheHero({ series }: { series: TimeseriesResp }): JSX.Element | null {
  const c = series.cache;
  if (c === undefined) return null;
  const pct = (c.hit_rate * 100).toFixed(1);
  return (
    <div className="mt-[18px] flex flex-wrap items-center gap-x-7 gap-y-4 rounded-[14px] border border-line bg-surface px-5 py-4">
      <div className="min-w-0 flex-[1_1_300px]">
        <div className="font-display text-[20px] font-medium leading-[1.3] tracking-[-0.01em] text-ink text-balance">
          Cache served {pct}% of prompt tokens this range
          {c.saved_usd !== null ? ` — saving ~${fmtCost(c.saved_usd)} vs full-price input.` : '.'}
        </div>
        <div className="mt-[7px] font-mono text-[10.5px] text-ink-dim">
          {fmtTokens(c.cache_read_tokens)} cache reads · {fmtTokens(c.input_tokens)} uncached input
          {c.saved_usd === null && ' — no cached model has a pricing entry, so no $ estimate'}
        </div>
      </div>
      <div className="flex flex-wrap gap-[22px]">
        <div>
          <div className="font-mono text-[9.5px] uppercase tracking-[0.1em] text-ink-faint">Hit rate</div>
          <div className="mt-1 font-display text-[18px] font-semibold text-ink">{pct}%</div>
        </div>
        <div>
          <div className="font-mono text-[9.5px] uppercase tracking-[0.1em] text-ink-faint">Est. saved</div>
          <div className="mt-1 font-display text-[18px] font-semibold text-green">
            {c.saved_usd !== null ? fmtCost(c.saved_usd) : '—'}
          </div>
        </div>
      </div>
    </div>
  );
}
```

(f) Replace the hero call site (`{series !== null && series.series.length > 0 && (<HeroInsight series={series} metric={metric} />)}`) with:
```tsx
      {series !== null && series.series.length > 0 &&
        (metric === 'cache' ? (
          <CacheHero series={series} />
        ) : (
          <HeroInsight series={series} metric={metric} />
        ))}
```

(g) `BreakdownPanel` — add a `metric` prop and a cache view. Replace the whole component with:
```tsx
function BreakdownPanel({
  rows,
  pivot,
  metric,
}: {
  rows: BreakdownRow[];
  pivot: AnalyticsDimension;
  metric: AnalyticsMetric;
}): JSX.Element {
  const cacheView = metric === 'cache';
  // Any $ in this pivot? project/model/agent carry cost; skill never does.
  const hasCost = rows.some((r) => r.cost_usd !== null);
  const hasRuns = rows.some((r) => r.runs !== null);
  // Rank/bar by the dominant measure: hit rate in cache view, else cost, else runs.
  const primary = (r: BreakdownRow): number =>
    cacheView ? (r.cache_hit_rate ?? 0) : hasCost ? (r.cost_usd ?? 0) : (r.runs ?? 0);
  const max = rows.reduce((m, r) => Math.max(m, primary(r)), 0);

  if (rows.length === 0) return <Empty>no {pivot} activity in this range</Empty>;

  return (
    <div className="flex flex-col gap-2.5">
      {rows.map((r) => {
        const color = seriesColor(pivot, r.key);
        return (
          <div key={r.key}>
            <div className="flex items-baseline gap-2 font-mono text-[11.5px]">
              <span className="h-2 w-2 shrink-0 rounded-[2px]" style={{ background: color }} />
              <span className="min-w-0 flex-1 truncate text-ink-3">{r.name}</span>
              {cacheView ? (
                <>
                  <span className="text-ink">
                    {r.cache_hit_rate !== null && r.cache_hit_rate !== undefined
                      ? `${(r.cache_hit_rate * 100).toFixed(1)}%`
                      : '—'}
                  </span>
                  <span className="w-16 text-right text-ink-faint">
                    {fmtTokens(r.tokens_cache_read ?? 0)}
                  </span>
                </>
              ) : (
                <>
                  {hasCost && <span className="text-ink">{fmtCost(r.cost_usd)}</span>}
                  {hasRuns && (
                    <span className="w-14 text-right text-ink-dim">{r.runs ?? 0} runs</span>
                  )}
                  <span className="w-16 text-right text-ink-faint">
                    {hasCost
                      ? fmtTokens((r.tokens_in ?? 0) + (r.tokens_out ?? 0))
                      : r.last_used !== null
                        ? fmtAgo(r.last_used)
                        : '—'}
                  </span>
                </>
              )}
            </div>
            <Bar pct={max > 0 ? primary(r) / max : 0} color={color} />
          </div>
        );
      })}
      {pivot === 'skill' && (
        <p className="mt-1 font-mono text-[10px] text-ink-faint">
          skills run inside a turn, not as their own — no independent $ to attribute.
        </p>
      )}
    </div>
  );
}
```

(h) Update the call site: `<BreakdownPanel rows={breakdown} pivot={pivot} metric={metric} />`.

- [x] **Step 3.4 — gate.**
```bash
cd /Volumes/Work/swarmery/tools/swarmery/web && npm run build
```
Expected: tsc + vite succeed. Then manual check:
```bash
VITE_MOCK=1 npm run dev
```
Open Analytics → click "Cache %": chart shows overlaid (unstacked) rate lines, hero shows "~87.2%… saving ~$312.40", breakdown shows `%` + cache-token columns; other metrics unchanged.

- [x] **Step 3.5 — commit.**
```bash
git add web/src/api/types.ts web/src/mock/analytics.ts web/src/pages/Analytics.tsx
git commit -m "feat(swarmery): Cache % metric on Analytics — hero savings card + cache breakdown"
```

---

### Task 4: Backend — `GET /api/stats/tools`

**Files:**
- Create: `/Volumes/Work/swarmery/tools/swarmery/internal/api/tools_test.go`
- Create: `/Volumes/Work/swarmery/tools/swarmery/internal/api/tools.go`
- Modify: `/Volumes/Work/swarmery/tools/swarmery/internal/api/routes.go` (after the `/api/stats/matrix` line, ~line 43)

- [x] **Step 4.1 — failing test.** Create `tools_test.go`:

```go
package api

import (
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// toolsServer seeds tool_call events across two projects: Bash calls on the
// main transcript and one inside a debugger sidechain (parented to its
// subagent_start — the attribution the ingester actually stores), a denied
// call on beta, and a Read call outside the default 14-day range.
func toolsServer(t *testing.T) *httptest.Server {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "tools.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	const tsFmt = "2006-01-02T15:04:05.000Z"
	now := time.Now()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	today := todayStart.Add(12 * time.Hour).UTC().Format(tsFmt)
	day20 := todayStart.AddDate(0, 0, -20).Add(12 * time.Hour).UTC().Format(tsFmt)

	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("exec: %v\n%s", err, q)
		}
	}

	mustExec(`INSERT INTO projects (id, path, slug, name, first_seen) VALUES
		(1, '/work/alpha', '-work-alpha', 'Alpha', ?),
		(2, '/work/beta',  '-work-beta',  NULL,    ?)`, day20, day20)
	mustExec(`INSERT INTO sessions (id, project_id, session_uuid, model, status, started_at) VALUES
		(1, 1, 'u1', 'claude-fable-5', 'active',    ?),
		(2, 2, 'u2', 'claude-fable-5', 'completed', ?)`, today, today)

	// The debugger's subagent_start: sidechain tool events are parented to it.
	mustExec(`INSERT INTO events (id, session_id, ts, type, tool_name, status, duration_ms, payload, dedup_key) VALUES
		(10, 1, ?, 'subagent_start', 'Agent', 'ok', 60000, '{"subagent_type":"core:debugger"}', 'sub1')`, today)

	// Bash: 3 ok on main, 1 error inside the debugger, 1 denied on beta (no duration).
	mustExec(`INSERT INTO events (session_id, ts, type, tool_name, status, duration_ms, parent_event_id, dedup_key) VALUES
		(1, ?, 'tool_call', 'Bash', 'ok',     100,  NULL, 'b1'),
		(1, ?, 'tool_call', 'Bash', 'ok',     200,  NULL, 'b2'),
		(1, ?, 'tool_call', 'Bash', 'ok',     1000, NULL, 'b3'),
		(1, ?, 'tool_call', 'Bash', 'error',  400,  10,   'b4'),
		(2, ?, 'tool_call', 'Bash', 'denied', NULL, NULL, 'b5')`,
		today, today, today, today, today)

	// Read: one in range, one 20 days back (excluded).
	mustExec(`INSERT INTO events (session_id, ts, type, tool_name, status, duration_ms, dedup_key) VALUES
		(1, ?, 'tool_call', 'Read', 'ok', 50, 'r1'),
		(1, ?, 'tool_call', 'Read', 'ok', 70, 'r2')`, today, day20)

	h, err := NewServer(db, false)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func TestStatsTools(t *testing.T) {
	srv := toolsServer(t)

	var out toolsDTO
	getJSON(t, srv.URL+"/api/stats/tools", &out)
	byTool := map[string]toolStatDTO{}
	for _, tl := range out.Tools {
		byTool[tl.Tool] = tl
	}

	bash := byTool["Bash"]
	if bash.Calls != 5 || bash.Errors != 1 || bash.Denied != 1 {
		t.Fatalf("Bash = %+v, want 5 calls / 1 error / 1 denied", bash)
	}
	// durations [100,200,400,1000] (denied carried none): avg 425, p95 = ceil(0.95×4)=4th → 1000
	if bash.AvgMs == nil || *bash.AvgMs != 425 {
		t.Errorf("Bash avg = %v, want 425", bash.AvgMs)
	}
	if bash.P95Ms == nil || *bash.P95Ms != 1000 {
		t.Errorf("Bash p95 = %v, want 1000", bash.P95Ms)
	}
	agents := map[string]toolAgentDTO{}
	for _, a := range bash.Agents {
		agents[a.Agent] = a
	}
	if a := agents["main"]; a.Calls != 4 || a.Errors != 0 {
		t.Errorf("main split = %+v, want 4 calls 0 errors", a)
	}
	if a := agents["debugger"]; a.Calls != 1 || a.Errors != 1 { // "core:debugger" folded
		t.Errorf("debugger split = %+v, want 1 call 1 error", a)
	}

	if byTool["Read"].Calls != 1 { // the day20 row is out of range
		t.Errorf("Read calls = %d, want 1", byTool["Read"].Calls)
	}
	if byTool["Agent"].Calls != 1 { // subagent_start counts as an Agent tool call
		t.Errorf("Agent calls = %d, want 1", byTool["Agent"].Calls)
	}
	if out.Tools[0].Tool != "Bash" { // ranked by calls desc
		t.Errorf("first tool = %q, want Bash", out.Tools[0].Tool)
	}

	// ?project= filters by slug: beta's denied Bash call disappears.
	var alpha toolsDTO
	getJSON(t, srv.URL+"/api/stats/tools?project=-work-alpha", &alpha)
	for _, tl := range alpha.Tools {
		if tl.Tool == "Bash" && (tl.Calls != 4 || tl.Denied != 0) {
			t.Errorf("filtered Bash = %+v, want 4 calls 0 denied", tl)
		}
	}
}
```

- [x] **Step 4.2 — run, expect failure.**
```bash
cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/api -run TestStatsTools
```
Expected: compile error `undefined: toolsDTO`.

- [x] **Step 4.3 — implement.** Create `tools.go`:

```go
package api

// Analytics uplift: GET /api/stats/tools — per-tool call/error/denied counts
// and duration stats (avg + p95) over a local-day range, with a per-agent
// split for the expandable row in the Tools panel (web/src/pages/Analytics.tsx).
//
// p95 is computed in Go after fetching per-tool durations: SQLite ships no
// percentile aggregate without extensions, and a date-bounded range holds at
// most tens of thousands of events — a single fetch + sort is simpler and
// plenty fast.
//
// Agent attribution uses what the ingester actually stores (events.agent_id
// is never populated — see analytics.go's header): a sidechain tool event is
// parented (parent_event_id, adoptOrphanSidechainEvents) to its
// subagent_start, whose payload carries subagent_type; a NULL parent is the
// orchestrator ("main"). events.turn_id is deliberately NOT used — openToolCall
// zeroes it for sidechain events.

import (
	"database/sql"
	"net/http"
	"sort"
)

type toolAgentDTO struct {
	Agent  string `json:"agent"`
	Calls  int64  `json:"calls"`
	Errors int64  `json:"errors"`
}

type toolStatDTO struct {
	Tool   string         `json:"tool"`
	Calls  int64          `json:"calls"`
	Errors int64          `json:"errors"`
	Denied int64          `json:"denied"`
	AvgMs  *float64       `json:"avg_ms"` // nil when no call carried a duration
	P95Ms  *int64         `json:"p95_ms"` // nil when no call carried a duration
	Agents []toolAgentDTO `json:"agents"`
}

type toolsDTO struct {
	From  string        `json:"from"`
	To    string        `json:"to"`
	Tools []toolStatDTO `json:"tools"`
}

// GET /api/stats/tools?from&to&project — project is an optional slug filter.
func (h *Handler) statsTools(w http.ResponseWriter, r *http.Request) {
	dr, err := parseRange(r)
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusBadRequest)
		return
	}
	q := `
		SELECT e.tool_name, COALESCE(e.status, ''), e.duration_ms,
		       COALESCE(pe.type, ''), json_extract(pe.payload, '$.subagent_type')
		  FROM events e
		  JOIN sessions s ON s.id = e.session_id
		  JOIN projects p ON p.id = s.project_id
		  LEFT JOIN events pe ON pe.id = e.parent_event_id
		 WHERE e.tool_name IS NOT NULL
		   AND e.type IN ('tool_call', 'skill_use', 'subagent_start')
		   AND e.ts >= ? AND e.ts < ? AND p.archived = 0`
	args := []any{dr.start, dr.end}
	if slug := r.URL.Query().Get("project"); slug != "" {
		q += ` AND p.slug = ?`
		args = append(args, slug)
	}
	rows, err := h.DB.Query(q, args...)
	if err != nil {
		writeErr(w, err)
		return
	}
	defer rows.Close()

	type agg struct {
		calls, errors, denied int64
		durations             []int64
		agents                map[string]*toolAgentDTO
	}
	acc := map[string]*agg{}
	for rows.Next() {
		var tool, status, parentType string
		var durMs sql.NullInt64
		var subType sql.NullString
		if err := rows.Scan(&tool, &status, &durMs, &parentType, &subType); err != nil {
			writeErr(w, err)
			return
		}
		a := acc[tool]
		if a == nil {
			a = &agg{agents: map[string]*toolAgentDTO{}}
			acc[tool] = a
		}
		a.calls++
		switch status {
		case "error":
			a.errors++
		case "denied":
			a.denied++
		}
		if durMs.Valid {
			a.durations = append(a.durations, durMs.Int64)
		}
		agent := "main"
		if parentType == "subagent_start" && subType.Valid && subType.String != "" {
			agent = normAgentType(subType.String)
		}
		ag := a.agents[agent]
		if ag == nil {
			ag = &toolAgentDTO{Agent: agent}
			a.agents[agent] = ag
		}
		ag.Calls++
		if status == "error" {
			ag.Errors++
		}
	}
	if err := rows.Err(); err != nil {
		writeErr(w, err)
		return
	}

	out := toolsDTO{From: dr.days[0], To: dr.days[len(dr.days)-1], Tools: make([]toolStatDTO, 0, len(acc))}
	for tool, a := range acc {
		ts := toolStatDTO{
			Tool: tool, Calls: a.calls, Errors: a.errors, Denied: a.denied,
			Agents: make([]toolAgentDTO, 0, len(a.agents)),
		}
		if n := len(a.durations); n > 0 {
			sort.Slice(a.durations, func(i, j int) bool { return a.durations[i] < a.durations[j] })
			var sum int64
			for _, d := range a.durations {
				sum += d
			}
			avg := float64(sum) / float64(n)
			ts.AvgMs = &avg
			idx := (n*95 + 99) / 100 // ceil(0.95 × n), 1-based
			p95 := a.durations[idx-1]
			ts.P95Ms = &p95
		}
		for _, ag := range a.agents {
			ts.Agents = append(ts.Agents, *ag)
		}
		sort.Slice(ts.Agents, func(i, j int) bool {
			if ts.Agents[i].Calls != ts.Agents[j].Calls {
				return ts.Agents[i].Calls > ts.Agents[j].Calls
			}
			return ts.Agents[i].Agent < ts.Agents[j].Agent
		})
		out.Tools = append(out.Tools, ts)
	}
	sort.Slice(out.Tools, func(i, j int) bool {
		if out.Tools[i].Calls != out.Tools[j].Calls {
			return out.Tools[i].Calls > out.Tools[j].Calls
		}
		return out.Tools[i].Tool < out.Tools[j].Tool
	})
	writeJSON(w, out, nil)
}
```

In `routes.go`, after `mux.HandleFunc("GET /api/stats/matrix", h.statsMatrix)`:
```go
	mux.HandleFunc("GET /api/stats/tools", h.statsTools)
```

- [x] **Step 4.4 — run, expect pass.**
```bash
cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/api -run TestStatsTools && go vet ./internal/api
```

- [x] **Step 4.5 — commit.**
```bash
git add internal/api/tools.go internal/api/tools_test.go internal/api/routes.go
git commit -m "feat(swarmery): per-tool usage endpoint with p95 durations and agent split"
```

---

### Task 5: Frontend — Tools panel on Analytics

**Files:**
- Modify: `/Volumes/Work/swarmery/tools/swarmery/web/src/api/types.ts` (append after `MatrixResp`)
- Modify: `/Volumes/Work/swarmery/tools/swarmery/web/src/api.ts` (after `fetchMatrix`, ~line 220; add `ToolsResp` to the type import list)
- Modify: `/Volumes/Work/swarmery/tools/swarmery/web/src/mock/analytics.ts` (append `mockToolStats`; add `ToolsResp` to type imports)
- Modify: `/Volumes/Work/swarmery/tools/swarmery/web/src/mock/data.ts` (mockApi, after the `matrix` method ~line 1201; import `mockToolStats`)
- Modify: `/Volumes/Work/swarmery/tools/swarmery/web/src/pages/Analytics.tsx` (imports; new `ToolsPanel` component after `MatrixPanel`; state + effect + section in the screen)

- [x] **Step 5.1 — types.** Append to `types.ts` after `MatrixResp`:
```ts
// --- Analytics uplift (GET /api/stats/{tools,durations,errors}) --------------

/** Per-agent share of one tool's calls; agent keys are normAgentType-folded, "main" = orchestrator. */
export interface ToolAgentSplit {
  agent: string;
  calls: number;
  errors: number;
}

/** One row of GET /api/stats/tools. avg/p95 are null when no call carried a duration. */
export interface ToolStatRow {
  tool: string;
  calls: number;
  errors: number;
  denied: number;
  avg_ms: number | null;
  p95_ms: number | null;
  agents: ToolAgentSplit[];
}

export interface ToolsResp {
  from: string;
  to: string;
  tools: ToolStatRow[];
}
```

- [x] **Step 5.2 — mock.** Append to `mock/analytics.ts` (and add `ToolsResp` to its `import type` list):
```ts
const TOOLS = ['Bash', 'Read', 'Edit', 'Grep', 'Write', 'Agent', 'Skill', 'WebFetch'];

export function mockToolStats(range: Range): ToolsResp {
  const days = resolveDays(range);
  const tools = TOOLS.map((tool) => {
    const calls = days.reduce((a, d) => a + Math.round(rand(`${tool}|${d}|c`) * 40), 0);
    const errors = Math.round(calls * rand(`${tool}|err`) * 0.06);
    const denied = tool === 'Bash' ? Math.round(calls * 0.01) : 0;
    const avg = 120 + rand(`${tool}|avg`) * 3000;
    const agents = ['main', ...AGENTS.slice(0, 3)].map((agent, i) => ({
      agent,
      calls: Math.max(1, Math.round(calls * (i === 0 ? 0.6 : 0.13))),
      errors: i === 1 ? errors : 0,
    }));
    return {
      tool,
      calls,
      errors,
      denied,
      avg_ms: Math.round(avg),
      p95_ms: Math.round(avg * 3.2),
      agents,
    };
  })
    .filter((t) => t.calls > 0)
    .sort((a, b) => b.calls - a.calls);
  return { from: days[0] ?? isoDay(), to: days[days.length - 1] ?? isoDay(), tools };
}
```
In `mock/data.ts`, add `mockToolStats` to the import from `./analytics`, `ToolsResp` to the type imports, and a delegate after the `matrix` method:
```ts
  async toolStats(range: AnalyticsRangeArg = {}): Promise<ToolsResp> {
    await delay(120);
    return mockToolStats(range);
  },
```

- [x] **Step 5.3 — fetcher.** In `api.ts` (add `ToolsResp` to the type import block), after `fetchMatrix`:
```ts
/** Per-tool call/error/denied counts + duration stats (analytics uplift). */
export function fetchToolStats(range: AnalyticsRange = {}, project?: string): Promise<ToolsResp> {
  if (MOCK) return mockApi.toolStats(range);
  const extra: Record<string, string> = {};
  if (project !== undefined) extra.project = project;
  return get(`/api/stats/tools?${rangeQuery(range, extra)}`);
}
```

- [x] **Step 5.4 — panel.** In `Analytics.tsx`:

(a) Extend imports: add `ToolsResp` to the `../api/types` type import, `fetchToolStats` to the `../api` import, and `fmtDurationMs` to the `../lib/format` import.

(b) Add after `MatrixPanel`:
```tsx
/* ----- tools panel ----- */

function ToolsPanel({ data }: { data: ToolsResp }): JSX.Element {
  const [open, setOpen] = useState<string | null>(null);
  const max = data.tools.reduce((m, t) => Math.max(m, t.calls), 0);

  if (data.tools.length === 0) return <Empty>no tool calls in this range</Empty>;

  return (
    <div className="flex flex-col gap-2.5">
      <div className="flex items-baseline gap-2 pr-0 font-mono text-[9.5px] uppercase tracking-[0.1em] text-ink-faint">
        <span className="min-w-0 flex-1">tool</span>
        <span className="w-16 text-right">calls</span>
        <span className="w-14 text-right">errors</span>
        <span className="w-14 text-right">denied</span>
        <span className="w-16 text-right">avg</span>
        <span className="w-16 text-right">p95</span>
      </div>
      {data.tools.map((t) => (
        <div key={t.tool}>
          <button
            type="button"
            onClick={() => setOpen((o) => (o === t.tool ? null : t.tool))}
            className="block w-full text-left"
            aria-expanded={open === t.tool}
          >
            <div className="flex items-baseline gap-2 font-mono text-[11.5px]">
              <span className="min-w-0 flex-1 truncate text-ink-3">
                {open === t.tool ? '▾ ' : '▸ '}
                {t.tool}
              </span>
              <span className="w-16 text-right text-ink">{t.calls}</span>
              <span className={`w-14 text-right ${t.errors > 0 ? 'text-red' : 'text-ink-faint'}`}>
                {t.errors}
              </span>
              <span className={`w-14 text-right ${t.denied > 0 ? 'text-brand' : 'text-ink-faint'}`}>
                {t.denied}
              </span>
              <span className="w-16 text-right text-ink-dim">
                {fmtDurationMs(t.avg_ms !== null ? Math.round(t.avg_ms) : null)}
              </span>
              <span className="w-16 text-right text-ink-dim">{fmtDurationMs(t.p95_ms)}</span>
            </div>
            <Bar pct={max > 0 ? t.calls / max : 0} color="#6fb4f0" />
          </button>
          {open === t.tool && (
            <div className="mt-1.5 mb-1 ml-4 flex flex-col gap-1 border-l border-line pl-3">
              {t.agents.map((a) => (
                <div
                  key={a.agent}
                  className="flex items-baseline gap-2 font-mono text-[10.5px] text-ink-dim"
                >
                  <span className="min-w-0 flex-1 truncate">{a.agent}</span>
                  <span className="w-16 text-right">{a.calls} calls</span>
                  <span className={`w-14 text-right ${a.errors > 0 ? 'text-red' : ''}`}>
                    {a.errors} err
                  </span>
                </div>
              ))}
            </div>
          )}
        </div>
      ))}
    </div>
  );
}
```

(c) In the `Analytics` screen component, add state + effect next to the matrix ones:
```tsx
  const [tools, setTools] = useState<ToolsResp | null>(null);
```
```tsx
  useEffect(() => {
    fetchToolStats({ from, to })
      .then(setTools)
      .catch(() => setTools(null));
  }, [from, to]);
```

(d) Add a section after the closing `</div>` of the breakdown/cross-tab grid (before the screen's final `</div>`):
```tsx
      <section className="mt-5">
        <SectionTitle>Tools</SectionTitle>
        <div className="rounded-[14px] border border-line px-3.5 py-3.5">
          {tools === null ? <Loading label="tools…" /> : <ToolsPanel data={tools} />}
        </div>
      </section>
```

- [x] **Step 5.5 — gate.**
```bash
cd /Volumes/Work/swarmery/tools/swarmery/web && npm run build
```
Then `VITE_MOCK=1 npm run dev`: Tools table renders with proportional bars; clicking a row expands its per-agent split.

- [x] **Step 5.6 — commit.**
```bash
git add web/src/api/types.ts web/src/api.ts web/src/mock/analytics.ts web/src/mock/data.ts web/src/pages/Analytics.tsx
git commit -m "feat(swarmery): Tools panel on Analytics with expandable per-agent split"
```

---

### Task 6: Backend — `GET /api/stats/durations`

**Files:**
- Create: `/Volumes/Work/swarmery/tools/swarmery/internal/api/durations_test.go`
- Create: `/Volumes/Work/swarmery/tools/swarmery/internal/api/durations.go`
- Modify: `/Volumes/Work/swarmery/tools/swarmery/internal/api/routes.go`

- [x] **Step 6.1 — failing test.** Create `durations_test.go`:

```go
package api

import (
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// durationsServer seeds completed sessions of 10/20/40 minutes (plus one
// active and one out-of-range), and permission_requests resolved after
// 30 s / 90 s plus one still pending.
func durationsServer(t *testing.T) *httptest.Server {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "durations.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	const tsFmt = "2006-01-02T15:04:05.000Z"
	now := time.Now()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	base := todayStart.Add(10 * time.Hour)
	at := func(d time.Duration) string { return base.Add(d).UTC().Format(tsFmt) }
	day20 := todayStart.AddDate(0, 0, -20).Add(12 * time.Hour).UTC().Format(tsFmt)

	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("exec: %v\n%s", err, q)
		}
	}

	mustExec(`INSERT INTO projects (id, path, slug, name, first_seen) VALUES
		(1, '/work/alpha', '-work-alpha', 'Alpha', ?),
		(2, '/work/beta',  '-work-beta',  NULL,    ?)`, day20, day20)

	mustExec(`INSERT INTO sessions (id, project_id, session_uuid, model, status, started_at, ended_at) VALUES
		(1, 1, 'u1', 'claude-fable-5', 'completed', ?, ?),
		(2, 1, 'u2', 'claude-fable-5', 'completed', ?, ?),
		(3, 2, 'u3', 'claude-fable-5', 'completed', ?, ?),
		(4, 1, 'u4', 'claude-fable-5', 'active',    ?, NULL),
		(5, 1, 'u5', 'claude-fable-5', 'completed', ?, ?)`,
		at(0), at(10*time.Minute), // 600 s
		at(0), at(20*time.Minute), // 1200 s
		at(0), at(40*time.Minute), // 2400 s
		at(0),
		day20, day20) // out of the default 14-day range

	mustExec(`INSERT INTO permission_requests (session_id, tool_name, request_json, status, requested_at, resolved_at) VALUES
		(1, 'Bash', '{}', 'approved', ?, ?),
		(3, 'Bash', '{}', 'denied',   ?, ?),
		(1, 'Bash', '{}', 'pending',  ?, NULL)`,
		at(time.Hour), at(time.Hour+30*time.Second),
		at(time.Hour), at(time.Hour+90*time.Second),
		at(time.Hour))

	h, err := NewServer(db, false)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func TestStatsDurations(t *testing.T) {
	srv := durationsServer(t)

	var out durationsDTO
	getJSON(t, srv.URL+"/api/stats/durations", &out)
	if out.SessionCount != 3 { // active + out-of-range excluded
		t.Fatalf("session_count = %d, want 3", out.SessionCount)
	}
	if out.AvgSessionSec == nil || *out.AvgSessionSec != 1400 { // (600+1200+2400)/3
		t.Errorf("avg session = %v, want 1400", out.AvgSessionSec)
	}
	if out.MedianSessionSec == nil || *out.MedianSessionSec != 1200 {
		t.Errorf("median session = %v, want 1200", out.MedianSessionSec)
	}
	if out.ApprovalsResolved != 2 { // pending row excluded
		t.Errorf("approvals_resolved = %d, want 2", out.ApprovalsResolved)
	}
	if out.AvgResolveSec == nil || *out.AvgResolveSec != 60 { // (30+90)/2
		t.Errorf("avg resolve = %v, want 60", out.AvgResolveSec)
	}
	if out.WaitTotalMin != 2 { // 120 s total
		t.Errorf("wait_total_min = %v, want 2", out.WaitTotalMin)
	}

	var alpha durationsDTO
	getJSON(t, srv.URL+"/api/stats/durations?project=-work-alpha", &alpha)
	if alpha.SessionCount != 2 || alpha.AvgSessionSec == nil || *alpha.AvgSessionSec != 900 {
		t.Errorf("filtered = %+v, want 2 sessions avg 900", alpha)
	}
	if alpha.ApprovalsResolved != 1 { // beta's 90 s approval filtered out
		t.Errorf("filtered approvals = %d, want 1", alpha.ApprovalsResolved)
	}
}
```

- [x] **Step 6.2 — run, expect failure.**
```bash
cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/api -run TestStatsDurations
```
Expected: compile error `undefined: durationsDTO`.

- [x] **Step 6.3 — implement.** Create `durations.go`:

```go
package api

// Analytics uplift: GET /api/stats/durations — session-length and
// approval-wait aggregates over a local-day range. Spans are computed in Go
// from the stored ISO-8601 UTC strings: the median needs the sorted set
// anyway, and Go parsing sidesteps SQLite julianday/timezone-suffix quirks.

import (
	"net/http"
	"sort"
	"time"
)

type durationsDTO struct {
	From string `json:"from"`
	To   string `json:"to"`
	// Completed sessions started in range with a recorded end.
	SessionCount     int64    `json:"session_count"`
	AvgSessionSec    *float64 `json:"avg_session_sec"`    // nil when count is 0
	MedianSessionSec *float64 `json:"median_session_sec"` // nil when count is 0
	// permission_requests rows requested in range and already resolved.
	ApprovalsResolved int64    `json:"approvals_resolved"`
	AvgResolveSec     *float64 `json:"avg_resolve_sec"` // nil when none resolved
	WaitTotalMin      float64  `json:"wait_total_min"`
}

// parseUTCts parses a stored timestamp, tolerating both RFC3339 and the
// zone-suffix-free bound form — same tolerance as localDay (analytics.go).
func parseUTCts(s string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t, err = time.Parse("2006-01-02T15:04:05", s)
		if err != nil {
			return time.Time{}, false
		}
	}
	return t, true
}

// querySpans runs a (start, end) two-column query and returns each
// non-negative span in seconds; rows with unparseable timestamps are skipped.
func (h *Handler) querySpans(q string, args []any) ([]float64, error) {
	rows, err := h.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []float64
	for rows.Next() {
		var start, end string
		if err := rows.Scan(&start, &end); err != nil {
			return nil, err
		}
		st, ok1 := parseUTCts(start)
		en, ok2 := parseUTCts(end)
		if !ok1 || !ok2 {
			continue
		}
		if d := en.Sub(st).Seconds(); d >= 0 {
			out = append(out, d)
		}
	}
	return out, rows.Err()
}

// GET /api/stats/durations?from&to&project — project is an optional slug filter.
func (h *Handler) statsDurations(w http.ResponseWriter, r *http.Request) {
	dr, err := parseRange(r)
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusBadRequest)
		return
	}
	slug := r.URL.Query().Get("project")
	out := durationsDTO{From: dr.days[0], To: dr.days[len(dr.days)-1]}

	q := `
		SELECT s.started_at, s.ended_at
		  FROM sessions s
		  JOIN projects p ON p.id = s.project_id
		 WHERE s.status = 'completed' AND s.ended_at IS NOT NULL
		   AND s.started_at >= ? AND s.started_at < ? AND p.archived = 0`
	args := []any{dr.start, dr.end}
	if slug != "" {
		q += ` AND p.slug = ?`
		args = append(args, slug)
	}
	spans, err := h.querySpans(q, args)
	if err != nil {
		writeErr(w, err)
		return
	}
	out.SessionCount = int64(len(spans))
	if n := len(spans); n > 0 {
		sort.Float64s(spans)
		var sum float64
		for _, s := range spans {
			sum += s
		}
		avg := sum / float64(n)
		out.AvgSessionSec = &avg
		var med float64
		if n%2 == 1 {
			med = spans[n/2]
		} else {
			med = (spans[n/2-1] + spans[n/2]) / 2
		}
		out.MedianSessionSec = &med
	}

	q = `
		SELECT pr.requested_at, pr.resolved_at
		  FROM permission_requests pr
		  JOIN sessions s ON s.id = pr.session_id
		  JOIN projects p ON p.id = s.project_id
		 WHERE pr.resolved_at IS NOT NULL
		   AND pr.requested_at >= ? AND pr.requested_at < ? AND p.archived = 0`
	args = []any{dr.start, dr.end}
	if slug != "" {
		q += ` AND p.slug = ?`
		args = append(args, slug)
	}
	waits, err := h.querySpans(q, args)
	if err != nil {
		writeErr(w, err)
		return
	}
	out.ApprovalsResolved = int64(len(waits))
	if n := len(waits); n > 0 {
		var sum float64
		for _, s := range waits {
			sum += s
		}
		avg := sum / float64(n)
		out.AvgResolveSec = &avg
		out.WaitTotalMin = sum / 60
	}
	writeJSON(w, out, nil)
}
```

In `routes.go`, after the tools line:
```go
	mux.HandleFunc("GET /api/stats/durations", h.statsDurations)
```

- [x] **Step 6.4 — run, expect pass.**
```bash
cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/api -run TestStatsDurations && go vet ./internal/api
```

- [x] **Step 6.5 — commit.**
```bash
git add internal/api/durations.go internal/api/durations_test.go internal/api/routes.go
git commit -m "feat(swarmery): session-duration and approval-wait stats endpoint"
```

---

### Task 7: Frontend — duration & wait stat cards on Analytics

**Files:**
- Modify: `/Volumes/Work/swarmery/tools/swarmery/web/src/api/types.ts` (append after `ToolsResp`)
- Modify: `/Volumes/Work/swarmery/tools/swarmery/web/src/api.ts` (after `fetchToolStats`)
- Modify: `/Volumes/Work/swarmery/tools/swarmery/web/src/mock/analytics.ts` + `mock/data.ts`
- Modify: `/Volumes/Work/swarmery/tools/swarmery/web/src/pages/Analytics.tsx`

- [x] **Step 7.1 — types.** Append to `types.ts`:
```ts
/** GET /api/stats/durations — session-length + approval-wait aggregates. */
export interface DurationsResp {
  from: string;
  to: string;
  session_count: number;
  avg_session_sec: number | null;
  median_session_sec: number | null;
  approvals_resolved: number;
  avg_resolve_sec: number | null;
  wait_total_min: number;
}
```

- [x] **Step 7.2 — mock.** Append to `mock/analytics.ts` (add `DurationsResp` to its type imports):
```ts
export function mockDurations(range: Range): DurationsResp {
  const days = resolveDays(range);
  const resolved = days.length * 2;
  return {
    from: days[0] ?? isoDay(),
    to: days[days.length - 1] ?? isoDay(),
    session_count: days.length * 3,
    avg_session_sec: 1860,
    median_session_sec: 1240,
    approvals_resolved: resolved,
    avg_resolve_sec: 47,
    wait_total_min: Number(((resolved * 47) / 60).toFixed(1)),
  };
}
```
In `mock/data.ts` (import `mockDurations`, type `DurationsResp`), add to `mockApi`:
```ts
  async durations(range: AnalyticsRangeArg = {}): Promise<DurationsResp> {
    await delay(100);
    return mockDurations(range);
  },
```

- [x] **Step 7.3 — fetcher.** In `api.ts` (add `DurationsResp` to type imports):
```ts
/** Session-duration + approval-wait aggregates (analytics uplift). */
export function fetchDurations(range: AnalyticsRange = {}, project?: string): Promise<DurationsResp> {
  if (MOCK) return mockApi.durations(range);
  const extra: Record<string, string> = {};
  if (project !== undefined) extra.project = project;
  return get(`/api/stats/durations?${rangeQuery(range, extra)}`);
}
```

- [x] **Step 7.4 — cards.** In `Analytics.tsx`:

(a) Imports: add `DurationsResp` (types), `fetchDurations` (api). `fmtDurationMs` is already imported from Task 5.

(b) Add after `CacheHero`:
```tsx
/* ----- duration stat cards ----- */

function fmtSec(s: number | null): string {
  return s === null ? '—' : fmtDurationMs(Math.round(s * 1000));
}

function StatCard({ label, value, sub }: { label: string; value: string; sub?: string }): JSX.Element {
  return (
    <div className="rounded-[14px] border border-line bg-surface px-5 py-4">
      <div className="font-mono text-[9.5px] uppercase tracking-[0.1em] text-ink-faint">{label}</div>
      <div className="mt-1 font-display text-[18px] font-semibold text-ink">{value}</div>
      {sub !== undefined && <div className="mt-0.5 font-mono text-[10.5px] text-ink-dim">{sub}</div>}
    </div>
  );
}
```

(c) Screen state + effect (next to the tools ones):
```tsx
  const [durations, setDurations] = useState<DurationsResp | null>(null);
```
```tsx
  useEffect(() => {
    fetchDurations({ from, to })
      .then(setDurations)
      .catch(() => setDurations(null));
  }, [from, to]);
```

(d) Render directly under the hero block (after the `HeroInsight`/`CacheHero` conditional, before the main chart card):
```tsx
      {durations !== null && (
        <div className="mt-3.5 grid gap-3.5 sm:grid-cols-3">
          <StatCard
            label="Avg session"
            value={fmtSec(durations.avg_session_sec)}
            sub={`${String(durations.session_count)} completed sessions`}
          />
          <StatCard label="Median session" value={fmtSec(durations.median_session_sec)} />
          <StatCard
            label="Approval wait"
            value={fmtSec(durations.avg_resolve_sec)}
            sub={`${durations.wait_total_min.toFixed(1)} min total · ${String(durations.approvals_resolved)} resolved`}
          />
        </div>
      )}
```

- [x] **Step 7.5 — gate.**
```bash
cd /Volumes/Work/swarmery/tools/swarmery/web && npm run build
```
Then `VITE_MOCK=1 npm run dev`: three stat cards render under the hero on Analytics.

- [x] **Step 7.6 — commit.**
```bash
git add web/src/api/types.ts web/src/api.ts web/src/mock/analytics.ts web/src/mock/data.ts web/src/pages/Analytics.tsx
git commit -m "feat(swarmery): duration and approval-wait stat cards on Analytics"
```

---

### Task 8: Backend — `GET /api/stats/errors` (normalized error groups)

**Files:**
- Create: `/Volumes/Work/swarmery/tools/swarmery/internal/api/errors_test.go`
- Create: `/Volumes/Work/swarmery/tools/swarmery/internal/api/errors.go`
- Modify: `/Volumes/Work/swarmery/tools/swarmery/internal/api/routes.go`

- [x] **Step 8.1 — failing test.** Create `errors_test.go`:

```go
package api

import (
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/atretyak1985/swarmery/tools/swarmery/internal/store"
)

// errorsServer seeds the two real error-payload shapes the ingester writes
// (ingest.go): system api_error → payload {"error":{...}}; tool failure →
// payload {"input":…, "result": "<error text>"}. Two api_errors differ only
// in the request id and must fold to ONE group.
func errorsServer(t *testing.T) (*httptest.Server, [3]string) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "errors.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	const tsFmt = "2006-01-02T15:04:05.000Z"
	now := time.Now()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	at := func(h int) string { return todayStart.Add(time.Duration(h) * time.Hour).UTC().Format(tsFmt) }
	ts10, ts11, ts12 := at(10), at(11), at(12)
	day20 := todayStart.AddDate(0, 0, -20).Add(12 * time.Hour).UTC().Format(tsFmt)

	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("exec: %v\n%s", err, q)
		}
	}

	mustExec(`INSERT INTO projects (id, path, slug, name, first_seen) VALUES
		(1, '/work/alpha', '-work-alpha', 'Alpha', ?),
		(2, '/work/beta',  '-work-beta',  NULL,    ?)`, day20, day20)
	mustExec(`INSERT INTO sessions (id, project_id, session_uuid, model, status, started_at, title) VALUES
		(1, 1, 'u1', 'claude-fable-5', 'active',    ?, 'Fix login flow'),
		(2, 2, 'u2', 'claude-fable-5', 'completed', ?, NULL)`, ts10, ts10)

	mustExec(`INSERT INTO events (session_id, ts, type, tool_name, status, payload, dedup_key) VALUES
		(1, ?, 'error', NULL, 'error',
		 '{"error":{"message":"API Error 529 overloaded (request id req_011abc)"}}', 'e1'),
		(2, ?, 'error', NULL, 'error',
		 '{"error":{"message":"API Error 529 overloaded (request id req_022xyz)"}}', 'e2'),
		(1, ?, 'tool_call', 'Bash', 'error',
		 '{"input":{"command":"npm test"},"result":"Error: ENOENT: no such file or directory, open ''/tmp/build-4821/out.log''"}', 'e3'),
		(1, ?, 'error', NULL, 'error',
		 '{"error":{"message":"API Error 529 overloaded (request id req_099old)"}}', 'e4')`,
		ts10, ts11, ts12, day20)

	h, err := NewServer(db, false)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv, [3]string{ts10, ts11, ts12}
}

func TestStatsErrors(t *testing.T) {
	srv, ts := errorsServer(t)

	var out errorsDTO
	getJSON(t, srv.URL+"/api/stats/errors", &out)
	if len(out.Groups) != 2 { // day20 row out of range
		t.Fatalf("groups = %d (%+v), want 2", len(out.Groups), out.Groups)
	}

	api := out.Groups[0] // count 2 ranks first
	if api.Key != "api error # overloaded (request id #)" {
		t.Errorf("api key = %q", api.Key)
	}
	if api.Count != 2 {
		t.Errorf("api count = %d, want 2", api.Count)
	}
	if api.LastTs != ts[1] { // newest of the group (ts11)
		t.Errorf("api last_ts = %q, want %q", api.LastTs, ts[1])
	}
	if len(api.Samples) != 2 {
		t.Fatalf("api samples = %+v, want 2 distinct sessions", api.Samples)
	}
	// ts DESC → session 2 (untitled) first, then session 1 with its title.
	if api.Samples[0].SessionID != 2 || api.Samples[0].Title != nil {
		t.Errorf("sample[0] = %+v, want session 2 untitled", api.Samples[0])
	}
	if api.Samples[1].SessionID != 1 || api.Samples[1].Title == nil || *api.Samples[1].Title != "Fix login flow" {
		t.Errorf("sample[1] = %+v, want session 1 'Fix login flow'", api.Samples[1])
	}

	tool := out.Groups[1]
	if tool.Key != "error: enoent: no such file or directory, open '/tmp/build-#/out.log'" {
		t.Errorf("tool key = %q", tool.Key)
	}
	if tool.Count != 1 || tool.LastTs != ts[2] || len(tool.Samples) != 1 || tool.Samples[0].SessionID != 1 {
		t.Errorf("tool group = %+v", tool)
	}
	if tool.Example != "Error: ENOENT: no such file or directory, open '/tmp/build-4821/out.log'" {
		t.Errorf("tool example = %q", tool.Example)
	}

	// ?project= filter: only alpha's one api_error remains in that group.
	var alpha errorsDTO
	getJSON(t, srv.URL+"/api/stats/errors?project=-work-alpha", &alpha)
	for _, g := range alpha.Groups {
		if g.Key == "api error # overloaded (request id #)" && g.Count != 1 {
			t.Errorf("filtered api count = %d, want 1", g.Count)
		}
	}
}
```

(Note the doubled single-quotes `''` inside the SQL string literal for e3 — SQL escaping, deliberate.)

- [x] **Step 8.2 — run, expect failure.**
```bash
cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/api -run TestStatsErrors
```
Expected: compile error `undefined: errorsDTO`.

- [x] **Step 8.3 — implement.** Create `errors.go`:

```go
package api

// Analytics uplift: GET /api/stats/errors — error events grouped by a
// normalized message key for the Overview error drill-down.
//
// Payload shapes (verified against internal/ingest/ingest.go):
//   - system api_error → events(type='error', status='error',
//     payload={"error": <raw JSONL error>}) — a string, or an object carrying
//     "message" (possibly nested one level as {"error":{"message":…}}).
//   - tool failure (closeToolCall) → events(status='error',
//     payload={"input": …, "result": <string error text | object>}).
//
// Normalization: lowercase → every digit-bearing token (status codes, request
// ids, hex ids, ports, paths like build-4821) collapses to "#" → whitespace
// folds → truncate to 80 runes. So "Error 529 (req_011abc)" and
// "Error 529 (req_022xyz)" share one group.

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"regexp"
	"sort"
	"strings"
)

type errorSampleDTO struct {
	SessionID int64   `json:"session_id"`
	Title     *string `json:"title"`
}

type errorGroupDTO struct {
	Key     string           `json:"key"`
	Example string           `json:"example"` // newest raw message, ≤160 runes
	Count   int64            `json:"count"`
	LastTs  string           `json:"last_ts"`
	Samples []errorSampleDTO `json:"samples"` // up to 3 distinct sessions, newest first
}

type errorsDTO struct {
	From   string          `json:"from"`
	To     string          `json:"to"`
	Groups []errorGroupDTO `json:"groups"`
}

var (
	reErrIDToken = regexp.MustCompile(`[a-z0-9_]*[0-9][a-z0-9_]*`)
	reErrSpace   = regexp.MustCompile(`\s+`)
)

// normalizeErrKey folds one raw error message to its group key.
func normalizeErrKey(msg string) string {
	k := strings.ToLower(msg)
	k = reErrIDToken.ReplaceAllString(k, "#")
	k = reErrSpace.ReplaceAllString(k, " ")
	k = strings.TrimSpace(k)
	if r := []rune(k); len(r) > 80 {
		k = string(r[:80])
	}
	return k
}

// extractErrMsg pulls a human-readable message out of one error event payload.
func extractErrMsg(typ string, toolName sql.NullString, payload sql.NullString) string {
	var p map[string]any
	if payload.Valid {
		_ = json.Unmarshal([]byte(payload.String), &p)
	}
	if typ == "error" { // system api_error: payload.error
		switch e := p["error"].(type) {
		case string:
			if e != "" {
				return e
			}
		case map[string]any:
			if m, ok := e["message"].(string); ok && m != "" {
				return m
			}
			if inner, ok := e["error"].(map[string]any); ok {
				if m, ok := inner["message"].(string); ok && m != "" {
					return m
				}
			}
			if b, err := json.Marshal(e); err == nil {
				return string(b)
			}
		}
		return "api error"
	}
	// Tool failure: payload.result carries the error text.
	switch res := p["result"].(type) {
	case string:
		if res != "" {
			return res
		}
	case map[string]any:
		if m, ok := res["message"].(string); ok && m != "" {
			return m
		}
		if b, err := json.Marshal(res); err == nil {
			return string(b)
		}
	}
	if toolName.Valid && toolName.String != "" {
		return toolName.String + " error"
	}
	return "error"
}

// GET /api/stats/errors?from&to&project — project is an optional slug filter.
func (h *Handler) statsErrors(w http.ResponseWriter, r *http.Request) {
	dr, err := parseRange(r)
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusBadRequest)
		return
	}
	q := `
		SELECT e.type, e.tool_name, e.payload, e.ts, s.id, s.title
		  FROM events e
		  JOIN sessions s ON s.id = e.session_id
		  JOIN projects p ON p.id = s.project_id
		 WHERE e.status = 'error'
		   AND e.ts >= ? AND e.ts < ? AND p.archived = 0`
	args := []any{dr.start, dr.end}
	if slug := r.URL.Query().Get("project"); slug != "" {
		q += ` AND p.slug = ?`
		args = append(args, slug)
	}
	q += ` ORDER BY e.ts DESC`
	rows, err := h.DB.Query(q, args...)
	if err != nil {
		writeErr(w, err)
		return
	}
	defer rows.Close()

	type agg struct {
		group    errorGroupDTO
		sessions map[int64]struct{}
	}
	acc := map[string]*agg{}
	var order []string // first-seen (= newest-first) for stable tie-breaking
	for rows.Next() {
		var typ, ts string
		var toolName, payload, title sql.NullString
		var sessID int64
		if err := rows.Scan(&typ, &toolName, &payload, &ts, &sessID, &title); err != nil {
			writeErr(w, err)
			return
		}
		msg := extractErrMsg(typ, toolName, payload)
		key := normalizeErrKey(msg)
		a := acc[key]
		if a == nil {
			example := msg
			if rn := []rune(example); len(rn) > 160 {
				example = string(rn[:160])
			}
			// Rows arrive ts DESC, so the first row of a group is its newest.
			a = &agg{group: errorGroupDTO{Key: key, Example: example, LastTs: ts}, sessions: map[int64]struct{}{}}
			acc[key] = a
			order = append(order, key)
		}
		a.group.Count++
		if _, seen := a.sessions[sessID]; !seen && len(a.group.Samples) < 3 {
			a.sessions[sessID] = struct{}{}
			var tp *string
			if title.Valid {
				tt := title.String
				tp = &tt
			}
			a.group.Samples = append(a.group.Samples, errorSampleDTO{SessionID: sessID, Title: tp})
		}
	}
	if err := rows.Err(); err != nil {
		writeErr(w, err)
		return
	}

	out := errorsDTO{From: dr.days[0], To: dr.days[len(dr.days)-1], Groups: make([]errorGroupDTO, 0, len(acc))}
	for _, key := range order {
		out.Groups = append(out.Groups, acc[key].group)
	}
	sort.SliceStable(out.Groups, func(i, j int) bool { return out.Groups[i].Count > out.Groups[j].Count })
	writeJSON(w, out, nil)
}
```

In `routes.go`, after the durations line:
```go
	mux.HandleFunc("GET /api/stats/errors", h.statsErrors)
```

- [x] **Step 8.4 — run, expect pass.**
```bash
cd /Volumes/Work/swarmery/tools/swarmery && go test ./internal/api -run TestStatsErrors && go test ./internal/api && go vet ./internal/api
```
(The full-package run guards against seed collisions with sibling tests.)

- [x] **Step 8.5 — commit.**
```bash
git add internal/api/errors.go internal/api/errors_test.go internal/api/routes.go
git commit -m "feat(swarmery): error drill-down endpoint with normalized message grouping"
```

---

### Task 9: Frontend — clickable triage rail → error drill-down modal on Overview

**Files:**
- Modify: `/Volumes/Work/swarmery/tools/swarmery/web/src/api/types.ts` (append after `DurationsResp`)
- Modify: `/Volumes/Work/swarmery/tools/swarmery/web/src/api.ts` (after `fetchDurations`)
- Modify: `/Volumes/Work/swarmery/tools/swarmery/web/src/mock/analytics.ts` + `mock/data.ts`
- Modify: `/Volumes/Work/swarmery/tools/swarmery/web/src/pages/Overview.tsx` (imports ~lines 12–32; `TriageRail` ~lines 494–529; screen state + JSX ~lines 531+)

- [x] **Step 9.1 — types.** Append to `types.ts`:
```ts
/** One sample session inside an error group (title mirrors sessions.title, nullable). */
export interface ErrorSample {
  session_id: number;
  title: string | null;
}

/** GET /api/stats/errors — one normalized-message error group. */
export interface ErrorGroup {
  key: string;
  example: string;
  count: number;
  last_ts: string;
  samples: ErrorSample[];
}

export interface ErrorsResp {
  from: string;
  to: string;
  groups: ErrorGroup[];
}
```

- [x] **Step 9.2 — mock.** Append to `mock/analytics.ts` (add `ErrorsResp` to its type imports):
```ts
export function mockErrorGroups(range: Range): ErrorsResp {
  const days = resolveDays(range);
  const to = days[days.length - 1] ?? isoDay();
  return {
    from: days[0] ?? isoDay(),
    to,
    groups: [
      {
        key: 'api error # overloaded (request id #)',
        example: 'API Error 529 overloaded (request id req_011abc)',
        count: 7,
        last_ts: `${to}T16:42:00.000Z`,
        samples: [
          { session_id: 1, title: 'Fix flaky auth e2e' },
          { session_id: 3, title: null },
        ],
      },
      {
        key: "error: enoent: no such file or directory, open '/tmp/build-#/out.log'",
        example: "Error: ENOENT: no such file or directory, open '/tmp/build-4821/out.log'",
        count: 2,
        last_ts: `${to}T11:03:00.000Z`,
        samples: [{ session_id: 2, title: 'Projects dashboard polish' }],
      },
    ],
  };
}
```
In `mock/data.ts` (import `mockErrorGroups`, type `ErrorsResp`), add to `mockApi`:
```ts
  async errorGroups(range: AnalyticsRangeArg = {}): Promise<ErrorsResp> {
    await delay(110);
    return mockErrorGroups(range);
  },
```

- [x] **Step 9.3 — fetcher.** In `api.ts` (add `ErrorsResp` to type imports):
```ts
/** Error events grouped by normalized message key (analytics uplift). */
export function fetchErrorGroups(range: AnalyticsRange = {}, project?: string): Promise<ErrorsResp> {
  if (MOCK) return mockApi.errorGroups(range);
  const extra: Record<string, string> = {};
  if (project !== undefined) extra.project = project;
  return get(`/api/stats/errors?${rangeQuery(range, extra)}`);
}
```

- [x] **Step 9.4 — Overview.tsx.**

(a) Imports: add a new line `import { Link } from 'react-router-dom';` (the file has no react-router import today); add `fetchErrorGroups` to the existing `../api` import list; add `ErrorGroup` to the `../api/types` type import; ensure `fmtAgo` is in the `../lib/format` import (add if absent).

(b) Add the modal component right before `TriageRail`:
```tsx
/* ----- error drill-down modal (analytics uplift) ----- */

function ErrorDrilldown({
  day,
  project,
  onClose,
}: {
  day: string;
  project: string | null;
  onClose: () => void;
}): JSX.Element {
  const [groups, setGroups] = useState<ErrorGroup[] | null>(null);
  const [failed, setFailed] = useState(false);
  const [open, setOpen] = useState<string | null>(null);

  useEffect(() => {
    setGroups(null);
    setFailed(false);
    fetchErrorGroups({ from: day, to: day }, project ?? undefined)
      .then((r) => setGroups(r.groups))
      .catch(() => setFailed(true));
  }, [day, project]);

  return (
    <div
      className="fixed inset-0 z-50 flex items-start justify-center bg-black/60 p-4"
      role="dialog"
      aria-modal="true"
      aria-label="error drill-down"
      onClick={onClose}
    >
      <div
        className="mt-[8vh] max-h-[76vh] w-full max-w-[560px] overflow-y-auto rounded-[14px] border border-line-strong bg-surface p-5"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center gap-3">
          <h2 className="min-w-0 flex-1 truncate font-mono text-[11px] tracking-[0.14em] text-red uppercase">
            Errors · {project ?? 'all projects'} · {day}
          </h2>
          <button
            type="button"
            onClick={onClose}
            className="rounded-md border border-line px-2 py-1 font-mono text-[10.5px] text-ink-dim hover:text-ink"
          >
            close
          </button>
        </div>

        {failed && <div className="mt-3 font-mono text-[11px] text-red">failed to load error groups</div>}
        {groups === null && !failed && <div className="mt-3 font-mono text-[11px] text-ink-dim">loading…</div>}
        {groups !== null && groups.length === 0 && (
          <div className="mt-3 font-mono text-[11px] text-ink-dim">no errors for this day</div>
        )}

        {groups !== null &&
          groups.map((g) => (
            <div key={g.key} className="mt-3 rounded-xl border border-line px-3 py-2.5">
              <button
                type="button"
                onClick={() => setOpen((o) => (o === g.key ? null : g.key))}
                className="block w-full text-left"
                aria-expanded={open === g.key}
              >
                <div className="flex items-baseline gap-2 font-mono text-[11.5px]">
                  <span className="shrink-0 text-red">{g.count}×</span>
                  <span className="min-w-0 flex-1 truncate text-ink-3" title={g.example}>
                    {g.example}
                  </span>
                  <span className="shrink-0 text-ink-faint">{fmtAgo(g.last_ts)}</span>
                </div>
              </button>
              {open === g.key && (
                <div className="mt-2 flex flex-col gap-1 border-t border-line pt-2">
                  {g.samples.map((s) => (
                    <Link
                      key={s.session_id}
                      to={`/sessions/${String(s.session_id)}`}
                      className="truncate font-mono text-[11px] text-blue hover:underline"
                    >
                      #{s.session_id} · {s.title ?? 'untitled session'}
                    </Link>
                  ))}
                </div>
              )}
            </div>
          ))}
      </div>
    </div>
  );
}
```

(c) Make `TriageRail` rows clickable — replace the component with:
```tsx
function TriageRail({
  stats,
  onSelect,
}: {
  stats: StatsOverview;
  onSelect: (slug: string | null) => void;
}): JSX.Element {
  const rows = stats.errors_by_project;
  const total = rows.reduce((a, r) => a + r.errors, 0);
  return (
    <div className="mt-4">
      <div className="flex items-center gap-2">
        <span className="h-[7px] w-[7px] shrink-0 rounded-full bg-red" aria-hidden="true" />
        <h2 className="font-mono text-[11px] tracking-[0.14em] text-red uppercase">Needs triage</h2>
      </div>
      <div className="mt-3.5 rounded-xl border border-line bg-surface px-[15px] py-[13px]">
        <button
          type="button"
          onClick={() => onSelect(null)}
          className="flex w-full items-baseline justify-between text-left"
          title="show all error groups"
        >
          <span className="font-mono text-[11px] text-ink-dim">
            errors across {rows.length} {rows.length === 1 ? 'project' : 'projects'}
          </span>
          <span className="font-display text-[20px] leading-none font-semibold text-red">
            {stats.errors}
          </span>
        </button>
        {rows.length === 0 ? (
          <div className="mt-2 font-mono text-[11px] text-ink-dim">no errors — clean day</div>
        ) : (
          rows.map((row) => (
            <button
              key={row.slug}
              type="button"
              onClick={() => onSelect(row.slug)}
              className="mt-[11px] block w-full text-left"
              title={`show ${row.slug} error groups`}
            >
              <div className="flex justify-between font-mono text-[11px]">
                <ProjectName name={row.name} slug={row.slug} className="truncate" />
                <span className="text-red">{row.errors}</span>
              </div>
              <TriageBar pct={total > 0 ? row.errors / total : 0} />
            </button>
          ))
        )}
      </div>
    </div>
  );
}
```

(d) In the `Overview` screen component: add state
```tsx
  const [drill, setDrill] = useState<{ project: string | null } | null>(null);
```
update the `TriageRail` call site to
```tsx
<TriageRail stats={stats} onSelect={(slug) => setDrill({ project: slug })} />
```
and render the modal at the end of the screen's root JSX (just before its closing tag):
```tsx
      {drill !== null && (
        <ErrorDrilldown day={day} project={drill.project} onClose={() => setDrill(null)} />
      )}
```

- [x] **Step 9.5 — gate.**
```bash
cd /Volumes/Work/swarmery/tools/swarmery/web && npm run build
```
Then `VITE_MOCK=1 npm run dev`: on Overview, click a triage bar (or the total) → modal lists the two mock groups; expanding one shows session links that navigate to `/sessions/:id`; backdrop click and the close button dismiss it.

- [x] **Step 9.6 — commit.**
```bash
git add web/src/api/types.ts web/src/api.ts web/src/mock/analytics.ts web/src/mock/data.ts web/src/pages/Overview.tsx
git commit -m "feat(swarmery): clickable error triage with grouped drill-down and session links"
```

---

## Completion checklist

- [x] `cd /Volumes/Work/swarmery/tools/swarmery && go test ./... && go vet ./...` — all green.
- [x] `cd /Volumes/Work/swarmery/tools/swarmery/web && npm run build` — tsc + vite clean.
- [x] `VITE_MOCK=1 npm run dev` sweep: Analytics (Cache % metric, duration cards, Tools panel) and Overview (triage drill-down) all render from mocks.
- [ ] Optional live check against the real daemon: `make build && ./bin/swarmery serve`, open `http://localhost:7777` — Cache % hero shows a real saved-$ figure (pricing table covers the local models), Tools p95 columns populated, error groups link to real sessions.
- [x] No migration files added (0012–0015 stay reserved); response-shape changes are all additive optional/nullable fields — the frozen contract in `web/src/api/types.ts` is extended, never mutated.
