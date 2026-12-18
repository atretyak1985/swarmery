# Phase 5 — Web surfaces: status chip, health badge, insights link, repair button

| | |
|---|---|
| **Repo** | `/Volumes/Work/swarmery` (work in `tools/swarmery/web/`) |
| **Branch** | `feat/plugin-drift-visibility` |
| **Depends on** | Phase 4 (the endpoints exist) |
| **Estimate** | ~3 h |

## Objective

Make the drift visible without opening a terminal: a per-row chip on the plugins card, a badge on the sidebar health line, a working link from the System insights row, and a repair button.

## Design

### 5.1 Types

`web/src/api/types.ts:1850-1863` — extend the row and the health response:

```ts
/** Drift verdict from the daemon's plugin_* findings. */
export type PluginDriftStatus = 'ok' | 'missing' | 'behind' | 'orphaned' | 'unknown';

export interface ProjectPluginRow {
  name: string;
  description: string;
  enabled: boolean;
  /** core: toggled via attach/detach, never through the plugins endpoint. */
  locked: boolean;
  status: PluginDriftStatus;
  /** Human explanation for a non-ok status; absent when status is ok/unknown. */
  detail?: string;
}
```

`HealthResponse` (line 370) gains an additive optional field, matching how the other post-freeze fields were added:

```ts
  /**
   * Unresolved plugin_* finding counts. Additive optional: absent when talking
   * to a daemon older than the drift scanner.
   */
  pluginDrift?: { error: number; warn: number };
```

### 5.2 Repair client call

`web/src/api.ts`, after `toggleProjectPlugin` (line 260):

```ts
/**
 * POST /api/projects/{id}/plugins/{name}/repair — runs `claude plugin
 * install|update <id> --scope project` on the daemon side. The action is
 * chosen by the daemon from the current drift status. Takes effect in the
 * NEXT Claude Code session, so the response always sets restart.
 */
export async function repairProjectPlugin(
  id: number,
  pluginId: string,
): Promise<PluginRepairResponse> {
  if (MOCK) return { id: pluginId, action: 'install', output: 'mock', status: 'ok', restart: true };
  const res = await fetch(
    `/api/projects/${String(id)}/plugins/${encodeURIComponent(pluginId)}/repair`,
    { method: 'POST' },
  );
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as { error?: string; output?: string };
    throw new Error(data.error ?? data.output ?? `repair failed: ${String(res.status)}`);
  }
  return (await res.json()) as PluginRepairResponse;
}
```

with, in `types.ts`:

```ts
/** POST /api/projects/{id}/plugins/{name}/repair */
export interface PluginRepairResponse {
  id: string;
  action: 'install' | 'update';
  output: string;
  status: PluginDriftStatus;
  /** Always true: a repaired plugin loads only in the next Claude Code session. */
  restart: boolean;
}
```

The mock in `web/src/api.ts` `mockApi.projectPlugins()` must be updated to include `status` on every row, or `tsc --noEmit` fails.

### 5.3 Status chip

`web/src/components/ProjectPlugins.tsx` — a new component above `ToggleButton`:

```tsx
const STATUS_STYLES: Record<Exclude<PluginDriftStatus, 'ok' | 'unknown'>, string> = {
  missing: 'border-danger/40 bg-danger/10 text-danger',
  orphaned: 'border-warn/40 bg-warn/10 text-warn',
  behind: 'border-warn/40 bg-warn/10 text-warn',
};

function StatusChip({ row }: { row: ProjectPluginRow }): JSX.Element | null {
  if (row.status === 'ok' || row.status === 'unknown') return null;
  return (
    <span
      title={row.detail}
      className={`shrink-0 rounded-full border px-2 py-0.5 font-mono text-[10px] ${STATUS_STYLES[row.status]}`}
    >
      {row.status}
    </span>
  );
}
```

Use the repo's existing danger/warn colour tokens — check `web/src/components/ui.tsx` and `tailwind.config` for the actual token names before writing this, and substitute them if they differ from `danger`/`warn`.

In the row (currently lines 118-134), the chip sits between the description and the toggle, and the detail becomes a second line so it is readable without hovering:

```tsx
                <div key={row.name} className="flex flex-col gap-0.5 py-1.5 first:pt-0 last:pb-0">
                  <div className="flex items-center gap-3">
                    <span className="font-mono text-[11px] whitespace-nowrap text-ink-2">{row.name}</span>
                    <span className="min-w-0 flex-1 truncate font-mono text-[10.5px] text-ink-faint">
                      {row.description}
                    </span>
                    <StatusChip row={row} />
                    {row.status === 'missing' || row.status === 'behind' ? (
                      <RepairButton
                        projectId={projectId}
                        row={row}
                        marketplace={data.marketplaceName}
                        disabled={!data.canWrite}
                        onDone={load}
                      />
                    ) : null}
                    <ToggleButton row={row} disabled={!data.canWrite} busy={busy === row.name} onToggle={() => toggle(row)} />
                  </div>
                  {row.detail !== undefined && row.detail !== '' ? (
                    <div className="pl-1 font-mono text-[10px] text-ink-faint">{row.detail}</div>
                  ) : null}
                </div>
```

