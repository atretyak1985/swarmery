// Project settings → Quality (/p/:slug/settings?tab=quality, proportional
// quality gates phase 9): everything that decides how strictly the daemon
// checks this project's phases, in one place.
//
//   - the `quality` key of .claude/project.json, edited through the SAME
//     generated form the plugin config modal renders (its enum is a select),
//     saved as one key through PUT …/config/quality;
//   - the test-first suites (`tdd.suites`), read-only: they are edited in
//     project.json, never here (D-8);
//   - the daemon's kill switch (SWARMERY_QUALITY_GATES), read-only, with where
//     it is set;
//   - how often this project's phases were handed to the operator, by cause.
//
// The schema and current value come from the core plugin row (GET …/plugins),
// which carries ONE declared key per pack: `quality` normally. When it carries
// another key the form falls back to the same enum, and the suites are listed
// only when the row carries `tdd`.

import { t } from '@lingui/core/macro';
import { Trans, useLingui } from '@lingui/react/macro';
import { useCallback, useEffect, useState } from 'react';
import {
  ConfigValidationError,
  fetchHealth,
  fetchProjectPlugins,
  fetchReviewHandovers,
  putProjectConfig,
} from '../../api';
import type { HandoverCause, HandoverCounts, ProjectPluginRow, QualityGatesState } from '../../api/types';
import { type SchemaNode, buildSubmitValue, isObjectSchema, SchemaFields, setAt } from '../PluginConfigModal';
import { ErrorBox, Loading } from '../ui';

/** The `quality` key's schema as plugins/core/requirements.json declares it —
 *  the form's fallback when the core row reports another key. */
const QUALITY_FALLBACK_SCHEMA: SchemaNode & { properties: Record<string, SchemaNode> } = {
  type: 'object',
  properties: {
    level: { type: 'string', enum: ['off', 'standard', 'strict', 'auto'], default: 'off' },
  },
};

/** The kill switch's daemon key (quality.EnvGates) — a name, not prose. */
const GATES_ENV = 'SWARMERY_QUALITY_GATES';

const CAUSES: readonly HandoverCause[] = ['spec', 'executor', 'incomplete', 'test-writer'];

/** One `tdd.suites` entry, as far as this view reads it. */
interface SuiteView {
  name: string;
  globs: string[];
  command: string;
  hollow: unknown;
}

function isRecord(v: unknown): v is Record<string, unknown> {
  return typeof v === 'object' && v !== null && !Array.isArray(v);
}

/** The suites of a `tdd` block, tolerant of a hand-edited file. */
export function suitesOf(tdd: unknown): SuiteView[] {
  if (!isRecord(tdd) || !Array.isArray(tdd.suites)) return [];
  return tdd.suites.filter(isRecord).map((s) => ({
    name: typeof s.name === 'string' ? s.name : '',
    globs: Array.isArray(s.globs) ? s.globs.filter((g): g is string => typeof g === 'string') : [],
    command: typeof s.command === 'string' ? s.command : '',
    hollow: s.hollow,
  }));
}

function causeLabel(c: HandoverCause): string {
  switch (c) {
    case 'spec':
      return t`doc (spec)`;
    case 'executor':
      return t`executor`;
    case 'incomplete':
      return t`incomplete review`;
    default:
      return t`test-writer`;
  }
}

const SECTION = 'rounded-lg border border-line bg-surface/40 px-3 py-2.5';
const H = 'font-mono text-[10px] tracking-[0.14em] text-ink-2 uppercase';

