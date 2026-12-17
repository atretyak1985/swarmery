// The whole-plan run: the panel that asks how to run it, and the line that reports
// a run in flight or a failed one. The button that opens the panel lives in the
// plan header, as one of the states of its main action.
//
// The modes offered are what the run-plan skill cannot derive from the phase DAG.

import type { MessageDescriptor } from '@lingui/core';
import { msg } from '@lingui/core/macro';
import { Trans, useLingui } from '@lingui/react/macro';
import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { setPlanAutopilot } from '../../api';
import { fetchSystemItems } from '../../api/system';
import type { EpicPhase, PlanRun, PlanRunMode } from '../../api/types';
import { fmtElapsed } from '../../lib/format';
import { useSessionHref } from '../../lib/sessionHref';

/** The execution modes offered when starting a whole-plan run. The run-plan
 * skill triages its own ROUTE (sequential / parallel group / workflow) from the
 * phase DAG — the UI must not duplicate that, since it needs the graph to be
 * meaningful. What the skill cannot derive is the call an interactive session
 * always asks about: dispatch per-phase executors, or do the work inline. */
const PLAN_RUN_MODES: { id: PlanRunMode; label: MessageDescriptor; hint: MessageDescriptor }[] = [
  {
    id: 'orchestrate',
    label: msg`orchestrate`,
    hint: msg`start every phase as its own run, chain dependents as they finish, open a PR per phase — works across repositories`,
  },
  {
    id: 'autopilot',
    label: msg`autopilot`,
    hint: msg`orchestrate, and answer the phases' stops itself so the plan runs start to finish without you — it never widens a guard, waives a gate, deletes or merges; those still wait for you`,
  },
  { id: 'auto', label: msg`auto`, hint: msg`let the run-plan skill triage the route from the phase DAG` },
  {
    id: 'subagents',
    label: msg`subagent-driven`,
    hint: msg`dispatch an implementer + a fresh reviewer per phase`,
  },
  { id: 'inline', label: msg`inline`, hint: msg`the controller implements the phases itself, no dispatch` },
];

/** "Phase 2, 4" — the phases a whole-plan run says it is on, from their docs. */
function phaseList(phases: readonly EpicPhase[], state: 'running' | 'blocked'): string {
  return phases
    .filter((p) => p.executorState === state)
    .map((p) => String(p.seq))
    .join(', ');
}

/** A run in flight (elapsed, the phases it is on, its session, Cancel), or how the
 * last one ended when it ended short of done — with its reason in the text, since a
 * run that stops on a blocker is the one the operator has to read; nothing otherwise. */
export function PlanRunLive({
  run,
  taskId,
  phases,
  now,
  busy,
  onCancel,
}: {
  run: PlanRun;
  /** The plan the run belongs to; with it an autopilot run offers its off switch. */
  taskId?: number;
  phases: readonly EpicPhase[];
  now: number;
  busy: boolean;
  onCancel: () => void;
}): JSX.Element | null {
  const { t } = useLingui();
  const sessionHref = useSessionHref();
  const [autopilotOff, setAutopilotOff] = useState(false);
  const sessionLink =
    run.runSessionUuid !== null ? (
      <Link
        to={sessionHref(run.runSessionUuid)}
        className="underline-offset-2 transition-colors hover:text-brand hover:underline"
      >
        <Trans>session</Trans>
      </Link>
    ) : null;

  if (run.runState === 'failed' || run.runState === 'blocked' || run.runState === 'partial') {
    const lead =
      run.runState === 'failed'
        ? t`Run failed`
        : run.runState === 'blocked'
          ? t`Run stopped: blocked`
          : t`Run ended with work left`;
    const tone = run.runState === 'failed' ? 'text-red' : 'text-amber';
    const blockedAt = phaseList(phases, 'blocked');
    return (
      <div role="status" className={`mt-3 font-mono text-[11px] leading-[1.5] ${tone}`}>
        <div className="flex flex-wrap items-center gap-x-2">
          <span className="font-semibold">{lead}</span>
          {blockedAt !== '' && <span>{t`at phase ${blockedAt}`}</span>}
          {sessionLink}
        </div>
        {run.runError !== null && run.runError !== '' && (
          <p className="mt-0.5 max-w-[100ch] text-ink-dim">{run.runError}</p>
        )}
      </div>
    );
  }
  if (run.runState !== 'running') return null;
  const agent = run.agent;
  const mode = run.mode;
  const agentPart = agent !== null ? t` — agent ${agent}` : '';
  const working = phaseList(phases, 'running');
  return (
    <div role="status" className="mt-3 flex flex-wrap items-center gap-x-2 gap-y-1 font-mono text-[11px] leading-[normal] text-ink-dim">
      <span data-tip={t`the whole plan is running${agentPart} (mode: ${mode})`}>
        <Trans>Running plan</Trans>
        {run.runStartedAt !== null ? ` · ${fmtElapsed(run.runStartedAt, now)}` : ''}
      </span>
      <span
        className={working === '' ? 'text-ink-faint' : 'text-brand'}
        data-tip={t`read from each phase doc's Status line, which the run sets when it starts a phase`}
      >
        {working === '' ? t`· preparing — no phase started yet` : t`· on phase ${working}`}
      </span>
      {sessionLink}
      {run.autopilot === true && !autopilotOff && (
        <span
          className="text-brand"
          data-tip={t`this run answers its phases' stops itself; every answer is written to the phase doc as "autopilot: …"`}
        >
          <Trans>· autopilot</Trans>
          {taskId !== undefined && (
            <button
              type="button"
              onClick={() => {
                setAutopilotOff(true);
                setPlanAutopilot(taskId, false).catch(() => setAutopilotOff(false));
              }}
              className="ml-1.5 text-ink-dim underline-offset-2 transition-colors hover:text-ink hover:underline"
              data-tip={t`the run keeps going, but the next stop waits for you`}
            >
              <Trans>turn off</Trans>
            </button>
          )}
        </span>
      )}
      <button
        type="button"
        disabled={busy}
        onClick={onCancel}
        className="text-red transition-colors hover:underline disabled:cursor-not-allowed disabled:opacity-50"
      >
        <Trans>Cancel</Trans>
      </button>
    </div>
  );
}