The repair call needs the full `name@marketplace` id. The plugins endpoint is currently hard-wired to the `swarmery` marketplace (`internal/api/project_plugins.go:28`), so add `marketplaceName` to `projectPluginsResponse` in that file (value: the `pluginMarketplace` constant) and to `ProjectPluginsResponse` in `types.ts`, rather than hard-coding the string in the React component.

`RepairButton` handles its own busy/error state:

```tsx
function RepairButton({
  projectId, row, marketplace, disabled, onDone,
}: {
  projectId: number;
  row: ProjectPluginRow;
  marketplace: string;
  disabled: boolean;
  onDone: () => void;
}): JSX.Element {
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const run = (): void => {
    setBusy(true);
    setErr(null);
    repairProjectPlugin(projectId, `${row.name}@${marketplace}`)
      .then(() => onDone())
      .catch((e: unknown) => setErr(e instanceof Error ? e.message : String(e)))
      .finally(() => setBusy(false));
  };
  return (
    <button
      type="button"
      disabled={disabled || busy}
      onClick={run}
      title={err ?? 'run claude plugin install/update for this project'}
      className="shrink-0 rounded-full border border-line px-2 py-0.5 font-mono text-[10px] text-ink-dim hover:text-ink disabled:cursor-not-allowed disabled:opacity-50"
    >
      {busy ? '…' : err !== null ? 'failed' : 'repair'}
    </button>
  );
}
```

The existing card footer (lines 138-141) gains the restart caveat, which is already the card's idiom:

> `marketplace v{version} · repairs and toggles take effect in the next Claude Code session`

### 5.4 Health badge

`web/src/components/HealthFooter.tsx` — the component already polls `/api/health` every 60 s. Render a badge when `health.pluginDrift` reports anything:

```tsx
{health?.pluginDrift !== undefined && health.pluginDrift.error + health.pluginDrift.warn > 0 ? (
  <span
    title={`${String(health.pluginDrift.error)} error / ${String(health.pluginDrift.warn)} warn plugin findings`}
    className={health.pluginDrift.error > 0 ? 'text-danger' : 'text-warn'}
  >
    · plugins {health.pluginDrift.error > 0 ? `⚠ ${String(health.pluginDrift.error)}` : String(health.pluginDrift.warn)}
  </span>
) : null}
```

### 5.5 System insights section

There is no generic finding renderer to extend: both consumers of the table join it on a kind-specific target expression — `lf.target = '<kind>:' || t.id` (`internal/api/system.go:283`) and `f.target = 'agent:' || a.id` (`internal/api/system_insights.go:350`). Neither matches a `plugin:` target, so plugin findings are invisible in System until an explicit section is added. That section is the only cross-project view of drift, so it is worth adding.

Go side — `internal/api/system_insights.go`, following the shape of `deadComponents` (lines 346-370):

```go
// pluginDriftDTO is one active plugin_* finding, resolved to the project it
// belongs to. Kind carries the rule so the UI can label it.
type pluginDriftDTO struct {
	PluginID    string  `json:"pluginId"` // "<name>@<marketplace>"
	Rule        string  `json:"rule"`
	Severity    string  `json:"severity"`
	Message     string  `json:"message"`
	ProjectSlug *string `json:"projectSlug"` // null when the path matches no project row
	ProjectPath string  `json:"projectPath"`
}

// pluginDriftFindings lists active plugin_* findings, newest rule order, with
// the project resolved by path. plugin:detector (no "|" in the target) is
// machine-wide and carries a null slug and an empty path.
func pluginDriftFindings(db *sql.DB) ([]pluginDriftDTO, error) {
	rows, err := db.Query(`
		SELECT f.target, f.rule, f.severity, f.message
		FROM config_lint_findings f
		WHERE f.resolved_at IS NULL AND f.rule LIKE 'plugin\_%' ESCAPE '\'
		ORDER BY f.severity DESC, f.target`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []pluginDriftDTO{}
	for rows.Next() {
		var target, rule, severity, message string
		if err := rows.Scan(&target, &rule, &severity, &message); err != nil {
			return nil, err
		}
		d := pluginDriftDTO{Rule: rule, Severity: severity, Message: message}
		id, path, ok := plugindrift.ParseTarget(target)
		if ok {
			d.PluginID, d.ProjectPath = id, path
			var slug string
			if err := db.QueryRow(`SELECT slug FROM projects WHERE path = ?`, path).Scan(&slug); err == nil {
				d.ProjectSlug = &slug
			}
		} else {
			d.PluginID = strings.TrimPrefix(target, "plugin:")
		}
		out = append(out, d)
	}
	return out, rows.Err()
}
```