function Suites({ suites }: { suites: SuiteView[] }): JSX.Element {
  const { t } = useLingui();
  return (
    <section aria-label={t`Test suites`} className={SECTION}>
      <h3 className={H}>
        <Trans>Test suites</Trans>
      </h3>
      <p className="mt-1 font-mono text-[10.5px] text-ink-faint">
        <Trans>read-only — edit in .claude/project.json (tdd.suites)</Trans>
      </p>
      {suites.length === 0 ? (
        <p className="mt-1.5 text-[11.5px] text-ink-dim">
          <Trans>No suites to show here. The test-first check reads them from tdd.suites in the project's project.json.</Trans>
        </p>
      ) : (
        <ul className="m-0 mt-1.5 list-none space-y-1.5 p-0">
          {suites.map((s, i) => (
            <li key={`${s.name}-${String(i)}`} className="font-mono text-[11px] text-ink-2">
              <div className="font-semibold text-ink">{s.name === '' ? '—' : s.name}</div>
              <div className="break-all text-ink-dim">{s.globs.join(' · ')}</div>
              <div className="break-all">
                <code>{s.command}</code>
              </div>
              {s.hollow !== undefined && s.hollow !== null && (
                <div className="break-all text-ink-faint">
                  <Trans>hollow overrides:</Trans> <code>{JSON.stringify(s.hollow)}</code>
                </div>
              )}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

function GatesState({ state }: { state: QualityGatesState | undefined }): JSX.Element {
  const { t } = useLingui();
  const shown = state ?? t`unknown`;
  return (
    <section aria-label={t`Kill switch`} className={SECTION}>
      <h3 className={H}>
        <Trans>Kill switch</Trans>
      </h3>
      <p data-testid="quality-gates-state" className="mt-1 font-mono text-[11px] text-ink-2">
        {GATES_ENV}:{' '}
        <span className={state === 'off' ? 'font-semibold text-amber' : 'text-ink'}>{shown}</span>
        <span className="block text-[10.5px] text-ink-faint">
          <Trans>read-only — set on Settings → This machine. Off forces every phase of every project to level off.</Trans>
        </span>
      </p>
    </section>
  );
}

function Handovers({ counts }: { counts: HandoverCounts | null }): JSX.Element {
  const { t } = useLingui();
  return (
    <section aria-label={t`Hand-overs by cause`} className={SECTION}>
      <h3 className={H}>
        <Trans>Hand-overs by cause</Trans>
      </h3>
      <p className="mt-1 text-[11px] text-ink-dim">
        <Trans>How often this project's phases came to you, and who was at fault: the doc, the executor, the review, or the test-writer.</Trans>
      </p>
      {counts === null ? (
        <Loading label={t`hand-overs…`} />
      ) : (
        <dl className="mt-1.5 grid grid-cols-[auto_1fr] gap-x-3 gap-y-0.5 font-mono text-[11px]">
          {CAUSES.map((c) => (
            <div key={c} data-testid={`handover-${c}`} className="contents">
              <dt className="text-ink-dim">{causeLabel(c)}</dt>
              <dd className="m-0 text-ink">{String(counts[c] ?? 0)}</dd>
            </div>
          ))}
        </dl>
      )}
    </section>
  );
}

export function QualityTab({ projectId, projectSlug }: { projectId: number; projectSlug: string }): JSX.Element {
  const { t } = useLingui();
  const [row, setRow] = useState<ProjectPluginRow | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [loaded, setLoaded] = useState(false);
  const [value, setValue] = useState<Record<string, unknown>>({});
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState<string | null>(null);
  const [saved, setSaved] = useState(false);
  const [gates, setGates] = useState<QualityGatesState | undefined>(undefined);
  const [counts, setCounts] = useState<HandoverCounts | null>(null);

  const load = useCallback((): void => {
    fetchProjectPlugins(projectId)
      .then((res) => {
        const core = res.plugins.find((p) => p.name === 'core') ?? null;
        setRow(core);
        setValue(core?.configKey === 'quality' && isRecord(core.configCurrent) ? core.configCurrent : {});
        setLoadError(null);
        setLoaded(true);
      })
      .catch((e: unknown) => setLoadError(e instanceof Error ? e.message : String(e)));
  }, [projectId]);

  useEffect(() => {
    setLoaded(false);
    load();
  }, [load]);

  useEffect(() => {
    let live = true;
    fetchHealth()
      .then((h) => {
        if (live) setGates(h.qualityGates);
      })
      .catch(() => undefined);
    fetchReviewHandovers(projectSlug)
      .then((r) => {
        if (!live) return;
        const mine = r.byProject.find((p) => p.projectSlug === projectSlug);
        setCounts(mine?.handoversByCause ?? { spec: 0, executor: 0, incomplete: 0, 'test-writer': 0 });
      })
      .catch(() => {
        if (live) setCounts({ spec: 0, executor: 0, incomplete: 0, 'test-writer': 0 });
      });
    return () => {
      live = false;
    };
  }, [projectSlug]);

  const declared = row?.configKey === 'quality' && isRecord(row.configSchema) ? (row.configSchema as SchemaNode) : null;
  const schema = declared !== null && isObjectSchema(declared) ? declared : QUALITY_FALLBACK_SCHEMA;
  const suites = row?.configKey === 'tdd' ? suitesOf(row.configCurrent) : [];

  const save = (): void => {
    setSaving(true);
    setSaveError(null);
    setSaved(false);
    putProjectConfig(projectId, 'quality', buildSubmitValue(schema, value))
      .then(() => {
        setSaved(true);
        load();
      })
      .catch((e: unknown) => {
        setSaveError(e instanceof ConfigValidationError ? e.problems.join('; ') || e.message : e instanceof Error ? e.message : String(e));
      })
      .finally(() => setSaving(false));
  };

  return (
    <div className="space-y-3">
      <section aria-label={t`Quality level`} className={SECTION}>
        <h3 className={H}>
          <Trans>Quality level</Trans>
        </h3>
        <p className="mt-1 text-[11px] text-ink-dim">
          <Trans>
            How strictly the daemon checks each phase. off — no extra checks; standard and strict — that gate set on every
            phase; auto — strict for L/XL phases, standard for the rest. A phase doc's Quality row can raise one phase above
            it, never lower it.
          </Trans>
        </p>
        {loadError !== null ? (
          <ErrorBox message={loadError} onRetry={load} />
        ) : !loaded ? (
          <Loading label={t`quality…`} />
        ) : (
          <div className="mt-2">
            <SchemaFields
              schema={schema as SchemaNode & { properties: Record<string, SchemaNode> }}
              path={[]}
              value={value}
              onChange={(path, v) => {
                setSaved(false);
                setValue((prev) => setAt(prev, path, v));
              }}
              fieldErrors={{}}
              firstPath={null}
              suggestions={{}}
              autoFilled={[]}
            />
            <div className="mt-2 flex flex-wrap items-center gap-2">
              <button
                type="button"
                onClick={save}
                disabled={saving}
                aria-label={t`save quality level`}
                className="rounded border border-brand/45 bg-brand/10 px-2.5 py-1 font-mono text-[11px] font-semibold text-brand hover:bg-brand/20 focus-visible:outline focus-visible:outline-2 focus-visible:outline-brand disabled:opacity-50"
              >
                {saving ? t`saving…` : t`save`}
              </button>
              {saved && (
                <span role="status" className="font-mono text-[10.5px] text-green">
                  <Trans>saved to .claude/project.json</Trans>
                </span>
              )}
              {saveError !== null && (
                <span role="alert" className="font-mono text-[10.5px] text-red">
                  {saveError}
                </span>
              )}
            </div>
          </div>
        )}
      </section>
      <Suites suites={suites} />
      <GatesState state={gates} />
      <Handovers counts={counts} />
    </div>
  );
}
