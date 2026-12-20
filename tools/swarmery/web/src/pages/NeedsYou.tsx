// "Needs you" (handoff §1, §7): everything blocked on the operator, from
// GET /api/needs-you, live over the shared WS stream (lib/useNeedsYou). The list
// holds two groups, Decide here and Open & tick by hand; the detail is one
// DecisionCard, whatever the kind:
//
//   approval / question  allow, deny and always allow, or the question as a radio
//                        list; a prod-deploy request can only be denied here, the
//                        daemon refuses a remote approve. A plan phase stalled on
//                        the request adds «open phase»
//   stalled_phase        a link to the phase's Runs tab. Notification only: nothing
//                        here restarts it
//   prod_deploy_local    the terminal: no allow and no deny, the daemon hands a
//                        production deploy to the session's own terminal
//   awaiting_reply       the suggested replies as a radio list and a field for your
//                        own, sent to the session (the daemon resumes a stopped one
//                        and queues it on a live one's link mod) or copied as
//                        `[<session>] Re: <question>`; Dismiss hides this blocking
//                        episode in this browser
//   failed               a link to the session
//   worktree_cleanup     one repository's worktrees whose content is proven in
//                        main: a table with checkboxes, and "Remove selected"
//   phase                the phase's one state (internal/phasestate), acted on in
//                        the card: an open decision is its question with the
//                        options to pick, each with what it does to the branch, a
//                        note, and — an agent-declared stop — an answer of your own
//                        (option `other`, the note required); push, open the PR
//                        and close the phase run here, the card being the
//                        confirmation. A merge opens the code host, a hand check
//                        the phase's Criteria tab, a plan decision its planning
//                        turn, missing access the phase; a step that waits is a
//                        disabled button saying on what. Every phase card also
//                        offers «open phase →», for context only
//
// A phase row says the reason (its blocker), the plan, the phase and since when;
// it is selected like any other row (j/k, `?item=`). The ones the card finishes
// sit in Decide here, the rest in Open & tick by hand.
//
// Artboard 3b on v4 (plan D-9): a row names the kind as a word (red only for a
// phase an open decision holds), the phase or session, a one-word hint and the
// age; the detail pane stays the one DecisionCard. `e` only moves focus onto the card's main action
// (D-4), so a stray key never allows or answers anything; `x` runs the card's
// secondary button where it carries the key; `o`/→ go into the pane, ← back.
//
// Below the blocking groups, never interleaved with them, two lower sections
// (pages/canwait/useLaterItems with triage): "Can wait" — advisor findings, agent
// changes, alerts, plan reviews and lesson retirements, decided in their own
// detail (canwait/InboxDetail) with the agent's suggestion where it left one — and
// "Closed by the agent", the verdicts it applied in the last 7 days, each with
// an undo (HandledDetail). Nothing there counts towards the blocked number or
// the sidebar badge. j/k run on from the blocking rows into these; `e` focuses
// a lower card's main button the same way and `x` does nothing there (D-8).
// Answering a blocker opens the next blocker while one is left, the first row
// that can wait once none is. `?section=later|handled`, `?kind=<old Inbox tab>`
// and `?item=<row key>` (a Today feed row) open a lower row when the URL names
// nothing that blocks; the retired Inbox's URLs redirect onto them.

import { AllowPathsField } from './plans/AllowPathsField';
import { plural, t } from '@lingui/core/macro';
import { i18n } from '../i18n';
import { Trans, useLingui } from '@lingui/react/macro';
import {
  useCallback,
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type MutableRefObject,
  type ReactNode,
  type RefObject,
} from 'react';
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom';
import {
  applyWorktreeCleanup,
  createApprovalRule,
  fetchApprovals,
  fetchEpics,
  LandError,
  landPhase,
  resolveApproval,
  sendSessionMessage,
  startRevision,
} from '../api';
import { answerPhaseDecision } from '../api/guard';
import { closePhase } from '../api/phaseState';
import { TriageConflictError, undoTriageVerdict, type TriageVerdict } from '../api/triage';
import type {
  CleanupProofKind,
  Epic,
  PhaseState,
  NeedsYouCleanupCandidate,
  NeedsYouItem,
  NeedsYouPhase,
  PermissionRequest,
  PhaseStateBlocker,
  PhaseStateEvidence,
  PhaseStateOption,
  ProviderTerms,
  WorktreeCleanupPathOutcome,
} from '../api/types';
import { ApprovalContext } from '../components/ApprovalContext';
import { ChannelBadge } from '../components/ChannelBadge';
import {
  type DecisionAction,
  DecisionCard,
  type DecisionCardProps,
  LEAD_LINK,
  LEAD_PRIMARY,
  LEAD_QUIET,
  LeadOptions,
  LeadPill,
} from '../components/place/DecisionCard';
import { ListGroup } from '../components/place/ListGroup';
import { ListPane } from '../components/place/ListPane';
import { ListEmpty } from '../components/place/ListTabs';
import { ListRow } from '../components/place/ListRow';
import { PlaceLayout } from '../components/place/PlaceLayout';
import { StateGlyph } from '../components/place/StateGlyph';
import { QuestionBlock } from '../components/QuestionForm';
import { ErrorBox, Loading } from '../components/ui';
import {
  buildAnswers,
  EMPTY_DRAFT,
  questionsOf,
  requestJsonPretty,
  suggestRulePattern,
  type AnswerDraft,
  type ParsedQuestion,
} from '../lib/approvals';
import { projectLabel } from '../lib/format';
import {
  filterItems,
  groupItems,
  itemKey,
  itemKicker,
  itemPreview,
  itemTitle,
  kindLabel,
  phaseItemHref,
  replyPrefix,
  replyWithOption,
} from '../lib/needsYou';
import {
  impactLine,
  isQuickLandable,
  mergedRules,
  mergeRepeats,
  isMergedRepeat,
  kindPill,
  unblockedPhases,
  type MergedRepeat,
} from './needsYouListModel';
import { findProject } from '../lib/projectSlug';
import { safeHref } from '../lib/safeHref';
import { useScope } from '../lib/scope';
import { useSessionHref } from '../lib/sessionHref';
import { useNowMs } from '../lib/sessionState';
import { compactSpan } from '../lib/sessionsView';
import { isTypingTarget, stepKey } from '../lib/useGlobalKeys';
import { useNeedsYou } from '../lib/useNeedsYou';
import { gateTier } from './detail/SessionGate';
import { HandledDetail, verdictWording } from './canwait/HandledDetail';
import { InboxDetail } from './canwait/InboxDetail';
import {
  expiresInLabel,
  filterItems as filterLaterItems,
  groupByKind,
  INBOX_TABS,
  KIND_META,
  valueWording,
  type InboxItem,
} from './canwait/laterModel';
import { FLEET_WIDE_KINDS, useLaterItems } from './canwait/useLaterItems';
import { NEUTRAL_TERMS } from './plans/landingModel';
import { isSameOriginPath } from './plans/PhaseCard';
import type { PhaseTab } from './plans/PhasePanel';
import { conflictSentence } from './plans/LandFailure';
import {
  actionBranchNote,
  actionExplanation,
  actionLabel,
  blockerTitle,
  handoverBlameLabel,
  handoverCause,
  paramStr,
  waitText,
} from './plans/phaseStateCopy';
import { ReviseModal } from './planning/ReviseModal';
import { plansPath } from './plans/plansUrl';
import { DECISION_NOTE_MAX, isStopDecision, OWN_ANSWER, usePhaseDecisionAnswer } from './plans/usePhaseDecisionAnswer';
import { Chevron } from '../components/Chevron';
import { PhasePipeline } from './plans/PhasePipeline';
import { snoozeItem, snoozedKeys } from './needsYouSnooze';

const COPIED_MS = 2_000;
/** The deep-link schemes a terminal's focus URL may use (Warp's WARP_FOCUS_URL). */
const TERM_FOCUS_SCHEMES: readonly string[] = ['warp:'];
const INLINE = 'font-mono text-[10.5px] text-ink-faint transition-colors hover:text-brand';

/** Row keys of the lower sections. A blocking row's key starts with its kind
 * (lib/needsYou itemKey), never with one of these. */
const LATER = 'later:';
const HANDLED = 'handled:';
const laterKey = (item: InboxItem): string => `${LATER}${item.key}`;
const handledKey = (v: TriageVerdict): string => `${HANDLED}${String(v.id)}`;
/** A lower row's detail brings its own padding (InboxDetail, HandledDetail). */
const LOWER_DETAIL = 'flex min-h-full flex-col outline-none [&>*:last-child]:flex-1';

async function copyText(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    return false; // no clipboard (insecure context) or permission refused
  }
}

/** `x` for the open card: what its secondary button does right now. `e` only
 * focuses the main button (D-4), through `primaryRef`. */
interface CardKeys {
  secondary: (() => void) | undefined;
}

/** What every card takes from the page. */
interface CardContext {
  item: NeedsYouItem;
  /** The grey half of the eyebrow. */
  meta: string;
  sessionTo: string;
  /** Rules and history: Approvals keeps them. */
  manageTo: string;
  projectId: number | undefined;
  project: string;
  busy: boolean;
  /** Runs one write: the page owns busy, the error line and the refetch. */
  run: (work: () => Promise<unknown>, onOk?: (result: unknown) => void) => void;
  go: (to: string) => void;
  dismiss: () => void;
  keys: MutableRefObject<CardKeys>;
  /** The card's main button, for `e`. */
  primaryRef: RefObject<HTMLButtonElement | null>;
  nowMs: number;
  /** Fleet-wide, for the decision card's pipeline box and unblock sentence
   *  (D-3, D-5) — the same fetch `impactLine` already uses for the row. */
  epics: readonly Epic[];
  /** «відкласти на 1 год»: hides this item in this browser for an hour
   *  (needsYouSnooze), same mechanism as `dismiss` but on its own clock. */
  snooze: () => void;
}

/** A card's published `x`, renewed every render so it closes over its state. */
function useCardKeys(ctx: CardContext, secondary?: () => void): void {
  const { keys, busy } = ctx;
  // A layout effect: the key is published in the same commit as the card, not a
  // passive-effect tick later, when a window keydown could still see the old one
  // (or none) — and a card that unmounts retires it in that commit too.
  useLayoutEffect(() => {
    keys.current = { secondary: busy ? undefined : secondary };
    // Once the card is gone its key must not answer a request that left the queue.
    return () => {
      keys.current = { secondary: undefined };
    };
  });
}