/** The inline "how should this run?" panel — agent + execution mode. Inline
 * rather than modal, matching the rest of this page. It takes the full row so
 * it reads as a step, not as a dropdown hanging off the button. */
export function PlanRunDialog({
  initialAgent,
  initialMode,
  onRun,
  onCancel,
}: {
  initialAgent: string;
  initialMode: PlanRunMode;
  onRun: (agent: string, mode: PlanRunMode) => void;
  onCancel: () => void;
}): JSX.Element {
  const { t, i18n } = useLingui();
  const [agent, setAgent] = useState(initialAgent);
  const [mode, setMode] = useState<PlanRunMode>(initialMode);
  const [agents, setAgents] = useState<string[] | null>(null);

  // The picker is the reason this is a panel and not a bare button: the agent
  // list is only worth fetching once someone actually opens it.
  useEffect(() => {
    let alive = true;
    fetchSystemItems('agents')
      .then((items) => {
        if (!alive) return;
        // Only agents written to take a whole plan (frontmatter `planExecutor: true`);
        // a reviewer or a domain specialist handed a plan directory does nothing useful.
        const names = [...new Set(items.filter((i) => i.planExecutor).map((i) => i.name))].sort((a, b) =>
          a.localeCompare(b),
        );
        setAgents(names);
      })
      .catch(() => {
        if (alive) setAgents([]); // the free-text field still works
      });
    return () => {
      alive = false;
    };
  }, []);

  const modeDef = PLAN_RUN_MODES.find((m) => m.id === mode);
  const modeHint = modeDef !== undefined ? i18n._(modeDef.hint) : '';

  return (
    <div className="mt-3 w-full rounded-lg border border-line bg-surface/60 px-3 py-2.5">
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        <label className="flex items-center gap-1.5">
          <span className="font-mono text-[10px] uppercase tracking-wider text-ink-faint">
            <Trans>agent</Trans>
          </span>
          <input
            list="plan-run-agents"
            value={agent}
            onChange={(e) => setAgent(e.target.value)}
            placeholder={agents === null ? t`loading…` : t`tech-lead (default)`}
            className="w-[190px] rounded-md border border-line bg-field px-2 py-1 font-mono text-[11px] text-ink outline-none focus:border-ink-dim"
          />
          <datalist id="plan-run-agents">
            {(agents ?? []).map((a) => (
              <option key={a} value={a} />
            ))}
          </datalist>
        </label>

        <div className="flex items-center gap-1.5" role="radiogroup" aria-label={t`execution mode`}>
          <span className="font-mono text-[10px] uppercase tracking-wider text-ink-faint">
            <Trans>mode</Trans>
          </span>
          {PLAN_RUN_MODES.map((m) => (
            <button
              key={m.id}
              type="button"
              role="radio"
              aria-checked={mode === m.id}
              data-tip={i18n._(m.hint)}
              onClick={() => setMode(m.id)}
              className={`rounded-md border px-2 py-1 font-mono text-[10.5px] transition-colors ${
                mode === m.id
                  ? 'border-brand/50 bg-brand/10 text-brand'
                  : 'border-line text-ink-dim hover:border-line-strong hover:text-ink'
              }`}
            >
              {i18n._(m.label)}
            </button>
          ))}
        </div>

        <div className="ml-auto flex items-center gap-1.5">
          <button
            type="button"
            onClick={onCancel}
            className="rounded-md border border-line px-2 py-1 font-mono text-[10.5px] text-ink-dim transition-colors hover:text-ink"
          >
            <Trans>cancel</Trans>
          </button>
          <button
            type="button"
            onClick={() => onRun(agent.trim(), mode)}
            className="rounded-md border border-brand/50 bg-brand/10 px-2.5 py-1 font-mono text-[10.5px] text-brand transition-colors hover:bg-brand/20"
          >
            <Trans>▶ Run</Trans>
          </button>
        </div>
      </div>
      <p className="mt-2 font-mono text-[10px] leading-relaxed text-ink-faint">
        {modeHint} ·{' '}
        <Trans>
          the run executes core&apos;s <code className="text-ink-dim">run-plan</code> skill headlessly in an
          isolated worktree: it commits per phase but never pushes, and stops with PLAN BLOCKED if a phase needs a
          human.
        </Trans>
      </p>
    </div>
  );
}
