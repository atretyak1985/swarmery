// The staged wizard's review stop (SC-10): the planner closed a stage and the
// wizard waits in `awaiting_review`. The stop shows the plan's files in the
// same tree + tabs + pane as the plan page (PlanFilesView over the wizard's
// own source), with the stage's files marked and its main file open, and asks
// for a decision: Approve (the next stage starts, or the plan is done after
// "phases") or Return with a remark (the same stage runs again around it).
//
// A fragment selected in the open file can be quoted into the remark, so the
// operator points at the text instead of retelling it. A file can also be
// fixed by hand (the pane's Edit view) — the server allows that only here.
//
// With the daemon's plan branch mode on, the last stop of a plan kept in the
// project's specs/ also offers to open the plan's PR into the default branch
// (on by default); the approve call carries the choice as {openPr}.
//
// At the plan stage the critic's answer sits between the files and the remark
// (StageCritique, plan 101): chosen points go back with "Return" as
// {critiquePoints}, enough on their own to return the stage. The critic never
// gates Approve.

import { plural } from '@lingui/core/macro';
import { Trans, useLingui } from '@lingui/react/macro';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { approvePlanningStage, returnPlanningStage } from '../../api';
import { Loading } from '../../components/ui';
import { PlanFilesView } from '../plans/files/PlanFilesView';
import type { PlanFilesSource } from '../plans/files/planFilesSource';
import { StageCritique } from './StageCritique';
import { appendQuote, type StageQuote } from './stageQuote';
import { StageRemark } from './StageRemark';
import {
  isStageFile,
  STAGE_LABEL,
  stageDefaultFile,
  stageNumber,
  WIZARD_STAGES,
  type WizardStage,
  wizardFilesSource,
} from './wizardFilesSource';

