// What a session waits on, pinned above its composer: the ask in one sentence, the
// command, and the answer, by the same calls the Needs you page makes. The amber of
// the card is the one thing on the page that is.
//
//   approval           allow once / deny, the note goes out as the deny reason
//   prod deploy        deny only: the daemon refuses a remote approve with 403, so
//                      the confirmation is the session's own terminal
//   question           one single-select question as a radio list; anything richer
//                      (several questions, multi-select, a free answer) keeps the
//                      Approvals form, which already handles it
//   awaiting reply     the session's question, its suggested replies when the
//                      daemon extracted them, and the composer otherwise; with
//                      no way to reach a live process the card says so and
//                      its button is off
//
// `always allow in <project>` needs the rules form, so the card opens
// it rather than growing a second one. Deny asks for its optional reason on the
// first press and sends on the second: the reason goes to Claude verbatim.

import { useLingui } from '@lingui/react/macro';
import { useCallback, useEffect, useId, useMemo, useRef, useState, type MutableRefObject } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import { fetchApprovals, resolveApproval, type ApprovalAction } from '../../api';
import type { NeedsYouItem, PermissionRequest, SessionDetail } from '../../api/types';
import { BTN, BTN_ANSWER, BTN_STOP } from '../../components/place/buttons';
import type { DecisionTier } from '../../components/place/DecisionCard';
import { buildAnswers, EMPTY_DRAFT, questionsOf, type AnswerMap } from '../../lib/approvals';
import { projectLabel } from '../../lib/format';
import { compactSpan } from '../../lib/sessionsView';
import { useNowMs } from '../../lib/sessionState';
import { PendingCard } from '../Approvals';
import { countdown } from './headerSentence';
import type { PaneActions } from './SessionPane';

/** Needs you, on this request: the always-allow rules live on its card there. */
function needsYouHref(slug: string | undefined, requestId: number | null): string {
  const query = requestId === null ? 'tab=approvals' : `tab=approvals&request=${String(requestId)}`;
  return `${slug === undefined ? '' : `/p/${slug}`}/needs-you?${query}`;
}

/** The pending permission request behind a gate, or null until it is known (and
 * when the gate has no request). `refresh` re-reads it: the pane bumps it on the
 * session's session_updated frames, since a request can settle between them. */
export function usePendingRequest(
  requestId: number | null,
  projectSlug: string,
  refresh = 0,
): PermissionRequest | null {
  const [request, setRequest] = useState<PermissionRequest | null>(null);
  useEffect(() => {
    if (requestId === null) {
      setRequest(null);
      return undefined;
    }
    let live = true;
    fetchApprovals('pending', projectSlug)
      .then((rows) => {
        if (live) setRequest(rows.find((r) => r.id === requestId) ?? null);
      })
      .catch(() => undefined); // the card falls back to the queue's preview
    return () => {
      live = false;
    };
  }, [requestId, projectSlug, refresh]);
  return request;
}

export function gateTier(item: NeedsYouItem, request: PermissionRequest | null): DecisionTier {
  if (item.kind === 'prod_deploy_local' || request?.riskClass === 'prod-deploy') return 'destructive';
  if (item.kind === 'question' || item.kind === 'awaiting_reply') return 'question';
  return 'write';
}

