// The plan critic's answer at the review stop of the plan stage (plan 101):
// "What is weakest" — a fresh, read-only session's points about the plan,
// between the stage's files and the remark box. Each point can be opened (its
// evidence, cost and change), its plan file opened in the file view, and — when
// it is about a file the plan stage may change — chosen to go back with
// "Return". The critic never blocks a decision: this card only informs.
//
// Read through GET /api/projects/{id}/planning/critique, refreshed on the
// project events the wizard page already listens to and every 10 s while the
// critic runs; "Run again" / "Run the critic" is POST on the same path. An
// older daemon without the route (404, or 503 when the critic is not attached)
// shows no card at all.

import { plural, t } from '@lingui/core/macro';
import { Trans, useLingui } from '@lingui/react/macro';
import { useCallback, useEffect, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { fetchPlanningCritique, runPlanningCritique } from '../../api';
import type { PlanCritique, PlanCritiquePoint, WSMessage } from '../../api/types';
import { useLiveUpdates } from '../../lib/ws';
import { useSessionHref } from '../../lib/sessionHref';

/** Poll cadence while a critic runs (the WS refresh is the fast path). */
const RUNNING_POLL_MS = 10_000;

/** The file part of an evidence entry: "README.md:42" → "README.md". */
export function evidenceFile(entry: string): string {
  const s = entry.trim();
  const m = /^(.*?):\d+(?:[-–]\d+)?(?:\s.*)?$/.exec(s);
  return (m?.[1] ?? s).trim();
}

function critiqueKey(c: PlanCritique | null | undefined): string {
  return c ? `${c.sessionUuid}@${c.startedAt}` : '';
}

export function StageCritique({
  projectId,
  planFiles,
  chosen,
  onChosenChange,
  onOpenFile,
  onAvailable,
}: {
  projectId: number;
  /** Plan-relative paths of the plan dir's files: evidence naming one opens it. */
  planFiles: readonly string[];
  /** Numbers of the points chosen to go back with "Return". */
  chosen: readonly number[];
  onChosenChange: (next: number[]) => void;
  /** Open a plan file in the stop's file view. */
  onOpenFile: (path: string) => void;
  /** Whether the card is on screen (false for an older daemon without the route). */
  onAvailable?: (shown: boolean) => void;
}): JSX.Element | null {
  const { t: tt } = useLingui();
  const sessionHref = useSessionHref();
  // undefined = not read yet; 'absent' = the daemon has no critic.
  const [critique, setCritique] = useState<PlanCritique | null | undefined | 'absent'>(undefined);
  const [loadFailed, setLoadFailed] = useState(false);
  const [running, setRunning] = useState(false);
  const [runError, setRunError] = useState<string | null>(null);
  const [open, setOpen] = useState<Set<number>>(() => new Set([1]));
  const alive = useRef(true);

  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);

  const load = useCallback((): void => {
    fetchPlanningCritique(projectId)
      .then((c) => {
        if (!alive.current) return;
        setLoadFailed(false);
        setCritique(c === undefined ? 'absent' : c);
      })
      .catch(() => {
        if (alive.current) setLoadFailed(true);
      });
  }, [projectId]);

  useEffect(() => {
    load();
  }, [load]);

  const onMessage = useCallback(
    (msg: WSMessage): void => {
      if (msg.type === 'session_updated' || msg.type === 'task_updated') load();
    },
    [load],
  );
  useLiveUpdates(onMessage, load);

  const current = critique === 'absent' ? undefined : critique;
  const isRunning = current?.status === 'running';
  useEffect(() => {
    if (!isRunning) return;
    const timer = window.setInterval(load, RUNNING_POLL_MS);
    return () => {
      window.clearInterval(timer);
    };
  }, [isRunning, load]);

  // A new critique (a new run) starts with no point chosen and its first open.
  const key = critiqueKey(current);
  const lastKey = useRef(key);
  const chosenRef = useRef(chosen);
  chosenRef.current = chosen;
  useEffect(() => {
    if (lastKey.current === key) return;
    const hadOne = lastKey.current !== '';
    lastKey.current = key;
    setOpen(new Set([1]));
    if (hadOne && chosenRef.current.length > 0) onChosenChange([]);
  }, [key, onChosenChange]);

  const shown = critique !== undefined && critique !== 'absent';
  useEffect(() => {
    onAvailable?.(shown);
  }, [shown, onAvailable]);

  if (critique === 'absent') return null;
  if (critique === undefined && !loadFailed) return null;

  const run = (): void => {
    setRunning(true);
    setRunError(null);
    runPlanningCritique(projectId)
      .then((c) => {
        if (alive.current) setCritique(c);
      })
      .catch((e: unknown) => {
        if (alive.current) setRunError(e instanceof Error ? e.message : String(e));
      })
      .finally(() => {
        if (alive.current) setRunning(false);
      });
  };

  const toggleOpen = (n: number): void => {
    setOpen((prev) => {
      const next = new Set(prev);
      if (next.has(n)) next.delete(n);
      else next.add(n);
      return next;
    });
  };
  const toggleChosen = (n: number, on: boolean): void => {
    const next = on ? [...chosen.filter((x) => x !== n), n] : chosen.filter((x) => x !== n);
    onChosenChange(next.sort((a, b) => a - b));
  };

  const runButton = (label: string): JSX.Element => (
    <button
      type="button"
      disabled={running}
      onClick={run}
      className="rounded-md border border-line bg-surface px-2.5 py-1 text-[11.5px] font-semibold text-ink-2 transition-colors hover:bg-surface2 disabled:opacity-50"
    >
      {label}
    </button>
  );

  const fileSet = new Set(planFiles);
  const titleId = `stage-critique-title-${String(projectId)}`;

  let statusLine: JSX.Element | null = null;
  if (current === null) {
    statusLine = (
      <span>
        <Trans>No critique of this plan yet.</Trans>
      </span>
    );
  } else if (current !== undefined) {
    switch (current.status) {
      case 'running':
        statusLine = (
          <span>
            <Trans>The critic is reading the plan…</Trans>{' '}
            {current.sessionUuid !== '' && (
              <Link to={sessionHref(current.sessionUuid)} className="text-brand underline-offset-2 hover:underline">
                <Trans>open its session</Trans>
              </Link>
            )}
          </span>
        );
        break;
      case 'failed':
        statusLine = (
          <span className="text-red">
            {current.detail !== '' ? (
              <Trans>The critic failed: {current.detail}</Trans>
            ) : (
              <Trans>The critic failed.</Trans>
            )}
          </span>
        );
        break;
      case 'cancelled':
        statusLine = (
          <span>
            <Trans>The critic was cancelled.</Trans>
          </span>
        );
        break;
      case 'done':
        statusLine = current.stale ? (
          <span className="text-amber">
            <Trans>The plan changed after this was written.</Trans>
          </span>
        ) : (
          <span>
            {plural(current.points.length, {
              one: '# point, weakest first',
              few: '# points, weakest first',
              many: '# points, weakest first',
              other: '# points, weakest first',
            })}
          </span>
        );
        break;
    }
  }

  const status = current?.status;
  const showRunFresh = current === null || status === 'cancelled';
  const showRunAgain = status === 'failed' || (status === 'done' && current?.stale === true);

  return (
    <section aria-labelledby={titleId} className="rounded-xl border border-line bg-surface px-4 py-3">
      <h3 id={titleId} className="font-display text-[14px] font-semibold text-ink">
        <Trans>What is weakest</Trans>
      </h3>
      <div className="mt-1 flex flex-wrap items-center gap-2 text-[12.5px] text-ink-dim">
        <p aria-live="polite" className="min-w-0">
          {statusLine}
        </p>
        {showRunFresh && runButton(tt`Run the critic`)}
        {showRunAgain && runButton(tt`Run again`)}
      </div>
      {loadFailed && (
        <p className="mt-1 font-mono text-[10.5px] text-ink-faint">
          <Trans>could not read the critique — it is read again on the next update</Trans>
        </p>
      )}
      {runError !== null && <p className="mt-1 font-mono text-[10.5px] text-red">{runError}</p>}

      {status === 'failed' && current?.rawReply !== '' && current?.rawReply !== undefined && (
        <details className="mt-2">
          <summary className="cursor-pointer font-mono text-[10.5px] text-ink-faint">
            <Trans>the critic's reply as it came</Trans>
          </summary>
          <pre className="mt-1 max-h-60 overflow-auto rounded-lg border border-line bg-field px-2.5 py-2 font-mono text-[11px] whitespace-pre-wrap break-words text-ink-2">
            {current.rawReply}
          </pre>
        </details>
      )}

      {status === 'done' && current !== null && current !== undefined && current.points.length > 0 && (
        <fieldset className="mt-2 min-w-0">
          <legend className="sr-only">
            <Trans>Points to send back with the return</Trans>
          </legend>
          <ol className="flex flex-col gap-1.5">
            {current.points.map((p) => (
              <CritiquePointRow
                key={p.number}
                point={p}
                open={open.has(p.number)}
                chosen={chosen.includes(p.number)}
                taken={current.taken.includes(p.number)}
                fileSet={fileSet}
                onToggleOpen={() => toggleOpen(p.number)}
                onToggleChosen={(on) => toggleChosen(p.number, on)}
                onOpenFile={onOpenFile}
              />
            ))}
          </ol>
        </fieldset>
      )}

      {status === 'done' && current !== null && current !== undefined && current.notChecked.trim() !== '' && (
        <div className="mt-2">
          <div className="font-mono text-[10.5px] tracking-[0.1em] text-ink-faint uppercase">
            <Trans>Not checked</Trans>
          </div>
          <p className="mt-0.5 max-w-[80ch] text-[12px] leading-relaxed text-ink-dim">{current.notChecked}</p>
        </div>
      )}
    </section>
  );
}