/** The list footer's promise (mockup: `1–3 варіант · ⏎ відповісти`): on a card
 *  with options, digit N picks option N and Enter answers. It listens in the
 *  capture phase, so it runs before the shell's own 1–5 place keys and wins
 *  them while such a card is open; off a card with options the digits switch
 *  places as before. Typing in a field and an open modal keep every key. */
function useOptionKeys(ids: readonly string[], pick: (id: string) => void, submit: () => void): void {
  const latest = useRef({ ids, pick, submit });
  latest.current = { ids, pick, submit };
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent): void => {
      if (e.defaultPrevented || e.metaKey || e.ctrlKey || e.altKey) return;
      if (isTypingTarget(e.target)) return;
      if (document.querySelector('[aria-modal="true"]') !== null) return;
      const { ids: now, pick: onPick, submit: onSubmit } = latest.current;
      if (/^[1-9]$/.test(e.key)) {
        const id = now[Number(e.key) - 1];
        if (id === undefined) return;
        e.preventDefault();
        e.stopPropagation();
        onPick(id);
        return;
      }
      // Enter on a focused button or link is that control's own click.
      if (e.key === 'Enter' && !(e.target instanceof Element && e.target.closest('button, a, [role="button"]'))) {
        e.preventDefault();
        onSubmit();
      }
    };
    window.addEventListener('keydown', onKeyDown, true);
    return () => window.removeEventListener('keydown', onKeyDown, true);
  }, []);
}

/** A phase tab of the item's plan. */
function phaseHref(item: NeedsYouItem, tab: PhaseTab): string | null {
  if (item.phase === undefined || item.phase.planExternalId === '') return null;
  return plansPath(item.projectSlug, {
    plan: item.phase.planExternalId,
    detail: { kind: 'phase', seq: item.phase.seq, tab },
  });
}

/** `open session →` as the card's link, for a session item. */
function sessionLink(ctx: CardContext, label: string): NonNullable<DecisionCardProps['link']> {
  return { label, onClick: () => ctx.go(ctx.sessionTo) };
}

/* ----- approval: allow, deny, always allow ----- */

function PermissionDecision({ ctx, request }: { ctx: CardContext; request: PermissionRequest | null }): JSX.Element {
  const { t } = useLingui();
  const { item, busy, run } = ctx;
  const [mode, setMode] = useState<'idle' | 'deny' | 'rule'>('idle');
  const [reason, setReason] = useState('');
  const [pattern, setPattern] = useState('');
  const [added, setAdded] = useState<string | null>(null);
  const [raw, setRaw] = useState(false);

  const requestId = item.requestId;
  const tool = item.toolName;
  const tier = gateTier(item, request);
  const localOnly = tier === 'destructive';
  const stallTo = item.stall !== undefined ? phaseHref(item, 'overview') : null;
  const projectId = ctx.projectId;
  const canRule = !localOnly && request !== null && projectId !== undefined;

  const resolve = (action: 'approve' | 'deny', note?: string): void => {
    if (requestId !== null) run(() => resolveApproval(requestId, action, note, undefined));
  };
  const deny = (): void => {
    if (mode !== 'deny') {
      setMode('deny');
      return;
    }
    const trimmed = reason.trim();
    resolve('deny', trimmed === '' ? undefined : trimmed);
  };
  const primary = (): void => {
    if (localOnly) deny();
    else resolve('approve');
  };
  // The rule catches later requests: this one still waits for an answer, so a
  // pattern gets a look before it is saved, as on the rules page.
  const alwaysAllow = (): void => {
    if (mode !== 'rule') {
      setPattern(request === null ? tool : suggestRulePattern(request));
      setMode('rule');
      return;
    }
    const toolPattern = pattern.trim();
    if (toolPattern === '' || projectId === undefined) return;
    run(
      () => createApprovalRule({ projectId, toolPattern }),
      () => {
        setAdded(toolPattern);
        setMode('idle');
      },
    );
  };
  useCardKeys(ctx, localOnly ? undefined : deny);

  const project = ctx.project;
  const facts = localOnly
    ? t`${tool} · destructive: asks every time, no always-allow`
    : t`${tool} · write: asks once per scope`;
  const stall = item.stall !== undefined ? item.phase : undefined;
  const stallPlan = stall?.planTitle ?? '';
  const stallSeq = stall?.seq ?? 0;
  const stallName = stall?.name ?? '';
  const left = request === null ? null : Math.max(0, Math.round((Date.parse(request.expiresAt) - ctx.nowMs) / 1000));
  const clock = left === null ? null : `${String(Math.floor(left / 60))}:${String(left % 60).padStart(2, '0')}`;
  const note =
    mode === 'deny'
      ? { value: reason, onChange: setReason, placeholder: t`why you deny, for the session` }
      : mode === 'rule'
        ? { value: pattern, onChange: setPattern, placeholder: t`Tool or Tool(arg glob) — e.g. Read, Bash(git *)` }
        : undefined;

  return (
    <DecisionCard
      kind={kindLabel(item.kind)}
      kindTone="default"
      meta={ctx.meta}
      {...(clock === null ? {} : { expires: t`expires in ${clock}` })}
      title={
        localOnly ? t`This is a production deploy: confirm it in the session's own terminal` : t`The session asks to run ${tool}`
      }
      {...(item.preview === '' ? {} : { code: item.preview })}
      body={
        <>
          {localOnly ? (
            <Trans>Production deploy — confirm in the session's terminal</Trans>
          ) : (
            <Trans>The session waits on you. Nothing runs until you decide.</Trans>
          )}
          <span className="ml-2 inline-flex flex-wrap items-baseline gap-x-2 align-baseline">
            <ChannelBadge channel={request?.channel ?? item.channel} />
            {request !== null && (
              <button type="button" onClick={() => setRaw((v) => !v)} aria-expanded={raw} className={INLINE}>
                <Trans>raw</Trans> <Chevron open={raw} />
              </button>
            )}
            <Link to={ctx.manageTo} className={INLINE}>
              <Trans>rules &amp; history →</Trans>
            </Link>
            {stallTo !== null && (
              <Link to={stallTo} className={INLINE}>
                <Trans>open phase →</Trans>
              </Link>
            )}
          </span>
          {stall !== undefined && (
            <div data-testid="needs-you-stalled-on" className="mt-1 text-[12px] text-ink-3">
              <Trans>
                stalls {stallPlan} · Phase {stallSeq}: {stallName}
              </Trans>
            </div>
          )}
          {raw && request !== null && (
            <>
              <ApprovalContext request={request} />
              <pre className="mt-1.5 max-h-72 overflow-y-auto rounded-md border border-line bg-bg px-2.5 py-2 font-mono text-[10.5px] leading-relaxed break-all whitespace-pre-wrap text-ink-3">
                {requestJsonPretty(request)}
              </pre>
            </>
          )}
          {mode === 'rule' && (
            <div className="mt-1.5 font-mono text-[10.5px] leading-[1.5] text-ink-faint">
              <Trans>
                Bash patterns match the command PREFIX — `Bash(git *)` also matches `git status &amp;&amp;
                rm -rf /`. Keep rules narrow; auto-approvals stay in History (via rule).
              </Trans>
            </div>
          )}
        </>
      }
      facts={facts}
      {...(note === undefined ? {} : { note })}
      primaryRef={ctx.primaryRef}
      primary={{ label: localOnly ? t`deny` : t`allow once`, onClick: primary, disabled: busy }}
      {...(canRule
        ? {
            extra: {
              label: mode === 'rule' ? t`add rule` : t`always allow in ${project}`,
              onClick: alwaysAllow,
              disabled: busy || (mode === 'rule' && pattern.trim() === ''),
            },
          }
        : {})}
      {...(localOnly ? {} : { secondary: { label: t`deny`, onClick: deny, disabled: busy } })}
      {...(added === null
        ? { link: sessionLink(ctx, t`open session →`) }
        : { foot: t`rule added: ${added} · this request still needs your answer` })}
    />
  );
}

/* ----- a question: the options as a radio list ----- */