export function SessionGate({
  item,
  session,
  onChanged,
  onOpenComposer,
  canCompose,
  actions,
  request: given,
}: {
  item: NeedsYouItem;
  /** The request, when the host already reads it; absent → the card reads it. */
  request?: PermissionRequest | null;
  session: SessionDetail;
  /** The queue moved: reload it, so the card and the row settle. */
  onChanged: () => void;
  onOpenComposer: () => void;
  /** A written reply has a way in: the composer, or the link mod's prompt. */
  canCompose: boolean;
  actions: MutableRefObject<PaneActions>;
}): JSX.Element {
  const { t } = useLingui();
  const navigate = useNavigate();
  const { slug } = useParams<{ slug?: string }>();
  const nowMs = useNowMs(1000);
  const fetched = usePendingRequest(given === undefined ? item.requestId : null, session.projectSlug);
  const request = given === undefined ? fetched : given;
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [denying, setDenying] = useState(false);
  const [reason, setReason] = useState('');
  const [pick, setPick] = useState<number>(0);
  const group = useId();

  const requestId = item.requestId;

  const resolve = useCallback(
    (action: ApprovalAction, note?: string, answers?: AnswerMap): void => {
      if (requestId === null) return;
      setBusy(true);
      setError(null);
      resolveApproval(requestId, action, note, answers)
        .catch((e: unknown) => setError(e instanceof Error ? e.message : String(e)))
        .finally(() => {
          setBusy(false);
          onChanged();
        });
    },
    [requestId, onChanged],
  );

  const questions = useMemo(
    () => (request?.toolName === 'AskUserQuestion' ? questionsOf(request) : null),
    [request],
  );
  const single = questions?.length === 1 && questions[0]?.multiSelect === false ? questions[0] : null;
  const options = single?.options.map((o) => o.label) ?? [];
  const consequences = single?.options.map((o) => o.description) ?? [];
  const pickedLabel = options[pick] ?? null;

  const tier = gateTier(item, request);
  const asks = tier === 'question';
  const localOnly = item.kind === 'prod_deploy_local' || request?.riskClass === 'prod-deploy';

  const primary = (): void => {
    if (busy) return;
    if (single !== null && questions !== null && pickedLabel !== null) {
      resolve('answer', undefined, buildAnswers(questions, [{ ...EMPTY_DRAFT, selected: [pickedLabel] }]) ?? undefined);
    } else if (asks) {
      if (canCompose) onOpenComposer();
    } else if (localOnly) {
      resolve('deny', reason.trim() === '' ? undefined : reason.trim());
    } else {
      resolve('approve');
    }
  };
  const secondary = (): void => {
    if (busy) return;
    if (asks) {
      if (canCompose) onOpenComposer();
    } else if (!denying) setDenying(true);
    else resolve('deny', reason.trim() === '' ? undefined : reason.trim());
  };

  // `e` and `x` act on what the buttons show; read through a ref by the list.
  // focusPrimary only lands on the main button (plan D-4): Enter then acts.
  const primaryRef = useRef<HTMLButtonElement>(null);
  const formRef = useRef<HTMLDivElement>(null);
  const focusPrimary = (): void => {
    const target = primaryRef.current ?? formRef.current?.querySelector<HTMLElement>('button:not(:disabled)');
    target?.focus();
  };
  useEffect(() => {
    actions.current = { primary, secondary, focusPrimary };
  });

  const richForm = request !== null && questions !== null && single === null;
  if (richForm) {
    return (
      <div ref={formRef} className="max-h-[50vh] overflow-y-auto">
        <PendingCard
          request={request}
          session={null}
          nowMs={nowMs}
          busy={busy}
          onResolve={(action, note, answers) => resolve(action, note, answers)}
        />
      </div>
    );
  }

  const tool = item.toolName;
  const project = projectLabel(session.projectName, session.projectSlug);
  const clock = request === null ? null : countdown(request.expiresAt, nowMs);
  const waited = compactSpan(nowMs - new Date(item.blockingSince).getTime());
  const lead = asks
    ? t`Waiting for your answer for ${waited}.`
    : localOnly
      ? t`Waiting for you for ${waited}.`
      : t`Waiting for your permission for ${waited}.`;
  const ask = asks
    ? item.question !== ''
      ? item.question
      : item.preview
    : localOnly
      ? t`This is a production deploy: confirm it in the session's own terminal.`
      : tool === 'Bash'
        ? t`Claude wants to run a command:`
        : t`Claude wants to use ${tool}:`;
  const unreachable = asks && single === null && !canCompose;
  const label = asks
    ? pickedLabel !== null
      ? t`Answer: ${pickedLabel}`
      : t`Write a reply`
    : localOnly
      ? t`Deny`
      : t`Allow`;

  return (
    <section
      aria-label={lead}
      data-testid="session-gate"
      className={`flex flex-col gap-2 rounded-lg border bg-brand-bg px-3.5 py-3 text-[13px] leading-5 ${
        localOnly ? 'border-red' : 'border-brand'
      }`}
    >
      <div className="flex items-baseline gap-3">
        <p className="m-0 min-w-0 flex-1 text-ink-2">
          <b className={`font-semibold ${localOnly ? 'text-red' : 'text-brand'}`}>{lead}</b> {ask}
        </p>
        {clock !== null && (
          <span className="shrink-0 font-mono text-[11px] text-ink-dim">{t`expires in ${clock}`}</span>
        )}
      </div>
      {!asks && item.preview !== '' && (
        <code className="block max-h-[132px] overflow-y-auto rounded-md bg-surface px-2.5 py-[7px] font-mono text-[12px] leading-[18px] whitespace-pre-wrap [overflow-wrap:anywhere] text-ink">
          {item.preview}
        </code>
      )}
      {options.length > 0 && (
        <div role="radiogroup" aria-label={ask} className="flex max-h-[34vh] flex-col gap-1 overflow-y-auto">
          {options.map((option, i) => (
            <label
              // Labels may repeat; the position is what the answer sends.
              // eslint-disable-next-line react/no-array-index-key
              key={i}
              className={`flex cursor-pointer items-start gap-2.5 rounded-md border bg-surface px-2.5 py-1.5 ${
                i === pick ? 'border-brand' : 'border-line'
              }`}
            >
              <input
                type="radio"
                name={group}
                checked={i === pick}
                onChange={() => setPick(i)}
                className="mt-1 accent-brand"
              />
              <span className="min-w-0">
                <span className="block font-medium text-ink">{option}</span>
                {(consequences[i] ?? '') !== '' && (
                  <span className="block text-[12px] leading-4 text-ink-dim">{consequences[i]}</span>
                )}
              </span>
            </label>
          ))}
        </div>
      )}
      {(denying || localOnly) && (
        <input
          value={reason}
          onChange={(e) => setReason(e.target.value)}
          placeholder={t`why you deny, for the session`}
          aria-label={t`why you deny, for the session`}
          className="h-8 w-full rounded-lg border border-line-strong bg-surface px-3 text-[13px] text-ink placeholder:text-ink-faint focus-visible:border-ink-dim focus-visible:outline-none"
        />
      )}
      {unreachable && (
        <p className="m-0 text-[12px] leading-[17px] text-ink-dim">
          {t`running in a terminal without link control · answer there, turn on swarmery-link's "control" option, or stop it to reply here`}
        </p>
      )}
      <div className="flex flex-wrap items-center gap-2">
        <button
          ref={primaryRef}
          type="button"
          onClick={primary}
          disabled={busy || (asks && single === null && (request !== null || !canCompose))}
          className={`${localOnly ? BTN_STOP : BTN_ANSWER} max-w-full`}
        >
          <span className="truncate">{label}</span>
        </button>
        {!localOnly && (!asks || options.length > 0) && (
          <button
            type="button"
            onClick={secondary}
            disabled={busy || (asks && !canCompose)}
            {...(asks ? {} : { 'data-tip': t`a denial stops the session, the transcript stays` })}
            className={BTN}
          >
            {asks ? t`Write my own` : denying ? t`Deny and send` : t`Deny`}
          </button>
        )}
        {!asks && !localOnly && (
          <button
            type="button"
            onClick={() => navigate(needsYouHref(slug, item.requestId))}
            className="cursor-pointer bg-transparent px-1 text-[13px] text-ink-dim transition-colors hover:text-ink hover:underline"
          >
            {t`Always allow in ${project}…`}
          </button>
        )}
      </div>
      {error !== null && (
        <div role="alert" className="text-[12px] text-red">
          {error}
        </div>
      )}
    </section>
  );
}
