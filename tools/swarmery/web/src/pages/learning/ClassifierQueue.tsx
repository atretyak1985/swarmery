// The classifier's label queue, under the question cards on Learning →
// Classifier: the local model's answers, one group per session, waiting for the
// operator to say whether they are right. Moved here from the Inbox — it blocks
// nothing, and here it sits next to the questions and how often they agree.
//
// The only write is postGroundTruth: an option click records that option, and
// "✓ right" records every answer of the group as given. skip records nothing (a
// wrong answer is worse than none) and hides the group for this visit. An audit
// sample marks the agent's label "· agent says"; the operator still answers.

import { t } from '@lingui/core/macro';
import { Trans, useLingui } from '@lingui/react/macro';
import { useState } from 'react';
import { Link } from 'react-router-dom';
import { postGroundTruth, type QueueItem } from '../../api/decisions';
import { Loading } from '../../components/ui';
import { ageLabel } from '../canwait/laterModel';
import type { ClassifierGroup } from './classifierQueueModel';
import { useClassifierQueue } from './useClassifierQueue';

/** The in-page anchor the question cards link to. */
export const CLASSIFIER_QUEUE_ANCHOR = 'classifier-queue';

const BTN = 'rounded-[7px] border px-[13px] py-[7px] font-mono text-[11.5px] leading-[normal] disabled:opacity-50';
const PRIMARY = `${BTN} border-brand bg-brand-bg font-bold text-brand`;
const SECONDARY = `${BTN} border-line-strong bg-transparent text-ink-2`;

function agreeLine(agree: number, answered: number): string {
  const matched = String(agree);
  const total = String(answered);
  return t`agent matched you on ${matched} of ${total}`;
}

/** "d2.task_type" → "task type". */
function questionLabel(q: QueueItem): string {
  const tail = q.questionId.split('.').pop() ?? q.questionId;
  return tail.replace(/_/g, ' ');
}

function QueueGroup({
  group,
  busy,
  error,
  now,
  onAnswer,
  onSkip,
}: {
  group: ClassifierGroup;
  busy: boolean;
  error: string | null;
  now: number;
  onAnswer: (write: () => Promise<unknown>) => void;
  onSkip: () => void;
}): JSX.Element {
  const { t } = useLingui();
  const qs = group.questions;
  const and = t`and`;
  const answers = (
    <>
      {qs.map((q, i) => (
        <span key={q.id}>
          {i > 0 && (i === qs.length - 1 ? ` ${and} ` : ', ')}
          <span className="text-brand">{q.answer}</span>
        </span>
      ))}
    </>
  );
  const groupSize = qs.length;
  const age = ageLabel(group.ageIso, now);
  return (
    <li aria-label={group.title} className="rounded-xl border border-line bg-surface px-[14px] py-3">
      <div className="flex flex-wrap items-baseline gap-[10px]">
        <h3 className="m-0 text-[13.5px] font-medium text-ink">{group.title}</h3>
        <span className="font-mono text-[10px] text-ink-faint">
          {group.context}
          {age !== '' && ` · ${age}`}
        </span>
      </div>
      <p className="mt-[5px] mb-0 text-[12.5px] leading-normal text-ink-2">
        <Trans>Was this {answers}?</Trans>
      </p>
      <div className="mt-2 flex flex-col gap-2.5">
        {qs.map((q) => (
          <div key={q.id}>
            <div className="font-mono text-[10px] tracking-[0.1em] text-ink-faint uppercase">{questionLabel(q)}</div>
            <div className="mt-1 flex flex-wrap gap-1.5">
              {q.options.map((opt) => (
                <button
                  key={opt}
                  type="button"
                  disabled={busy}
                  onClick={() => onAnswer(() => postGroundTruth(q.id, opt))}
                  className={`${BTN} ${opt === q.answer ? 'border-brand text-brand' : 'border-line-strong text-ink-3 hover:text-ink'}`}
                >
                  {opt}
                  {group.suggestion?.answers[q.id] === opt && (
                    <span className="ml-1.5 font-normal text-ink-faint">
                      <Trans>· agent says</Trans>
                    </span>
                  )}
                </button>
              ))}
            </div>
          </div>
        ))}
      </div>
      {error !== null && (
        <div role="alert" className="mt-2 font-mono text-[11px] text-red">
          {error}
        </div>
      )}
      <div className="mt-3 flex flex-wrap items-center gap-2">
        <button
          type="button"
          className={PRIMARY}
          disabled={busy}
          onClick={() => onAnswer(() => Promise.all(qs.map((q) => postGroundTruth(q.id, q.answer))))}
        >
          {groupSize === 1 ? t`✓ right` : t`✓ right, all ${groupSize}`}
        </button>
        <button type="button" className={SECONDARY} disabled={busy} onClick={onSkip}>
          <Trans>skip</Trans>
        </button>
        <Link
          to={`/sessions/${group.sessionUuid}`}
          className="ml-auto font-mono text-[10.5px] leading-[normal] text-ink-faint transition-colors hover:text-brand"
        >
          <Trans>open session →</Trans>
        </Link>
      </div>
    </li>
  );
}

/** The label queue in `scope` (null = fleet). */
export function ClassifierQueue({ scope, now = Date.now() }: { scope: string | null; now?: number }): JSX.Element {
  const { t } = useLingui();
  const { groups, loading, error, audit, reload } = useClassifierQueue(scope);
  const [skipped, setSkipped] = useState<ReadonlySet<string>>(() => new Set());
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState<{ key: string; message: string } | null>(null);

  const visible = groups.filter((g) => !skipped.has(g.key));

  const answer = (key: string, write: () => Promise<unknown>): void => {
    if (busy) return;
    setBusy(true);
    setFailed(null);
    write()
      .then(reload)
      .catch((e: unknown) => setFailed({ key, message: e instanceof Error ? e.message : String(e) }))
      .finally(() => setBusy(false));
  };

  return (
    <section id={CLASSIFIER_QUEUE_ANCHOR} aria-labelledby="classifier-queue-title" className="mt-6 scroll-mt-4">
      <h2
        id="classifier-queue-title"
        className="font-mono text-[10px] font-normal tracking-[0.14em] text-ink-faint uppercase"
      >
        <Trans>Answers to check</Trans>
      </h2>
      <p className="mt-[6px] mb-0 max-w-[60ch] text-[12px] leading-normal text-ink-3">
        <Trans>
          Your answer is the only thing that tells us whether to trust the local model. Pick the correct option when
          the guess is wrong; if you don't remember the session, skip — a wrong answer is worse than none.
        </Trans>
      </p>
      {audit !== null && audit.answered > 0 && (
        <div className="mt-2 font-mono text-[10.5px] text-ink-faint">{agreeLine(audit.agree, audit.answered)}</div>
      )}
      {error !== null && (
        <div role="alert" className="mt-3 text-[12px] text-red">
          {error}
        </div>
      )}
      {loading ? (
        <div className="mt-3">
          <Loading label={t`loading…`} />
        </div>
      ) : visible.length === 0 ? (
        error === null && (
          <p className="mt-3 mb-0 text-[12px] text-ink-faint">
            <Trans>Nothing to check.</Trans>
          </p>
        )
      ) : (
        <ul className="mt-3 flex flex-col gap-2 p-0">
          {visible.map((g) => (
            <QueueGroup
              key={g.key}
              group={g}
              busy={busy}
              error={failed?.key === g.key ? failed.message : null}
              now={now}
              onAnswer={(write) => answer(g.key, write)}
              onSkip={() => setSkipped((prev) => new Set(prev).add(g.key))}
            />
          ))}
        </ul>
      )}
    </section>
  );
}