Add `PluginDrift []pluginDriftDTO \`json:"pluginDrift"\`` to `systemInsightsDTO` (lines 90-93) and populate it in the handler alongside `Dead`. Keep the same best-effort convention the surrounding fields use — a query error must not fail the whole endpoint.

React side — mirror the existing "dead components" section in `web/src/pages/system/InsightsTab.tsx`: one section listing `pluginId`, the message, and the project slug as a link to that project's page (reuse the route the project cards already use). Rows with a null `projectSlug` render the plugin id unlinked.

## Agent prompt

> Repo: `/Volumes/Work/swarmery`, branch `feat/plugin-drift-visibility`. Work under `tools/swarmery/web/` (plus one small Go change noted below). Phase 4 must be merged first.
>
> Read first:
> - `tools/swarmery/web/src/components/ProjectPlugins.tsx` — the whole file (146 lines)
> - `tools/swarmery/web/src/components/HealthFooter.tsx` — the whole file
> - `tools/swarmery/web/src/api.ts:232-260` — the plugins client calls and the `MOCK` pattern
> - `tools/swarmery/web/src/api/types.ts:1850-1863` and `:370-381`
> - `tools/swarmery/web/src/components/ui.tsx` — for the real colour-token names before you write any class strings
>
> This codebase is React 19 + Vite 8 + Tailwind 4 with `tsc --noEmit` in the build. Strict typing throughout; follow the existing component idiom (explicit `JSX.Element` returns, `font-mono text-[10px]`-scale chips, `ink`/`line` colour tokens).
>
> Tasks:
> 1. Go side: add `MarketplaceName string \`json:"marketplaceName"\`` to `projectPluginsResponse` in `tools/swarmery/internal/api/project_plugins.go`, set from the `pluginMarketplace` constant, and extend the existing response assertion in `project_plugins_test.go`. The React repair button needs the marketplace to build `name@marketplace`; do not hard-code `"swarmery"` in the component.
> 2. Types per §5.1 and the `PluginRepairResponse` in §5.2. Update `mockApi.projectPlugins()` so every mocked row carries `status` — the build fails otherwise.
> 3. `repairProjectPlugin` client call per §5.2.
> 4. `StatusChip` and `RepairButton` in `ProjectPlugins.tsx` per §5.3, plus the row restructure and the footer copy change. Verify the colour tokens you use actually exist; substitute the repo's real danger/warn tokens if `danger`/`warn` are not them.
> 5. Health badge per §5.4.
> 6. System insights section per §5.5: `pluginDriftDTO` + `pluginDriftFindings` in `internal/api/system_insights.go` (follow `deadComponents` at lines 346-370), the new `pluginDrift` field on `systemInsightsDTO`, a Go test seeding findings for two projects and asserting both rows come back with the right `projectSlug` (and a null slug for `plugin:detector`), plus the matching section in `web/src/pages/system/InsightsTab.tsx` modelled on the existing dead-components section.
> 7. Verify: `cd tools/swarmery/web && npm run build` (this runs `tsc --noEmit`; it must be clean). Then `cd tools/swarmery && make build && ./swarmery serve`, open `http://localhost:7777`, go to the swarmery project page and confirm with a screenshot that the `core` row shows a red `missing` chip with the detail line naming `/Volumes/Work/ProjectA/scripts`, and that the sidebar health line shows the plugins badge.
> 8. Check the same two views in light mode as well as dark — this repo ships both themes (`ThemeToggle.tsx`), and a chip that is only legible in one of them is not done.
> 9. Commit: `feat(swarmery): plugin drift chip, repair button and health badge`
>
> Do not click the repair button during verification — the "before repair" state is what the plan's Definition of Done checks, and phase 6 needs the drift still present. Repair is exercised at the very end, once.
>
> Report back: the `npm run build` output, screenshots of both themes, and the list of files changed.

## Acceptance criteria

- [x] `npm run build` (including `tsc --noEmit`) is clean.
- [x] The `core` row on `/Volumes/Work/swarmery` shows a `missing` chip plus a detail line naming the foreign project path.
- [x] The chip is legible in both light and dark themes (measured composited contrast: chip 4.60 light / 5.70 dark, badge 5.16 light / 5.87 dark — all clear WCAG AA 4.5:1).
- [x] A `repair` button appears only for `missing` and `behind` rows, and is disabled when `canWrite` is false.
- [x] The sidebar health line shows a plugins badge with the error count.
- [x] `GET /api/system/insights` returns a `pluginDrift` array with the project resolved by path, and `plugin:detector` carries a null `projectSlug`.
- [x] The System insights view lists the drift findings across projects, each linking to its project page.
- [x] `marketplaceName` comes from the API, and the string `'swarmery'` does not appear in `ProjectPlugins.tsx`.
