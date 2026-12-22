// The `review` kind of what can wait: a plan branch review (phase_reviews scope=plan)
// that read every phase's run branch once the plan was complete, looking at the
// seams between phases. It is advisory — it blocked nothing and re-ran nothing —
// so the one decision is to acknowledge it. The list row is the shared ListRow;
// what lives here is the detail body (the findings, monospace and scrollable, and
// the link to the plan). InboxDetail owns the Ack button, bound to `e` like every
// kind's primary.
//
// The verdict badge is shared with the phase panel's Review tab.

import { Trans, useLingui } from '@lingui/react/macro';
import { Link } from 'react-router-dom';
import { type Review, type ReviewVerdict, reviewShotUrl } from '../../api/reviews';
import { plansTaskHref } from '../plans/plansUrl';
import { ageLabel, findingsLabel, REVIEW_VERDICT_UI } from './laterModel';

const VERDICT_CLS: Record<ReviewVerdict, string> = {
  pass: 'border-green/40 bg-green/10 text-green',
  fail: 'border-red/40 bg-red/10 text-red',
  // amber: the app's needs-a-human colour — an inconclusive review is not a failing grade.
  inconclusive: 'border-amber/40 bg-amber/10 text-amber',
};

/** "review failed" as a chip; the detail (class, reasons) is its tooltip. */
export function ReviewVerdictBadge({ verdict, detail = '' }: { verdict: ReviewVerdict; detail?: string }): JSX.Element {
  const verdictWord = REVIEW_VERDICT_UI[verdict] ?? verdict;
  return (
    <span
      className={`shrink-0 rounded border px-1.5 py-px font-mono text-[9.5px] ${VERDICT_CLS[verdict] ?? VERDICT_CLS.inconclusive}`}
      {...(detail !== '' ? { 'data-tip': detail } : {})}
    >
      <Trans>review {verdictWord}</Trans>
    </span>
  );
}

/** The detail body: what was reviewed, the verdict, the findings, and the way to the plan. */
export function ReviewDetail({ review, now }: { review: Review; now: number }): JSX.Element {
  const { t } = useLingui();
  const findings = review.findings.trim();
  const age = ageLabel(review.startedAt, now);
  return (
    <>
      <div className="mt-3 flex flex-wrap items-center gap-2 font-mono text-[10.5px] text-ink-faint">
        <ReviewVerdictBadge verdict={review.verdict} detail={review.detail} />
        <span>{findingsLabel(review.findings)}</span>
        <span>
          <Trans>· started {age} ago</Trans>
        </span>
        {review.projectSlug !== '' && (
          <Link
            to={plansTaskHref(review.projectSlug, review.taskId)}
            className="ml-auto text-ink-dim hover:text-brand hover:underline"
          >
            <Trans>open the plan →</Trans>
          </Link>
        )}
      </div>
      <p className="mt-3 text-[13px] leading-[1.6] text-ink-3">
        {review.scope === 'live' ? (
          <Trans>
            Every phase of this plan finished. An agent started the app with all of them in it, used it in a browser and
            kept screenshots. Nothing was blocked or re-run.
          </Trans>
        ) : (
          <Trans>
            Every phase of this plan finished. A read-only reviewer read all of their run branches together, looking
            at the seams between phases — what one phase hands over and another expects. Nothing was blocked or
            re-run.
          </Trans>
        )}
      </p>
      {review.verdict === 'inconclusive' && review.detail !== '' && (
        <div className="mt-2 font-mono text-[11px] text-amber">{review.detail}</div>
      )}
      <div className="mt-3 font-mono text-[10px] tracking-[0.1em] text-ink-faint uppercase">
        <Trans>findings</Trans>
      </div>
      <pre
        aria-label={t`review findings`}
        className="mt-1.5 max-h-[320px] overflow-auto rounded-[8px] border border-line bg-bg px-3 py-2.5 font-mono text-[11.5px] whitespace-pre-wrap text-ink-2"
      >
        {findings === '' ? t`The reviewer left no findings text.` : findings}
      </pre>
      {(review.shots?.length ?? 0) > 0 && (
        <div className="mt-3 grid grid-cols-2 gap-2">
          {review.shots?.map((name) => (
            <a key={name} href={reviewShotUrl(review.id, name)} target="_blank" rel="noreferrer" className="min-w-0">
              <img
                src={reviewShotUrl(review.id, name)}
                alt={name}
                loading="lazy"
                className="w-full rounded-[8px] border border-line"
              />
              <span className="mt-1 block truncate font-mono text-[10px] text-ink-faint">{name}</span>
            </a>
          ))}
        </div>
      )}
    </>
  );
}