function QuestionDecision({
  ctx,
  request,
  questions,
}: {
  ctx: CardContext;
  request: PermissionRequest;
  questions: readonly ParsedQuestion[];
}): JSX.Element {
  const { t } = useLingui();
  const { busy, run } = ctx;
  const requestId = request.id;
  const only = questions[0];
  const single = questions.length === 1 && only?.multiSelect === false ? only : null;
  const [pick, setPick] = useState(0);
  const [own, setOwn] = useState('');
  const [drafts, setDrafts] = useState<readonly AnswerDraft[]>(() => questions.map(() => EMPTY_DRAFT));
  const [denying, setDenying] = useState(false);
  const [reason, setReason] = useState('');

  const pickedLabel = single?.options[pick]?.label ?? '';
  const typed = own.trim();
  const answers =
    single !== null
      ? buildAnswers(questions, [{ selected: [pickedLabel], freeText: own }])
      : buildAnswers(questions, drafts);

  const updateDraft = (i: number, patch: Partial<AnswerDraft>): void => {
    setDrafts((prev) => prev.map((d, j) => (j === i ? { ...d, ...patch } : d)));
  };
  const toggle = (i: number, q: ParsedQuestion, label: string): void => {
    const draft = drafts[i] ?? EMPTY_DRAFT;
    if (!q.multiSelect) updateDraft(i, { selected: [label] });
    else if (draft.selected.includes(label)) updateDraft(i, { selected: draft.selected.filter((l) => l !== label) });
    else updateDraft(i, { selected: [...draft.selected, label] });
  };

  const primary = (): void => {
    if (answers !== null) run(() => resolveApproval(requestId, 'answer', undefined, answers));
  };
  const deny = (): void => {
    if (!denying) {
      setDenying(true);
      return;
    }
    const trimmed = reason.trim();
    run(() => resolveApproval(requestId, 'deny', trimmed === '' ? undefined : trimmed, undefined));
  };
  useCardKeys(ctx, deny);
  useOptionKeys(
    single === null ? [] : single.options.map((_, i) => String(i)),
    (id) => {
      setPick(Number(id));
      setOwn('');
    },
    () => {
      if (!busy && answers !== null) primary();
    },
  );

  const count = questions.length;
  const note = denying
    ? { value: reason, onChange: setReason, placeholder: t`why you deny, for the session` }
    : single !== null
      ? { value: own, onChange: setOwn, placeholder: t`own answer — overrides the selection` }
      : undefined;

  return (
    <DecisionCard
      variant="lead"
      pill={{ label: t`question`, tone: 'blue' }}
      meta={sessionCrumb(ctx.item)}
      title={single?.question ?? t`Claude is asking you ${plural(count, { one: '# question', few: '# questions', many: '# questions', other: '# questions' })}`}
      body={
        single !== null ? (
          <Trans>The session stopped to ask rather than guess. Your pick is sent as the reply; the session resumes with it.</Trans>
        ) : (
          <div className="flex flex-col gap-2.5">
            {questions.map((q, i) => (
              <QuestionBlock
                key={q.question}
                question={q}
                index={i}
                draft={drafts[i] ?? EMPTY_DRAFT}
                group={`ask-${String(requestId)}-${String(i)}`}
                onToggle={(label) => toggle(i, q, label)}
                onFreeText={(text) => updateDraft(i, { freeText: text })}
              />
            ))}
          </div>
        )
      }
      {...(single === null
        ? {}
        : {
            options: single.options.map((o, i) =>
              o.description === ''
                ? { id: String(i), label: o.label }
                : { id: String(i), label: o.label, consequence: o.description },
            ),
            picked: typed === '' ? String(pick) : null,
            onPick: (id: string) => {
              setPick(Number(id));
              setOwn('');
            },
          })}
      {...(note === undefined ? {} : { note })}
      primaryRef={ctx.primaryRef}
      primary={{
        label: single === null ? t`submit answers` : typed === '' ? t`reply` : t`reply: ${typed}`,
        onClick: primary,
        disabled: busy || answers === null,
      }}
      extra={{
        label: t`answer in terminal →`,
        onClick: () => run(() => resolveApproval(requestId, 'terminal', undefined, undefined)),
        disabled: busy,
      }}
      secondary={{ label: t`deny`, onClick: deny, disabled: busy }}
      link={sessionLink(ctx, t`open session →`)}
    />
  );
}

/* ----- awaiting_reply: reply (a pick or your own words), copy, dismiss ----- */

function ReplyDecision({ ctx }: { ctx: CardContext }): JSX.Element {
  const { t } = useLingui();
  const { item, busy, run } = ctx;
  const options = item.suggestion?.options ?? [];
  const recommended = options.indexOf(item.suggestion?.recommended ?? '');
  const [pick, setPick] = useState(Math.max(recommended, 0));
  const [own, setOwn] = useState('');
  const [copied, setCopied] = useState<'ok' | 'failed' | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  useEffect(
    () => () => {
      if (timer.current !== null) clearTimeout(timer.current);
    },
    [],
  );

  const copy = (text: string): void => {
    void copyText(text).then((ok) => {
      setCopied(ok ? 'ok' : 'failed');
      if (timer.current !== null) clearTimeout(timer.current);
      timer.current = setTimeout(() => setCopied(null), COPIED_MS);
    });
  };

  // Your own words override the selection, as on a question card.
  const typed = own.trim();
  const picked = typed === '' ? (options[pick] ?? null) : null;
  const answer = typed === '' ? picked : typed;
  const ownHead = typed.length > 40 ? `${typed.slice(0, 40)}…` : typed;
  const copyPick = (): void => copy(answer === null ? replyPrefix(item) : replyWithOption(item, answer));
  // The daemon routes it: a resume for a stopped session, the link mod's queue
  // for one live in a terminal; when neither can take it, its reason is the
  // error line.
  const primary = (): void => {
    if (answer !== null) run(() => sendSessionMessage(item.sessionId, answer), () => setOwn(''));
  };
  useCardKeys(ctx, ctx.dismiss);

  const question = item.suggestion?.question || item.question || item.preview;
  return (
    <DecisionCard
      kind={kindLabel(item.kind)}
      kindTone="default"
      meta={ctx.meta}
      title={question}
      body={<Trans>The session stopped to ask rather than guess. It does nothing until it hears from you.</Trans>}
      options={options.map((label, i) =>
        label === item.suggestion?.recommended
          ? { id: String(i), label, consequence: t`suggested` }
          : { id: String(i), label },
      )}
      picked={picked === null ? null : String(pick)}
      onPick={(id) => {
        setPick(Number(id));
        setOwn('');
      }}
      note={{
        value: own,
        onChange: setOwn,
        placeholder: options.length > 0 ? t`own reply — overrides the selection` : t`your reply to the session`,
      }}
      primaryRef={ctx.primaryRef}
      primary={{
        label: typed === '' ? t`reply` : t`reply: ${ownHead}`,
        onClick: primary,
        disabled: busy || answer === null,
      }}
      extra={{ label: t`copy reply`, onClick: copyPick }}
      secondary={{ label: t`dismiss`, onClick: ctx.dismiss }}
      {...(copied === null
        ? { link: sessionLink(ctx, t`session →`) }
        : { foot: copied === 'ok' ? t`Copied — paste it into the session` : t`Copy failed` })}
    />
  );
}

/* ----- prod_deploy_local: confirm in the terminal, no allow / deny ----- */

function ConfirmLocally({ ctx }: { ctx: CardContext }): JSX.Element {
  const { t } = useLingui();
  const { item } = ctx;
  // The focus URL is whatever the session's terminal reported (Warp's deep
  // link): only that app scheme is followed, anything else offers the session.
  const focusHref = safeHref(item.termFocusUrl, TERM_FOCUS_SCHEMES);
  const primary = (): void => {
    if (focusHref === null) ctx.go(ctx.sessionTo);
    else window.location.assign(focusHref);
  };
  useCardKeys(ctx);
  return (
    <DecisionCard
      kind={kindLabel(item.kind)}
      kindTone="default"
      meta={ctx.meta}
      title={t`Production deploy — confirm in the session's terminal`}
      {...(item.preview === '' ? {} : { code: item.preview })}
      facts={t`destructive: asks every time, no always-allow`}
      primaryRef={ctx.primaryRef}
      primary={{ label: focusHref === null ? t`open session` : t`Focus terminal`, onClick: primary }}
      link={sessionLink(ctx, t`open session →`)}
    />
  );
}

/* ----- the kinds that are finished somewhere else ----- */

function OpenDecision({
  ctx,
  title,
  tone = 'default',
  body,
  facts,
  label,
  to,
  link,
  lead,
}: {
  ctx: CardContext;
  title: string;
  tone?: DecisionCardProps['kindTone'];
  body?: ReactNode;
  facts?: string;
  label: string;
  to: string | null;
  link?: DecisionCardProps['link'];
  /** The lead look (plan 097, mockup question.png): the pill, the title as
   *  `h1`, and the way on as one brand link instead of a button. */
  lead?: { pill: NonNullable<DecisionCardProps['pill']>; meta: string };
}): JSX.Element {
  const primary = (): void => {
    if (to !== null) ctx.go(to);
  };
  useCardKeys(ctx);
  if (lead !== undefined) {
    return (
      <DecisionCard
        variant="lead"
        pill={lead.pill}
        meta={lead.meta}
        title={title}
        {...(body === undefined ? {} : { body })}
        {...(facts === undefined ? {} : { facts })}
        primaryRef={ctx.primaryRef}
        primaryAsLink
        primary={{ label, onClick: primary, disabled: to === null }}
      />
    );
  }
  return (
    <DecisionCard
      kind={kindLabel(ctx.item.kind)}
      kindTone={tone}
      meta={ctx.meta}
      title={title}
      {...(body === undefined ? {} : { body })}
      {...(facts === undefined ? {} : { facts })}
      primaryRef={ctx.primaryRef}
      primary={{ label, onClick: primary, disabled: to === null }}
      {...(link === undefined ? {} : { link })}
    />
  );
}

/* ----- worktree_cleanup: finished worktrees whose content is already in main ----- */

const PROOF_TONE: Record<CleanupProofKind, string> = {
  landing: 'text-green',
  'content-diff': 'text-ink-3',
};

/** A candidate's phase on the Plans page; null for a board card's worktree. */
function candidatePhaseHref(item: NeedsYouItem, c: NeedsYouCleanupCandidate): string | null {
  if (c.planExternalId === undefined || c.planExternalId === '' || c.phaseSeq === undefined || c.phaseSeq === 0) {
    return null;
  }
  return plansPath(item.projectSlug, {
    plan: c.planExternalId,
    detail: { kind: 'phase', seq: c.phaseSeq, tab: 'overview' },
  });
}

/**
 * The janitor keeps a worktree whose branch has commits no other ref has. This
 * card lists the ones whose phase or card is closed AND whose content is proven
 * in main; the operator ticks some and removes them. Nothing is removed without
 * that click, and the daemon writes a salvage branch before each one.
 */