function confidenceWord(c: string): string {
  switch (c.trim().toLowerCase()) {
    case 'high':
      return t`high confidence`;
    case 'medium':
      return t`medium confidence`;
    case 'low':
      return t`low confidence`;
    default:
      return c.trim() === '' ? '' : t`confidence: ${c.trim()}`;
  }
}

function CritiquePointRow({
  point,
  open,
  chosen,
  taken,
  fileSet,
  onToggleOpen,
  onToggleChosen,
  onOpenFile,
}: {
  point: PlanCritiquePoint;
  open: boolean;
  chosen: boolean;
  taken: boolean;
  fileSet: ReadonlySet<string>;
  onToggleOpen: () => void;
  onToggleChosen: (on: boolean) => void;
  onOpenFile: (path: string) => void;
}): JSX.Element {
  const { t: tt } = useLingui();
  const n = point.number;
  const bodyId = `critique-point-${String(n)}`;
  const fileButton = (path: string, label: string): JSX.Element => (
    <button
      type="button"
      onClick={() => onOpenFile(path)}
      className="font-mono text-[11px] text-brand underline-offset-2 hover:underline"
    >
      {label}
    </button>
  );
  const confidence = confidenceWord(point.confidence);

  return (
    <li className="rounded-lg border border-line bg-surface2/40 px-2.5 py-2">
      <div className="flex items-start gap-2">
        {point.returnable ? (
          <input
            type="checkbox"
            checked={chosen}
            onChange={(e) => onToggleChosen(e.target.checked)}
            aria-label={tt`Send point ${n} back`}
            className="mt-[3px] shrink-0 accent-green"
          />
        ) : (
          <span aria-hidden="true" className="mt-[3px] inline-block w-[13px] shrink-0" />
        )}
        <button
          type="button"
          aria-expanded={open}
          aria-controls={bodyId}
          onClick={onToggleOpen}
          className="flex min-w-0 flex-1 flex-wrap items-baseline gap-x-2 text-left"
        >
          <span className="text-[12.5px] font-medium text-ink">{point.what}</span>
          {confidence !== '' && <span className="font-mono text-[10.5px] text-ink-faint">{confidence}</span>}
          {taken && (
            <span className="font-mono text-[10.5px] text-green">
              <Trans>sent back before</Trans>
            </span>
          )}
        </button>
      </div>
      {!point.returnable && point.file !== '' && (
        <p className="mt-1 pl-[21px] text-[11.5px] text-amber">
          <Trans>Fix this in {fileButton(point.file, point.file)} by hand</Trans>
        </p>
      )}
      {open && (
        <dl id={bodyId} className="mt-1.5 grid gap-1 pl-[21px] text-[12px] leading-relaxed">
          {point.evidence.length > 0 && (
            <div>
              <dt className="font-mono text-[10px] tracking-[0.08em] text-ink-faint uppercase">
                <Trans>Evidence</Trans>
              </dt>
              <dd>
                <ul className="flex flex-col gap-0.5">
                  {point.evidence.map((e) => {
                    const f = evidenceFile(e);
                    return (
                      <li key={e} className="break-all">
                        {fileSet.has(f) ? (
                          fileButton(f, e)
                        ) : (
                          <span className="font-mono text-[11px] text-ink-2">{e}</span>
                        )}
                      </li>
                    );
                  })}
                </ul>
              </dd>
            </div>
          )}
          {point.cost.trim() !== '' && (
            <div>
              <dt className="font-mono text-[10px] tracking-[0.08em] text-ink-faint uppercase">
                <Trans>Cost of leaving it</Trans>
              </dt>
              <dd className="text-ink-dim">{point.cost}</dd>
            </div>
          )}
          {point.change.trim() !== '' && (
            <div>
              <dt className="font-mono text-[10px] tracking-[0.08em] text-ink-faint uppercase">
                <Trans>Change</Trans>
              </dt>
              <dd className="text-ink-2">{point.change}</dd>
            </div>
          )}
        </dl>
      )}
    </li>
  );
}