export function StageReview({
  projectId,
  stage,
  offerPr = false,
  onDecided,
  onError,
}: {
  projectId: number;
  stage: WizardStage;
  /** The wizard's status offers the plan PR (PlanningStatus.planPrOffer); shown
   * on the last stage only. */
  offerPr?: boolean;
  /** A decision went through; `status` is the wizard's next status. */
  onDecided: (status: string) => void;
  /** A decision failed (a 409 when the wizard moved): show it and refetch. */
  onError: (e: unknown) => void;
}): JSX.Element {
  const { t, i18n } = useLingui();
  const [activePath, setActivePath] = useState<string | null>(null);
  const [remark, setRemark] = useState('');
  const [caretAt, setCaretAt] = useState(0);
  const [busy, setBusy] = useState(false);
  const [openPr, setOpenPr] = useState(true);
  const [chosen, setChosen] = useState<number[]>([]);
  const [critiqueShown, setCritiqueShown] = useState(false);
  const onChosenChange = useCallback((next: number[]) => setChosen(next), []);

  // The listing is read once here, before the view mounts (so the previous
  // stage's open tab never flashes up), and handed to the view's first list()
  // so the stop costs one request; later list() calls (a retry) read afresh.
  type Listing = Awaited<ReturnType<PlanFilesSource['list']>>;
  const [preload, setPreload] = useState<{ files: Listing['files'] } | null>(null);
  const firstList = useRef<Listing | null>(null);
  useEffect(() => {
    let alive = true;
    wizardFilesSource(projectId)
      .list()
      .then((r) => {
        firstList.current = r;
        if (alive) setPreload({ files: Array.isArray(r.files) ? r.files : [] });
      })
      .catch(() => {
        // The view reads again and shows the error with its retry.
        if (alive) setPreload({ files: [] });
      });
    return () => {
      alive = false;
    };
  }, [projectId]);
  const source = useMemo<PlanFilesSource>(() => {
    const base = wizardFilesSource(projectId);
    return {
      ...base,
      list: () => {
        const cached = firstList.current;
        firstList.current = null;
        return cached !== null ? Promise.resolve(cached) : base.list();
      },
    };
  }, [projectId]);

  // The first file the view proposes on its own (a stored tab, or its first
  // file once the tree is in) is swapped for the stage's main file — spec.md,
  // README.md or the lowest phase doc — whatever tab the last stop left open.
  const defaulted = useRef(false);
  const stageMain = preload === null ? null : stageDefaultFile(stage, preload.files);
  const changeActive = (path: string | null): void => {
    if (!defaulted.current) {
      defaulted.current = true;
      setActivePath(stageMain ?? path);
      return;
    }
    setActivePath(path);
  };
  const marked = useMemo(() => (path: string) => isStageFile(stage, path), [stage]);

  const quote = (q: StageQuote): void => {
    setRemark((prev) => appendQuote(prev, q));
    setCaretAt((n) => n + 1);
  };

  const decide = (call: () => Promise<{ status: string }>): void => {
    setBusy(true);
    call()
      .then((r) => onDecided(r.status))
      .catch(onError)
      .finally(() => setBusy(false));
  };

  const n = stageNumber(stage);
  const last = n === WIZARD_STAGES.length;
  const prOffered = last && offerPr;
  const withCritique = stage === 'plan';
  const points = withCritique ? chosen : [];
  const canReturn = !busy && (remark.trim() !== '' || points.length > 0);
  const planFiles = useMemo(
    () => (preload?.files ?? []).filter((f) => f.type === 'file').map((f) => f.path),
    [preload],
  );

  return (
    <section aria-label={t`stage review`} className="mt-3 flex flex-1 flex-col gap-3">
      <div className="rounded-xl border border-amber/40 bg-amber/5 px-4 py-3">
        <div className="font-mono text-[10.5px] tracking-[0.1em] text-ink-faint uppercase">
          <Trans>waiting for your review</Trans>
        </div>
        <h2 className="mt-0.5 font-display text-[17px] font-semibold text-ink">
          <Trans>
            Stage {n} of {WIZARD_STAGES.length} — {i18n._(STAGE_LABEL[stage])}
          </Trans>
        </h2>
        <p className="mt-1 max-w-[80ch] text-[12.5px] leading-relaxed text-ink-dim">
          {last ? (
            <Trans>
              Read the files this stage wrote (marked in the tree). Approve to finish the plan, or return the stage
              with a remark.
            </Trans>
          ) : (
            <Trans>
              Read the files this stage wrote (marked in the tree). Approve to start the next stage, or return this
              one with a remark. You can also fix a file by hand in its Edit view.
            </Trans>
          )}
        </p>
      </div>

      {preload !== null ? (
        <PlanFilesView
          source={source}
          activePath={activePath}
          onActivePathChange={changeActive}
          onQuote={quote}
          marked={marked}
        />
      ) : (
        <Loading label={t`the stage's files…`} />
      )}

      {withCritique && (
        <StageCritique
          projectId={projectId}
          planFiles={planFiles}
          chosen={chosen}
          onChosenChange={onChosenChange}
          onOpenFile={setActivePath}
          onAvailable={setCritiqueShown}
        />
      )}

      <div className="rounded-xl border border-line bg-surface px-4 py-3">
        <StageRemark value={remark} onChange={setRemark} disabled={busy} caretAt={caretAt} />
        {prOffered && (
          <label className="mt-2 flex items-center gap-2 text-[12.5px] text-ink-2">
            <input
              type="checkbox"
              checked={openPr}
              disabled={busy}
              onChange={(e) => setOpenPr(e.target.checked)}
              className="accent-green"
            />
            <Trans>Open the plan's PR into main</Trans>
            <span className="font-mono text-[10.5px] text-ink-faint">
              <Trans>its phases start once the PR is merged</Trans>
            </span>
          </label>
        )}
        <div className="mt-2 flex flex-wrap items-center gap-2">
          <button
            type="button"
            disabled={busy}
            onClick={() => decide(() => approvePlanningStage(projectId, prOffered ? { openPr } : undefined))}
            className="rounded-lg border border-green/45 bg-green/12 px-3.5 py-1.5 text-[12.5px] font-semibold text-green transition-colors hover:bg-green/20 disabled:opacity-50"
          >
            <Trans>Approve stage</Trans>
          </button>
          <button
            type="button"
            disabled={!canReturn}
            onClick={() => decide(() => returnPlanningStage(projectId, remark.trim(), points))}
            className="rounded-lg border border-line bg-surface px-3.5 py-1.5 text-[12.5px] font-semibold text-ink-2 transition-colors hover:bg-surface2 disabled:opacity-50"
          >
            {points.length > 0 ? (
              plural(points.length, {
                one: 'Return with # point',
                few: 'Return with # points',
                many: 'Return with # points',
                other: 'Return with # points',
              })
            ) : (
              <Trans>Return with remark</Trans>
            )}
          </button>
          {remark.trim() === '' && points.length === 0 && (
            <span className="font-mono text-[10.5px] text-ink-faint">
              {withCritique && critiqueShown ? (
                <Trans>returning needs a remark or a point</Trans>
              ) : (
                <Trans>returning needs a remark</Trans>
              )}
            </span>
          )}
        </div>
      </div>
    </section>
  );
}