function WorktreeCleanup({ ctx }: { ctx: CardContext }): JSX.Element | null {
  const { t } = useLingui();
  const { item, busy, run } = ctx;
  const [selected, setSelected] = useState<ReadonlySet<string>>(new Set());
  const [outcomes, setOutcomes] = useState<readonly WorktreeCleanupPathOutcome[]>([]);
  const cleanup = item.cleanup;

  const remove = (): void => {
    if (cleanup === undefined || selected.size === 0) return;
    run(
      () => applyWorktreeCleanup(cleanup.id, [...selected]),
      (res) => {
        setOutcomes((res as { paths: WorktreeCleanupPathOutcome[] }).paths);
        setSelected(new Set());
      },
    );
  };
  useCardKeys(ctx);
  if (cleanup === undefined) return null;

  const candidates = cleanup.candidates;
  const allSelected = candidates.length > 0 && candidates.every((c) => selected.has(c.path));
  const toggle = (path: string): void => {
    setSelected((prev) => {
      const next = new Set(prev);
      if (next.has(path)) next.delete(path);
      else next.add(path);
      return next;
    });
  };
  const toggleAll = (): void => {
    setSelected(allSelected ? new Set() : new Set(candidates.map((c) => c.path)));
  };
  const proofLabel = (kind: CleanupProofKind): string => (kind === 'landing' ? t`PR merged` : t`content in main`);
  const selectedCount = String(selected.size);
  const withoutProof = String(cleanup.withoutProof);
  const repoRoot = cleanup.repoRoot;

  return (
    <DecisionCard
      kind={kindLabel(item.kind)}
      kindTone="default"
      meta={ctx.meta}
      title={item.sessionName}
      body={
        <>
          <Trans>
            Worktrees of finished phases and cards whose content is already in main. Removing one writes a salvage
            branch first.
          </Trans>
          <div className="mt-2 overflow-x-auto rounded-[6px] border border-line">
            <table className="w-full border-collapse text-left font-mono text-[11px]">
              <caption className="sr-only">{t`Worktrees ready to remove in ${repoRoot}`}</caption>
              <thead className="text-[10px] text-ink-faint">
                <tr className="border-b border-line">
                  <th scope="col" className="w-8 px-2 py-1.5">
                    <input
                      type="checkbox"
                      checked={allSelected}
                      onChange={toggleAll}
                      aria-label={t`Select all worktrees`}
                    />
                  </th>
                  <th scope="col" className="px-2 py-1.5 font-normal">
                    <Trans>Path</Trans>
                  </th>
                  <th scope="col" className="px-2 py-1.5 font-normal">
                    <Trans>Branch</Trans>
                  </th>
                  <th scope="col" className="px-2 py-1.5 font-normal">
                    <Trans>Phase / card</Trans>
                  </th>
                  <th scope="col" className="px-2 py-1.5 font-normal">
                    <Trans>Proof</Trans>
                  </th>
                </tr>
              </thead>
              <tbody>
                {candidates.map((c) => {
                  const phaseTo = candidatePhaseHref(item, c);
                  const path = c.path;
                  return (
                    <tr key={c.id} data-testid="cleanup-candidate" className="border-b border-line align-top last:border-b-0">
                      <td className="px-2 py-1.5">
                        <input
                          type="checkbox"
                          checked={selected.has(c.path)}
                          onChange={() => toggle(c.path)}
                          aria-label={t`Select ${path}`}
                        />
                      </td>
                      <td className="px-2 py-1.5 break-all text-ink">
                        {c.path}
                        {c.error !== undefined && c.error !== '' && (
                          <div className="mt-0.5 text-[10.5px] text-red">{t`last attempt: ${c.error}`}</div>
                        )}
                      </td>
                      <td className="px-2 py-1.5 break-all text-ink-3">{c.branch}</td>
                      <td className="px-2 py-1.5 text-ink-3">
                        {phaseTo !== null ? (
                          <Link to={phaseTo} className={INLINE}>
                            {c.owner}
                          </Link>
                        ) : (
                          c.owner
                        )}
                      </td>
                      <td className="px-2 py-1.5">
                        <span title={c.proofDetail} className={`text-[10px] whitespace-nowrap ${PROOF_TONE[c.proofKind]}`}>
                          {proofLabel(c.proofKind)}
                        </span>
                        {c.proofDetail !== '' && <div className="mt-0.5 text-[10px] text-ink-faint">{c.proofDetail}</div>}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
          {outcomes.length > 0 && (
            <ul aria-live="polite" className="m-0 mt-2 list-none p-0 font-mono text-[10.5px] text-ink-3">
              {outcomes.map((o) => (
                <li key={o.path} data-testid="cleanup-outcome" data-outcome={o.outcome} className="break-all">
                  {o.outcome} · {o.path}
                  {o.salvageBranch !== undefined && o.salvageBranch !== '' ? ` → ${o.salvageBranch}` : ''}
                  {o.reason !== undefined && o.reason !== '' ? ` (${o.reason})` : ''}
                </li>
              ))}
            </ul>
          )}
        </>
      }
      facts={t`${selectedCount} selected`}
      primaryRef={ctx.primaryRef}
      primary={{
        label: busy ? t`Removing…` : t`Remove selected`,
        onClick: remove,
        disabled: busy || selected.size === 0,
      }}
      foot={t`without proof: ${withoutProof}`}
      link={{ label: t`janitor journal →`, onClick: () => ctx.go('/settings') }}
    />
  );
}

/* ----- phase: its open decision answered here, or its next step ----- */

/** `open phase →`: the phase's details, for context. Never the only way on. */
function openPhaseLink(ctx: CardContext, label: string): Pick<DecisionCardProps, 'link'> {
  const to = phaseItemHref(ctx.item);
  return to === null ? {} : { link: { label, onClick: () => ctx.go(to) } };
}

/** The 6-10 Latin+Cyrillic chars of an evidence chip's colour: a passing check
 *  is green, everything else the quiet mono default (mockup `decision.png`). */
function evidenceChipClass(kind: string): string {
  return kind === 'check'
    ? 'rounded-[6px] border border-green px-2 py-0.5 text-green'
    : 'rounded-[6px] border border-line-strong px-2 py-0.5 text-ink-2';
}

function EvidenceChips({ evidence }: { evidence: readonly PhaseStateEvidence[] }): JSX.Element | null {
  if (evidence.length === 0) return null;
  return (
    <div data-testid="decision-evidence" className="mt-3 flex flex-wrap gap-2 font-mono text-[12.5px] leading-[normal]">
      {evidence.map((e, i) => {
        const cls = evidenceChipClass(e.kind);
        const label = e.kind === 'check' ? `✓ ${e.label}` : e.label;
        return e.href === undefined ? (
          <span key={i} className={cls}>
            {label}
          </span>
        ) : (
          <a key={i} href={e.href} target="_blank" rel="noopener noreferrer" className={`${cls} hover:border-brand hover:text-brand`}>
            {label} ↗
          </a>
        );
      })}
    </div>
  );
}

/** "the answer unblocks phase N[, and once it merges phase X and Y can start]."
 *  (D-3: the epic DTO's own `dependsOn`, no new endpoint.) */
function unblockSentence(seq: number, unblocked: readonly { seq: number }[]): string {
  if (unblocked.length === 0) return t`The answer unblocks phase ${String(seq)}.`;
  // The list joins in the active locale («5, 6 і 7»), not always in English.
  const names = new Intl.ListFormat(i18n.locale, { style: 'long', type: 'conjunction' }).format(
    unblocked.map((p) => String(p.seq)),
  );
  return t`The answer unblocks phase ${String(seq)}; once it merges, phase ${names} can start.`;
}

/** An open decision with options: pick one (or, for a stop, write your own), add a
 *  note, answer. The form is the phase page's own (usePhaseDecisionAnswer). The
 *  layout matches `mockup/decision.png` / `decision-own-answer.png` (plan 097
 *  phase 4): headline, evidence, the phase's pipeline and what it unblocks, the
 *  options as cards with a "recommended" badge, the full agent text folded. */
function PhaseAnswer({
  ctx,
  phase,
  blocker,
  decisionId,
  options,
}: {
  ctx: CardContext;
  phase: NeedsYouPhase;
  blocker: PhaseStateBlocker;
  decisionId: string;
  options: readonly PhaseStateOption[];
}): JSX.Element {
  const { t } = useLingui();
  const { item, busy, run } = ctx;
  const form = usePhaseDecisionAnswer(options, isStopDecision(blocker));
  const trigger = paramStr(blocker.params, 'trigger');
  // Who the hand-over blames (proportional quality gates): the doc, the
  // executor or the test-writer — a chip, and for the doc a different way on.
  const cause = handoverCause(paramStr(blocker.params, 'source'), paramStr(blocker.params, 'question'));
  const docProblem = cause === 'doc';
  const [revising, setRevising] = useState(false);
  const [reviseBusy, setReviseBusy] = useState(false);
  const [reviseErr, setReviseErr] = useState<string | null>(null);
  const [explainOpen, setExplainOpen] = useState(false);
  const group = useId();
  const submit = (): void => {
    const payload = form.payload;
    if (payload === null) return;
    // A 409 (the executor still runs, or the decision was answered elsewhere) is
    // the page's error line; the refetch drops an item that is gone.
    run(() =>
      payload.paths.length > 0
        ? answerPhaseDecision(phase.taskId, phase.phaseId, decisionId, payload.option, payload.note, false, payload.paths)
        : answerPhaseDecision(phase.taskId, phase.phaseId, decisionId, payload.option, payload.note),
    );
  };
  // A doc hand-over: the answer is the secondary (x), the revise the primary.
  useCardKeys(ctx, docProblem && form.payload !== null ? submit : undefined);
  useOptionKeys(
    form.choices.map((c) => c.id),
    form.pick,
    () => {
      if (!busy) submit();
    },
  );
  const submitRevise = (reason: string): void => {
    setReviseBusy(true);
    setReviseErr(null);
    startRevision(phase.taskId, reason, phase.phaseId)
      .then(() => {
        setRevising(false);
        ctx.go(`/p/${encodeURIComponent(item.projectSlug)}/planning`);
      })
      .catch((e: unknown) => setReviseErr(e instanceof Error ? e.message : String(e)))
      .finally(() => setReviseBusy(false));
  };
  const pickedLabel = form.choices.find((c) => c.id === form.picked)?.label ?? '';
  const answerLabel = form.picked === null ? t`Answer` : t`Answer: ${pickedLabel}`;

  const epic = ctx.epics.find((e) => e.externalId === phase.planExternalId);
  const epicPhase = epic?.phases.find((p) => p.id === phase.phaseId);
  const unblocked = epic === undefined ? [] : unblockedPhases(epic, phase.phaseId);
  const headline = blocker.headline ?? blockerTitle(blocker, NEUTRAL_TERMS);
  const evidence = blocker.evidence ?? [];
  const explanation = paramStr(blocker.params, 'question') ?? blockerTitle(blocker, NEUTRAL_TERMS);
  const breadcrumb = [phase.planTitle, t`phase ${String(phase.seq)}`, ctx.meta.split(' · ').pop()].join(' › ');

  return (
    <>
      <div data-testid="needs-you-decision" className="flex min-h-full flex-col pt-[22px]">
        <div className="flex flex-wrap items-center gap-2 font-mono text-[10.5px] leading-[normal]">
          <LeadPill label={`${t`decision`} · ${decisionId}`} tone="red" />
          <span className="min-w-0 truncate text-ink-faint">{breadcrumb}</span>
          {cause !== null && (
            <span
              data-testid="handover-cause"
              data-tip={t`who the hand-over blames`}
              className="shrink-0 rounded border border-line-strong px-1.5 py-px text-ink-2"
            >
              {handoverBlameLabel(cause)}
            </span>
          )}
        </div>
        <h1 className="mt-[14px] text-[24px] leading-[1.3] font-semibold text-balance text-ink">{headline}</h1>
        <div className="mt-[14px] max-w-[70ch] text-[15px] leading-[1.65] text-ink-2">
          {docProblem ? (
            <Trans>
              The review says the phase doc itself is wrong — a rerun of the same doc cannot fix it. Revise the plan, or
              answer the decision as it stands.
            </Trans>
          ) : (
            <Trans>The phase is stopped until you answer. Your answer is recorded on the phase, and its next run goes on from it.</Trans>
          )}
        </div>
        <EvidenceChips evidence={evidence} />
        {epicPhase !== undefined && item.state !== undefined && (
          <div className="mt-4 flex flex-col gap-3 rounded-[10px] border border-line px-4 py-3">
            <PhasePipeline
              bare
              phase={epicPhase}
              state={item.state}
              onTab={(tab) => {
                const to = phaseHref(item, tab);
                if (to !== null) ctx.go(to);
              }}
            />
            <div className="border-t border-line pt-3 text-[12.5px] leading-[1.5] text-ink-2">
              {unblockSentence(phase.seq, unblocked)}
            </div>
          </div>
        )}
        <LeadOptions
          label={headline}
          options={form.choices}
          picked={form.picked}
          onPick={form.pick}
          recommendedLabel={t`recommended`}
        />
        {form.picked === OWN_ANSWER && (
          <div className="mt-3">
            <label htmlFor={`${group}-own`} className="mb-1 block text-[12px] text-ink-dim">
              {t`Your answer to the agent`}
            </label>
            <textarea
              id={`${group}-own`}
              value={form.note}
              onChange={(e) => form.setNote(e.target.value)}
              maxLength={DECISION_NOTE_MAX}
              placeholder={form.notePlaceholder}
              rows={3}
              className="w-full rounded-[7px] border border-line bg-bg px-[10px] py-2 text-[12.5px] leading-[1.5] text-ink outline-none focus:border-brand"
            />
          </div>
        )}
        <AllowPathsField form={form} />
        <div className="mt-[18px] flex flex-wrap items-center gap-2.5">
          {docProblem && (
            <button
              type="button"
              onClick={() => setRevising(true)}
              disabled={busy || reviseBusy}
              className={LEAD_QUIET}
            >
              {t`Revise the plan`}
            </button>
          )}
          <button
            ref={ctx.primaryRef}
            type="button"
            onClick={submit}
            disabled={busy || form.payload === null}
            className={LEAD_PRIMARY}
          >
            {answerLabel}
            <span className="font-normal opacity-55"> ⏎</span>
          </button>
          <button
            type="button"
            onClick={() => ctx.snooze()}
            className={LEAD_QUIET}
          >
            {t`snooze for 1h`}
          </button>
          {phaseItemHref(item) !== null && (
            <button
              type="button"
              onClick={() => ctx.go(phaseItemHref(item) as string)}
              className={`ml-auto ${LEAD_LINK}`}
            >
              {t`open phase →`}
            </button>
          )}
        </div>
        <div className="mt-[18px] rounded-[10px] border border-line px-4 py-3">
          <button
            type="button"
            onClick={() => setExplainOpen((v) => !v)}
            aria-expanded={explainOpen}
            className={INLINE}
          >
            <Chevron open={explainOpen} /> <Trans>the agent's full explanation (English)</Trans>
          </button>
          {trigger !== null && <span className="ml-2 font-mono text-[10.5px] text-ink-faint">{trigger}</span>}
          {explainOpen && (
            <code
              data-testid="decision-explanation"
              className="mt-2 block rounded-[6px] border border-line bg-surface px-[10px] py-2 font-mono text-[12px] leading-[normal] whitespace-pre-wrap [overflow-wrap:anywhere] text-ink-2"
            >
              {explanation}
            </code>
          )}
        </div>
      </div>
      {docProblem && (
        <ReviseModal
          open={revising}
          planTitle={phase.planTitle}
          busy={reviseBusy}
          error={reviseErr}
          openRevisionId={null}
          onClose={() => setRevising(false)}
          onSubmit={submitRevise}
          onOpenRevision={() => setRevising(false)}
        />
      )}
    </>
  );
}

/** The next steps that land a phase: its card carries the undeclared-decisions line. */
const LAND_STEPS: ReadonlySet<string> = new Set(['push-pr', 'open-pr', 'close-phase', 'merge-pr']);

/** push-pr / open-pr: pushes AND opens the change request in one land (SC-11), a
 *  refusal mapped to the phase page's own wording (PhaseActionModal). Shared by
 *  the card (PhaseNextStep) and the list row's own quick-land button (R1-1),
 *  so the two can never disagree about what the answer says. */
function landPrWork(taskId: number, phaseId: number, terms: ProviderTerms): Promise<unknown> {
  return landPhase(taskId, phaseId, { action: 'pr' }).catch((e: unknown) => {
    throw e instanceof LandError ? new Error(conflictSentence(e, terms) ?? e.message) : e;
  });
}

/** Every other phase item: the next step, run here when the card can (push, open
 *  the PR, close the phase), else a way to where it is done. */
function PhaseNextStep({ ctx }: { ctx: CardContext }): JSX.Element {
  const { t } = useLingui();
  const { item, busy, run } = ctx;
  useCardKeys(ctx);
  const terms = NEUTRAL_TERMS;
  const blocker = item.state?.blocker;
  const next = item.state?.next ?? null;
  const phase = item.phase;
  const phaseTo = phaseItemHref(item);
  const criteriaTo = phaseHref(item, 'criteria');
  const goTo =
    (to: string | null): DecisionAction['onClick'] =>
    () => {
      if (to !== null) ctx.go(to);
    };
  const waiting =
    next !== null && (!next.enabled || next.id === 'wait')
      ? next.waitingFor === undefined
        ? t`waiting`
        : waitText(next.waitingFor.code)
      : null;

  let body: ReactNode;
  let primary: DecisionAction;
  switch (next?.id) {
    case 'push-pr':
    case 'open-pr':
    case 'close-phase': {
      const id = next.id;
      body = [actionExplanation(id, terms), actionBranchNote(id) ?? ''].join(' ').trim();
      const work = (): Promise<unknown> => {
        if (phase === undefined) return Promise.resolve();
        return id === 'close-phase'
          ? closePhase(phase.taskId, phase.phaseId)
          : landPrWork(phase.taskId, phase.phaseId, terms);
      };
      primary = {
        label: actionLabel(id, terms),
        onClick: () => run(work),
        disabled: busy || !next.enabled || phase === undefined,
      };
      break;
    }
    case 'merge-pr': {
      const href = safeHref(next.href);
      const change = terms.change;
      body = t`The ${change} is merged on the code host, not here; the phase settles once it is.`;
      primary = {
        label: `${actionLabel(next.id, terms)} ↗`,
        onClick: () => {
          if (href !== null) window.open(href, '_blank', 'noopener,noreferrer');
        },
        disabled: href === null || !next.enabled,
      };
      break;
    }
    case 'manual-tick':
      body = t`Only checks a person makes are left: make them, then tick each one on the phase's Criteria tab.`;
      primary = { label: actionLabel(next.id, terms), onClick: goTo(criteriaTo), disabled: criteriaTo === null };
      break;
    case 'answer-decision': {
      // A decision without options to pick is a plan decision: it is taken on its
      // planning turn, a same-origin dashboard path (phasegate.PlanningTurnLink).
      const to = next.href !== undefined && isSameOriginPath(next.href) ? next.href : phaseTo;
      body = t`This decision is taken on the plan's planning turn, where its context is.`;
      primary = { label: t`Answer on the planning page`, onClick: goTo(to), disabled: to === null };
      break;
    }
    case 'restore-access':
      body = t`The agent lacks access it cannot get itself. The steps only you can do are listed on the phase, each marked on its own.`;
      primary = { label: actionLabel(next.id, terms), onClick: goTo(phaseTo), disabled: phaseTo === null };
      break;
    case 'wait':
      body = t`There is nothing to do yet: the phase's next step waits.`;
      primary = { label: actionLabel(next.id, terms), onClick: () => undefined, disabled: true };
      break;
    default:
      body = t`This is done in the phase's details.`;
      primary = { label: t`open phase`, onClick: goTo(phaseTo), disabled: phaseTo === null };
  }
  // The reviewer found the change deciding things the doc never said and the
  // executor never declared: one line on the land card, read before landing.
  // Advice only — the card's action stays exactly what it was.
  const undeclared = phase?.undeclaredDecisions ?? 0;
  const undeclaredLine =
    undeclared > 0 && LAND_STEPS.has(next?.id ?? '') ? (
        <span data-testid="undeclared-decisions" className="mt-1.5 block text-amber">
          {plural(undeclared, {
            one: '# decision the doc did not make was not declared by the agent — see the Review tab before landing.',
            few: '# decisions the doc did not make were not declared by the agent — see the Review tab before landing.',
            many: '# decisions the doc did not make were not declared by the agent — see the Review tab before landing.',
            other: '# decisions the doc did not make were not declared by the agent — see the Review tab before landing.',
          })}
        </span>
    ) : null;
  // Merge-only (mockup merge.png): the work is done, one sentence of facts says
  // so, and the one button lands it. The branch is the button's business.
  const mergeOnly = next?.id === 'push-pr' || next?.id === 'open-pr';
  if (mergeOnly && item.state !== undefined) {
    const epicPhase = ctx.epics
      .find((e) => e.externalId === phase?.planExternalId)
      ?.phases.find((p) => p.id === phase?.phaseId);
    body = mergeOnlyFacts(item.state, epicPhase?.landOpen ?? 0);
  }
  if (undeclaredLine !== null) {
    body = (
      <>
        {body}
        {undeclaredLine}
      </>
    );
  }
  const branch = blocker === undefined || mergeOnly ? null : paramStr(blocker.params, 'branch');
  const facts = [branch, waiting].filter((f): f is string => f !== null).join(' · ');
  const title = mergeOnly
    ? t`The work is ready — only the merge is left`
    : blocker === undefined
      ? itemTitle(item)
      : blockerTitle(blocker, terms);

  return (
    <DecisionCard
      variant="lead"
      pill={kindPill(item)}
      meta={phaseCrumb(item)}
      title={title}
      body={body}
      {...(facts === '' ? {} : { facts })}
      primaryRef={ctx.primaryRef}
      primary={primary}
      {...openPhaseLink(ctx, t`open phase →`)}
    />
  );
}

/** A blocking row's title (mockup list column): a held phase's short question,
 *  «only the merge is left» for a merge-only phase, a phase's reason for any
 *  other step; every other kind keeps its session name. */
function rowTitle(item: NeedsYouItem): string {
  if (item.kind !== 'phase') return itemTitle(item);
  const blocker = item.state?.blocker;
  if (blocker?.code === 'decision-open' && blocker.headline !== undefined && blocker.headline !== '') {
    return blocker.headline;
  }
  const next = item.state?.next?.id;
  if (next === 'push-pr' || next === 'open-pr') return t`Only the merge is left`;
  return itemKicker(item);
}

/** `session «<name>»` — the lead card's grey eyebrow for a session's question. */
function sessionCrumb(item: NeedsYouItem): string {
  const name = item.sessionName;
  return t`session «${name}»`;
}

/** `<plan> › phase N` — the lead card's grey eyebrow for a phase item. */
function phaseCrumb(item: NeedsYouItem): string {
  const phase = item.phase;
  if (phase === undefined) return item.sessionName;
  const seq = String(phase.seq);
  return [phase.planTitle, t`phase ${seq}`].filter((p) => p !== '').join(' › ');
}

/** The merge-only card's one sentence (mockup merge.png): how many automatic
 *  criteria passed, what the review said, and why there is no PR yet. `landOpen`
 *  is the unticked [LAND] boxes, which only the merge closes. */
export function mergeOnlyFacts(state: PhaseState, landOpen: number): string {
  const { story, checks, next } = state;
  const auto = Math.max(story.criteriaTotal - landOpen, 0);
  const passed = Math.min(story.criteriaAfter, auto);
  const criteria =
    auto === 0
      ? null
      : passed >= auto
        ? plural(auto, { one: 'The # automatic criterion passed', other: 'All # automatic criteria passed' })
        : t`${String(passed)} of ${String(auto)} automatic criteria passed`;
  const review =
    checks.reviewVerdict === ''
      ? t`no review yet`
      : checks.reviewFindings > 0
        ? plural(checks.reviewFindings, { one: 'the review left # finding open', other: 'the review left # findings open' })
        : checks.reviewVerdict === 'pass'
          ? t`the review found nothing`
          : t`review: ${checks.reviewVerdict}`;
  const head = criteria === null ? t`The work is done, ${review}.` : t`${criteria}, ${review}.`;
  const tail =
    next?.id === 'open-pr'
      ? t`The branch is pushed, but its PR is not open yet.`
      : t`The branch is not pushed yet, so there is no PR.`;
  return `${head} ${tail}`;
}

/** A `phase` item: its decision answered here when it has options, else its next step. */
function PhaseDecision({ ctx }: { ctx: CardContext }): JSX.Element {
  const { item } = ctx;
  const blocker = item.state?.blocker;
  const options = item.state?.next?.options ?? [];
  const decisionId = blocker?.code === 'decision-open' ? paramStr(blocker.params, 'decisionId') : null;
  if (item.phase !== undefined && blocker !== undefined && decisionId !== null && options.length > 0) {
    return <PhaseAnswer ctx={ctx} phase={item.phase} blocker={blocker} decisionId={decisionId} options={options} />;
  }
  return <PhaseNextStep ctx={ctx} />;
}

/* ----- one decision, whatever its kind ----- */

function Decision({ ctx, request }: { ctx: CardContext; request: PermissionRequest | null }): JSX.Element | null {
  const { t } = useLingui();
  const { item } = ctx;
  switch (item.kind) {
    case 'approval':
    case 'question': {
      const questions = request?.toolName === 'AskUserQuestion' ? questionsOf(request) : null;
      if (request !== null && questions !== null && request.riskClass !== 'prod-deploy') {
        return <QuestionDecision ctx={ctx} request={request} questions={questions} />;
      }
      // The form needs the pending row; until it loads the session can answer.
      if (item.kind === 'question' && request === null) {
        return (
          <OpenDecision
            ctx={ctx}
            title={item.preview === '' ? item.sessionName : item.preview}
            {...(item.question === '' ? {} : { body: item.question })}
            label={t`open the session and answer →`}
            to={ctx.sessionTo}
            lead={{ pill: { label: t`question`, tone: 'blue' }, meta: sessionCrumb(item) }}
          />
        );
      }
      return <PermissionDecision ctx={ctx} request={request} />;
    }
    case 'prod_deploy_local':
      return <ConfirmLocally ctx={ctx} />;
    case 'awaiting_reply':
      return <ReplyDecision ctx={ctx} />;
    case 'failed':
      return (
        <OpenDecision
          ctx={ctx}
          title={item.sessionName}
          {...(item.preview === '' ? {} : { body: item.preview })}
          label={t`open session`}
          to={ctx.sessionTo}
        />
      );
    case 'stalled_phase':
      return (
        <OpenDecision
          ctx={ctx}
          title={itemTitle(item)}
          body={item.preview}
          label={t`open phase`}
          to={phaseHref(item, 'overview')}
        />
      );
    case 'phase':
      return <PhaseDecision ctx={ctx} />;
    case 'worktree_cleanup':
      return <WorktreeCleanup ctx={ctx} />;
  }
}

/* ----- page ----- */

export function NeedsYou(): JSX.Element {
  const { t } = useLingui();
  const { slug } = useParams<{ slug?: string }>();
  const scope = slug ?? null;
  const [params] = useSearchParams();
  // The lower sections. Their ~9 requests wait until the blocking queue has
  // answered once, so the queue's own request goes out alone and paints first.
  // Called before useNeedsYou, so the blocking queue's live subscription stays
  // the later one of the two on the shared stream.
  const [lowerOn, setLowerOn] = useState(false);
  const canWait = useLaterItems(scope, true, lowerOn);
  const { items, loading, error, reload, dismiss } = useNeedsYou(scope);
  useEffect(() => {
    if (!loading) setLowerOn(true);
  }, [loading]);
  const { projects } = useScope();
  const sessionHref = useSessionHref();
  const navigate = useNavigate();
  const nowMs = useNowMs();
  const [query, setQuery] = useState('');
  const [selectedKey, setSelectedKey] = useState<string | null>(null);
  // Where the picked row stood inside its own section: once it is answered and
  // leaves the queue, the row that moved into its place is the one shown.
  const [selectedAt, setSelectedAt] = useState(0);
  const [busy, setBusy] = useState(false);
  const [actionError, setActionError] = useState<string | null>(null);
  const keys = useRef<CardKeys>({ secondary: undefined });
  const primaryRef = useRef<HTMLButtonElement | null>(null);
  const listRef = useRef<HTMLDivElement>(null);
  const detailRef = useRef<HTMLDivElement>(null);
  // impactLine's dependency count: the fleet's epics, fetched once (no project
  // filter, no completion reports) and cached for the page's lifetime.
  const [epics, setEpics] = useState<readonly Epic[]>([]);
  useEffect(() => {
    fetchEpics(undefined, { reportsFor: [] })
      .then(setEpics)
      .catch(() => undefined); // impactLine falls back to "stopped", no count
  }, []);
  const [laterOpen, setLaterOpen] = useState(false);
  const [handledOpen, setHandledOpen] = useState(false);
  // «відкласти на 1 год»: a tick bumped on every snooze so the snoozed set is
  // re-read right away; `nowMs` alone would only re-read it on the next tick,
  // which prunes an expired one but would not hide one just snoozed.
  const [snoozeTick, setSnoozeTick] = useState(0);
  const snoozed = useMemo(() => snoozedKeys(nowMs), [nowMs, snoozeTick]);

  // The pending rows behind approval / question items, for their tool input and
  // questions. Refetched whenever that id set changes.
  const [requests, setRequests] = useState<ReadonlyMap<number, PermissionRequest>>(new Map());
  const requestIds = items
    .filter((it) => it.requestId !== null && (it.kind === 'approval' || it.kind === 'question'))
    .map((it) => String(it.requestId))
    .join(',');
  const loadRequests = useCallback((): void => {
    if (requestIds === '') return;
    fetchApprovals('pending', scope)
      .then((rows) => setRequests(new Map(rows.map((r) => [r.id, r]))))
      .catch(() => undefined); // the card falls back to the queue's preview
  }, [requestIds, scope]);
  useEffect(loadRequests, [loadRequests]);

  const run = (work: () => Promise<unknown>, onOk?: (result: unknown) => void): void => {
    setBusy(true);
    setActionError(null);
    work()
      .then((result) => onOk?.(result))
      .catch((e: unknown) => setActionError(e instanceof Error ? e.message : String(e)))
      .finally(() => {
        loadRequests();
        // Busy holds until the queue refetch lands: the answered card is still on
        // screen until then, and `e` / `x` must not answer it a second time.
        void reload().finally(() => setBusy(false));
      });
  };

  // A decision in a lower section: the row's own calls, then both lists and
  // the agent's lists again. A verdict that changed under its suggestion
  // (TriageConflictError) reloads them as well, to show what is there now.
  const runLower = (action: () => Promise<unknown>): void => {
    if (busy) return;
    setBusy(true);
    setActionError(null);
    action()
      .then(() => {
        void reload();
        canWait.reload();
        canWait.triage.reload();
      })
      .catch((e: unknown) => {
        setActionError(e instanceof Error ? e.message : String(e));
        if (e instanceof TriageConflictError) {
          canWait.reload();
          canWait.triage.reload();
        }
      })
      .finally(() => setBusy(false));
  };

  const visible = useMemo(
    () => filterItems(items, query).filter((it) => !snoozed.has(itemKey(it))),
    [items, query, snoozed],
  );
  const groups = useMemo(() => groupItems(visible), [visible]);
  // The rows the pane can open, in the list's order.
  const ordered = useMemo(() => groups.flatMap((g) => g.items), [groups]);
  const blockingKeys = ordered.map(itemKey);
  // What can wait, in kind order (a paused account leads), and what
  // the agent closed, newest first.
  const later = useMemo(
    () => groupByKind(filterLaterItems(canWait.items, query)).flatMap((g) => g.items),
    [canWait.items, query],
  );
  // Repeating advisor findings (the same rule, several times) fold into one row.
  const mergedLater = useMemo(() => mergeRepeats(later), [later]);
  // The rules folded into one row: an original finding's own key is never
  // rendered on its own any more, so it selects the merged row instead (R1-2).
  const mergedRuleSet = useMemo(() => mergedRules(later), [later]);
  const laterSelectableKey = useCallback(
    (it: InboxItem): string =>
      it.kind === 'advisor' && mergedRuleSet.has(it.raw.rule) ? `${LATER}advisor-merged:${it.raw.rule}` : laterKey(it),
    [mergedRuleSet],
  );
  const handled = useMemo(() => {
    const q = query.trim().toLowerCase();
    return canWait.triage.handled
      .filter((v) => q === '' || v.title.toLowerCase().includes(q))
      .sort((a, b) => b.createdAt.localeCompare(a.createdAt));
  }, [canWait.triage.handled, query]);
  // One entry per rendered row: several folded findings share the merged row's
  // key, so j/k steps over it once (R1-2), at the position of the first of them.
  const laterKeys = useMemo(() => {
    const seen = new Set<string>();
    const keys: string[] = [];
    for (const it of later) {
      const k = laterSelectableKey(it);
      if (seen.has(k)) continue;
      seen.add(k);
      keys.push(k);
    }
    return keys;
  }, [later, laterSelectableKey]);
  const handledKeys = handled.map(handledKey);
  const waitingKeys = [...blockingKeys, ...laterKeys];
  // j/k: the blocking rows, then what can wait, then what the agent closed (D-8).
  const orderedKeys = [...waitingKeys, ...handledKeys];
  // `?tab=approvals` (`/approvals`, the retired Inbox's tab) lands here on a
  // permission, where the always-allow control is; a session's gate names its
  // own with `&request=`. A request that has since been answered falls back to
  // the first permission.
  // `?item=` (a Today row) names the exact decision; one already gone falls back
  // like the rest, and a click in the list wins over the URL.
  const wantedRequest = params.get('request');
  const wantedItem = params.get('item');
  const wanted =
    ordered.find((i) => itemKey(i) === wantedItem) ??
    (params.get('tab') === 'approvals'
      ? (ordered.find((i) => i.requestId !== null && String(i.requestId) === wantedRequest) ??
        ordered.find((i) => i.kind === 'approval'))
      : undefined);
  // A lower row, when the URL names nothing that blocks: `?item=` names the row
  // itself (a Today feed row), `?kind=<old Inbox tab>` (`handled` included) a
  // kind, `?section=later|handled` a section; the first such row opens.
  const itemRow = wantedItem === null ? undefined : later.find((i) => i.key === wantedItem);
  const kindTab = INBOX_TABS.find((tabDef) => tabDef.id === params.get('kind'));
  const kindRow = kindTab?.kind === undefined ? undefined : later.find((i) => i.kind === kindTab.kind);
  const section = kindTab?.id === 'handled' ? 'handled' : params.get('section');
  const wantedLower =
    (itemRow === undefined ? undefined : laterSelectableKey(itemRow)) ??
    (kindRow === undefined ? undefined : laterSelectableKey(kindRow)) ??
    (section === 'handled' ? handledKeys[0] : section === 'later' ? laterKeys[0] : undefined);
  // The picked row is gone: the row that moved into its place, inside the same
  // section. A blocker answered opens the next blocker while one is left, the
  // first row that can wait once none is.
  const neighbour = ((): string | undefined => {
    if (selectedKey === null) return undefined;
    if (selectedKey.startsWith(LATER)) return laterKeys[Math.min(selectedAt, laterKeys.length - 1)];
    if (selectedKey.startsWith(HANDLED)) return handledKeys[Math.min(selectedAt, handledKeys.length - 1)];
    const blocker = ordered[Math.min(selectedAt, ordered.length - 1)];
    return blocker === undefined ? laterKeys[0] : itemKey(blocker);
  })();
  const currentKey: string | null =
    (selectedKey !== null && orderedKeys.includes(selectedKey) ? selectedKey : undefined) ??
    (wanted === undefined ? undefined : itemKey(wanted)) ??
    wantedLower ??
    neighbour ??
    waitingKeys[0] ??
    null;
  const selected = ordered.find((i) => itemKey(i) === currentKey);
  const laterSelected = later.find((i) => laterKey(i) === currentKey);
  // A merged repeating-findings row (R1-2): selectable on its own key, never on
  // one of the per-finding keys it folds (those resolve to it, above, but do
  // not equal it).
  const mergedSelected = mergedLater.find(
    (row): row is MergedRepeat => isMergedRepeat(row) && `${LATER}${row.key}` === currentKey,
  );
  const handledSelected = handled.find((v) => handledKey(v) === currentKey);
  const lowerSelected = laterSelected !== undefined || mergedSelected !== undefined || handledSelected !== undefined;

  const select = (key: string | undefined): void => {
    if (key === undefined) return;
    setSelectedKey(key);
    const sectionKeys = key.startsWith(LATER) ? laterKeys : key.startsWith(HANDLED) ? handledKeys : blockingKeys;
    setSelectedAt(Math.max(0, sectionKeys.indexOf(key)));
    setActionError(null);
  };

  // j/k moves the selection; keep the moved-to row in view.
  useEffect(() => {
    listRef.current?.querySelector('[aria-current="true"]')?.scrollIntoView?.({ block: 'nearest' });
  }, [currentKey]);

  // `e` lands on the card's main action and never runs it (D-4): Enter then acts.
  // A disabled main button (nothing ticked yet) hands focus to the first live one.
  const focusPrimary = (): void => {
    if (lowerSelected) {
      // A lower card marks its main button `data-primary` (InboxDetail); a closed
      // row's card has one button, its undo. An alert that only reports has none.
      const pane = detailRef.current;
      const lower =
        pane?.querySelector<HTMLElement>('[data-primary]:not(:disabled)') ??
        pane?.querySelector<HTMLElement>('button:not(:disabled)');
      lower?.focus();
      return;
    }
    const main = primaryRef.current;
    const target =
      main !== null && !main.disabled ? main : detailRef.current?.querySelector<HTMLElement>('button:not(:disabled)');
    target?.focus();
  };
  // o and →: into the open decision; ←: back to its row in the list.
  const openSelected = (): void => {
    if (selected !== undefined || lowerSelected) detailRef.current?.focus();
  };
  const backToList = (): void => {
    listRef.current?.querySelector<HTMLElement>('[aria-current="true"]')?.focus();
  };

  const hint = selected?.kind;
  const selectedRequest = selected?.requestId == null ? null : (requests.get(selected.requestId) ?? null);
  // A production deploy request can only be denied here, so `x` does nothing.
  const denyOnly = hint === 'approval' && selectedRequest?.riskClass === 'prod-deploy';
  const secondaryHint = denyOnly
    ? undefined
    : hint === 'approval' || hint === 'question'
      ? t`deny`
      : hint === 'awaiting_reply'
        ? t`dismiss`
        : undefined;
  const blockedCount = String(visible.length);
  const laterCount = String(later.length);
  // Sources of the lower sections that failed on the latest load.
  const lowerErrors = canWait.errors;
  const nothingWaits = !loading && error === null && groups.length === 0 && later.length === 0;
  const emptyNote = (
    <ListEmpty>
      {query.trim() !== ''
        ? t`Nothing matches.`
        : t`Nothing is blocked on you. Permissions, questions, guard stops and manual checks land here live.`}
    </ListEmpty>
  );

  /** A lower row's summary: its context, an urgent expiry, and "fleet-wide"
   * under a project for the kinds that do not narrow. */
  const laterSummary = (item: InboxItem): string => {
    const expires = item.urgent && item.expiresIso !== undefined ? expiresInLabel(item.expiresIso, nowMs) : null;
    return [
      item.context,
      ...(expires === null ? [] : [t`expires ${expires}`]),
      ...(scope !== null && FLEET_WIDE_KINDS.has(item.kind) ? [t`fleet-wide`] : []),
    ].join(' · ');
  };
  /** The agent's open suggestion as the row's tag. */
  const agentTag = (item: InboxItem): string | undefined => {
    if (item.suggestion === undefined) return undefined;
    const value = valueWording(item.suggestion.value);
    return t`agent: ${value}`;
  };

  const context = (item: NeedsYouItem): CardContext => {
    const project = findProject(projects, item.projectSlug);
    const label = projectLabel(project?.name ?? null, item.projectSlug);
    const age = compactSpan(nowMs - Date.parse(item.blockingSince));
    const phase = item.phase;
    const seq = String(phase?.seq ?? 0);
    const meta =
      phase !== undefined && item.kind !== 'approval'
        ? [label, phase.planTitle, t`phase ${seq}`, t`blocked ${age}`]
        : [label, item.sessionName, t`waiting ${age}`];
    return {
      item,
      meta: meta.join(' · '),
      sessionTo: sessionHref(item.sessionId),
      manageTo: slug === undefined ? '/approvals/manage' : `/p/${slug}/approvals/manage`,
      projectId: project?.id,
      project: label,
      busy,
      run,
      go: (to) => navigate(to),
      dismiss: () => dismiss(item),
      keys,
      primaryRef,
      nowMs,
      epics,
      snooze: () => {
        snoozeItem(itemKey(item), nowMs);
        setSnoozeTick((v) => v + 1);
      },
    };
  };

  return (
    <PlaceLayout
      list={
        <ListPane
          title={t`Needs you`}
          sub={
            loading
              ? t`sessions blocked on you, oldest first`
              : later.length > 0
                ? t`${blockedCount} blocking work · ${laterCount} can wait`
                : t`${blockedCount} blocking work`
          }
          query={query}
          onQueryChange={setQuery}
          searchHint={t`filter`}
          keys={{
            onNext: () => select(stepKey(orderedKeys, currentKey, 1)),
            onPrev: () => select(stepKey(orderedKeys, currentKey, -1)),
            onPrimary: focusPrimary,
            // A lower row has no `x` (D-8): its decisions are the card's buttons.
            onSecondary: () => {
              if (!lowerSelected) keys.current.secondary?.();
            },
            onOpen: openSelected,
            onBack: backToList,
          }}
          primaryHint={t`focus action`}
          {...(secondaryHint === undefined ? {} : { secondaryHint })}
          extraHints={[t`o → open`, t`← list`]}
          hints={[t`j/k select · 1–3 option · ⏎ answer`]}
          // With closed rows or a failed source still to show, the note goes in
          // the list instead of replacing it.
          {...(nothingWaits && handled.length === 0 && lowerErrors.length === 0 ? { empty: emptyNote } : {})}
        >
          {loading && error === null && <Loading label={t`needs you…`} />}
          <div ref={listRef}>
            {ordered.length > 0 && (
              <ListGroup label={t`Blocking work`} count={ordered.length} tone="amber">
                {ordered.map((item) => {
                  const key = itemKey(item);
                  const project = findProject(projects, item.projectSlug);
                  // The mockup's row: the kind pill, the title, a mono «where»
                  // line (plan › phase, else the project), then the impact line
                  // (a phase) or the queue's preview (anything else).
                  const pill = kindPill(item);
                  const impact = impactLine(item, epics);
                  const phase = item.phase;
                  const projectName = projectLabel(project?.name ?? null, item.projectSlug);
                  const where =
                    phase === undefined
                      ? scope === null
                        ? projectName
                        : undefined
                      : t`${phase.planTitle} › phase ${String(phase.seq)}`;
                  const preview = item.kind === 'phase' ? '' : itemPreview(item);
                  const quickLandable = isQuickLandable(item);
                  const nextId = item.state?.next?.id;
                  const nextEnabled = item.state?.next?.enabled ?? false;
                  return (
                    <div key={key} data-testid="needs-you-row" data-kind={item.kind} data-name={item.sessionName}>
                      <ListRow
                        kicker={pill.label}
                        kickerTone={pill.tone === 'red' ? 'alarm' : pill.tone === 'blue' ? 'merge' : 'default'}
                        kickerPill
                        title={rowTitle(item)}
                        {...(where === undefined && impact.text === '' && preview === ''
                          ? {}
                          : {
                              footer: (
                                <>
                                  {where !== undefined && (
                                    <span className="mt-[3px] block truncate font-mono text-[11px] text-ink-dim">
                                      {where}
                                    </span>
                                  )}
                                  {preview !== '' && (
                                    <span className="mt-[3px] block truncate text-[12px] text-ink-dim">{preview}</span>
                                  )}
                                  {impact.text !== '' && (
                                    <span
                                      className={`mt-[3px] block text-[12px] ${impact.alarm ? 'text-red' : 'text-ink-dim'}`}
                                    >
                                      {impact.text}
                                    </span>
                                  )}
                                </>
                              ),
                            })}
                        age={compactSpan(nowMs - Date.parse(item.blockingSince))}
                        selected={key === currentKey}
                        onSelect={() => select(key)}
                      />
                      {quickLandable && phase !== undefined && nextId !== undefined && (
                        <div
                          className={`flex gap-1.5 border-l-2 pr-3 pb-2.5 pl-3 ${
                            key === currentKey ? 'border-brand bg-sel' : 'border-transparent'
                          }`}
                        >
                          <button
                            type="button"
                            disabled={busy || !nextEnabled}
                            onClick={() => run(() => landPrWork(phase.taskId, phase.phaseId, NEUTRAL_TERMS))}
                            className="min-h-[28px] cursor-pointer rounded-[6px] border border-brand bg-transparent px-2.5 font-mono text-[11px] text-brand disabled:opacity-50"
                          >
                            {actionLabel(nextId, NEUTRAL_TERMS)}
                          </button>
                        </div>
                      )}
                    </div>
                  );
                })}
              </ListGroup>
            )}
            {nothingWaits && emptyNote}
            {lowerErrors.length > 0 && (
              <div className="flex flex-wrap gap-x-3 gap-y-1 px-[14px] pt-2 font-mono text-[10.5px] leading-[normal] text-red">
                {lowerErrors.map((kind) => {
                  const source = INBOX_TABS.find((tabDef) => tabDef.kind === kind)?.label ?? kind;
                  return (
                    <span key={kind} role="alert">
                      <Trans>couldn't load {source}</Trans>
                    </span>
                  );
                })}
              </div>
            )}
            {later.length > 0 && (
              <ListGroup
                label={t`Can wait`}
                note={t`nothing here blocks work`}
                count={later.length}
                open={laterOpen || (currentKey?.startsWith(LATER) ?? false)}
                onToggle={() => setLaterOpen((v) => !v)}
              >
                {mergedLater.map((row) => {
                  if (isMergedRepeat(row)) {
                    const key = `${LATER}${row.key}`;
                    return (
                      <div key={row.key} data-testid="needs-you-later-row" data-kind="advisor-merged">
                        <ListRow
                          title={row.title}
                          summary={row.summary}
                          selected={key === currentKey}
                          onSelect={() => select(key)}
                          footer={
                            <div className="mt-1.5 flex flex-col gap-0.5">
                              {row.entries.map((e) => (
                                <div
                                  key={e.name}
                                  className="flex justify-between gap-2 border-t border-line pt-1 font-mono text-[11.5px]"
                                >
                                  <span className="truncate text-ink-2">{e.name}</span>
                                  <span className="shrink-0 text-ink-faint">×{e.n}</span>
                                </div>
                              ))}
                            </div>
                          }
                        />
                      </div>
                    );
                  }
                  const item = row;
                  const key = laterKey(item);
                  return (
                    <div key={key} data-testid="needs-you-later-row" data-kind={item.kind}>
                      <ListRow
                        kicker={KIND_META[item.kind].label}
                        title={item.title}
                        tag={agentTag(item)}
                        summary={laterSummary(item)}
                        age={compactSpan(nowMs - Date.parse(item.ageIso))}
                        selected={key === currentKey}
                        onSelect={() => select(key)}
                      />
                    </div>
                  );
                })}
              </ListGroup>
            )}
            {handled.length > 0 && (
              <ListGroup
                label={t`Closed by the agent`}
                note={t`can be undone`}
                count={handled.length}
                open={handledOpen || (currentKey?.startsWith(HANDLED) ?? false)}
                onToggle={() => setHandledOpen((v) => !v)}
              >
                {handled.map((v) => {
                  const key = handledKey(v);
                  const wording = verdictWording(v);
                  return (
                    <div key={key} data-testid="needs-you-handled-row" data-kind={v.kind}>
                      <ListRow
                        glyph={<StateGlyph state="done" size={11} />}
                        title={v.title}
                        summary={v.reason === '' ? wording : `${wording} · ${v.reason}`}
                        age={compactSpan(nowMs - Date.parse(v.createdAt))}
                        selected={key === currentKey}
                        onSelect={() => select(key)}
                      />
                    </div>
                  );
                })}
              </ListGroup>
            )}
          </div>
        </ListPane>
      }
      detail={
        <div
          ref={detailRef}
          tabIndex={-1}
          data-testid="needs-you-detail"
          data-kind={
            laterSelected?.kind ??
            (mergedSelected !== undefined ? 'advisor-merged' : handledSelected === undefined ? selected?.kind : 'handled')
          }
          className={
            lowerSelected
              ? LOWER_DETAIL
              : 'flex min-h-full flex-col px-4 pb-10 outline-none desk:px-7 [&>*:last-child]:flex-1'
          }
        >
          {error !== null && (
            <div className={lowerSelected ? 'px-4 pt-[22px] desk:px-7' : 'pt-[22px]'}>
              <ErrorBox message={error} onRetry={reload} />
            </div>
          )}
          {/* A lower card shows its own error line. */}
          {actionError !== null && !lowerSelected && (
            <div
              role="alert"
              data-testid="needs-you-action-error"
              className="mt-3 rounded-[8px] border border-red px-3 py-2 text-[13px] leading-[1.5] text-red"
            >
              <span className="font-semibold">{t`The answer did not go through:`}</span> {actionError}
            </div>
          )}
          {laterSelected !== undefined ? (
            <InboxDetail
              key={currentKey}
              item={laterSelected}
              fleetWide={scope !== null && FLEET_WIDE_KINDS.has(laterSelected.kind)}
              busy={busy}
              error={actionError}
              onAct={runLower}
              now={nowMs}
            />
          ) : mergedSelected !== undefined ? (
            <div data-testid="needs-you-merged-detail" className="px-4 pt-[22px] desk:px-7">
              <h2 className="text-[16px] font-semibold text-ink">{mergedSelected.title}</h2>
              <div className="mt-1 font-mono text-[11px] text-ink-faint">{mergedSelected.summary}</div>
              <div className="mt-3 flex flex-col gap-0.5">
                {mergedSelected.entries.map((e) => (
                  <div key={e.name} className="flex justify-between gap-2 border-t border-line pt-1.5 font-mono text-[12px]">
                    <span className="truncate text-ink-2">{e.name}</span>
                    <span className="shrink-0 text-ink-faint">×{e.n}</span>
                  </div>
                ))}
              </div>
            </div>
          ) : handledSelected !== undefined ? (
            <HandledDetail
              key={currentKey}
              verdict={handledSelected}
              busy={busy}
              error={actionError}
              onUndo={() => runLower(() => undoTriageVerdict(handledSelected.id))}
              now={nowMs}
            />
          ) : selected !== undefined ? (
            <Decision
              key={currentKey}
              ctx={context(selected)}
              request={selectedRequest}
            />
          ) : (
            !loading &&
            error === null && (
              <div className="m-auto text-center text-ink-3">
                <div className="text-[18px] font-medium text-ink-2">
                  <Trans>Nothing blocked on you.</Trans>
                </div>
                <div className="mt-1.5 max-w-[42ch] text-[12.5px] leading-[1.55]">
                  <Trans>
                    Permissions, questions, guard stops and manual checks land here the moment a session or phase stops
                    for you.
                  </Trans>
                </div>
              </div>
            )
          )}
        </div>
      }
    />
  );
}
