// The one decision (handoff §7), for Needs you, blocking or not: eyebrow, title, the
// command, the body, a mono line of facts, a radio list of options, an optional
// note, and the actions. The main button REPEATS the picked option, so what is
// about to be sent is on the button.
//
// Permission tiers differ by SHAPE and not only by colour: destructive is a red
// rectangle, write a blue dashed pill, question an amber pill.
//
// Owning a pane, its eyebrow, title and command form the column's header band, so
// the pane puts no padding above it. `gate` is the same decision inside a session's
// detail (handoff §5): a card with the tier's border and a 14px headline, because
// there it sits among other blocks rather than owning the pane.

import type { MessageDescriptor } from '@lingui/core';
import { msg } from '@lingui/core/macro';
import { useLingui } from '@lingui/react/macro';
import { type ReactNode, type Ref, useId } from 'react';
import { DetailHeader } from './DetailHeader';

export type DecisionTier = 'destructive' | 'write' | 'question';

interface TierDef {
  glyph: string;
  label: MessageDescriptor;
  badge: string;
  primary: string;
  /** The gate card's border: the tier again, in shape and colour. */
  border: string;
}

const TIERS: Record<DecisionTier, TierDef> = {
  destructive: {
    glyph: '▲',
    label: msg`destructive`,
    badge: 'rounded-[3px] border border-red text-red',
    primary: 'border-red bg-red-bg text-red',
    border: 'border-red',
  },
  write: {
    glyph: '◆',
    label: msg`write`,
    badge: 'rounded-full border border-dashed border-blue text-blue',
    primary: 'border-green bg-green-bg text-green',
    border: 'border-blue',
  },
  question: {
    glyph: '?',
    label: msg`question`,
    badge: 'rounded-full border border-amber text-amber',
    primary: 'border-brand bg-brand-bg text-brand',
    border: 'border-brand',
  },
};

const PRIMARY_DEFAULT = 'border-brand bg-brand-bg text-brand';

export interface DecisionOption {
  id: string;
  label: string;
  /** What picking this one leads to, under the name. */
  consequence?: string;
  /** The daemon's rule table judges this the one safe answer without reading
   *  the agent's own explanation (phasestate.headline.go) — the phase
   *  decision card's own option-card renderer shows a "recommended" badge and
   *  preselects it; this card's own radio list does not render it (D-5,
   *  plan 097 phase 4): every other caller looks as it did before. */
  recommended?: boolean;
}

export interface DecisionAction {
  label: string;
  onClick: () => void;
  disabled?: boolean;
}

/** The outlined kind pill of the lead look (plan 097): red a decision that holds a
 *  phase, blue a merge, brand a question or permission. */
export type LeadPillTone = 'red' | 'blue' | 'brand';

const LEAD_PILL: Record<LeadPillTone, string> = {
  red: 'border-red text-red',
  blue: 'border-blue text-blue',
  brand: 'border-brand text-brand',
};

/** The lead look's outlined kind pill (`рішення · D-7`, `злиття`, `питання`). */
export function LeadPill({ label, tone }: { label: string; tone: LeadPillTone }): JSX.Element {
  return (
    <span
      data-testid="lead-pill"
      className={`shrink-0 rounded-[3px] border px-[7px] py-px font-bold whitespace-nowrap ${LEAD_PILL[tone]}`}
    >
      {label}
    </span>
  );
}

/** The lead look's main button: filled brand, dark text (mockup `Відповісти ⏎`). */
export const LEAD_PRIMARY =
  'max-w-[460px] truncate rounded-[8px] border border-brand bg-brand px-5 py-3 font-mono text-[12.5px] leading-[normal] font-bold text-bg disabled:opacity-50';

/** The lead look's quiet button (`відкласти на 1 год`). */
export const LEAD_QUIET =
  'rounded-[8px] border border-line-strong bg-transparent px-4 py-3 font-mono text-[12.5px] leading-[normal] text-ink-2 disabled:opacity-50';

/** The lead look's way out (`відкрити фазу →`): brand mono text. */
export const LEAD_LINK = 'font-mono text-[12px] leading-[normal] text-brand transition-colors hover:underline';

/** The options as the lead look's cards (plan 097 phase 4 / 5): a radio dot, the
 *  label, a green «recommended» pill, the consequence under it; brand border and
 *  tint when picked. Shared by the phase decision card and the question card. */
export function LeadOptions({
  label,
  options,
  picked,
  onPick,
  recommendedLabel,
}: {
  /** The group's accessible name: the question. */
  label: string;
  options: readonly DecisionOption[];
  picked: string | null;
  onPick: (id: string) => void;
  recommendedLabel: string;
}): JSX.Element {
  const group = useId();
  return (
    <div role="radiogroup" aria-label={label} className="mt-4 flex flex-col gap-2">
      {options.map((o) => {
        const on = o.id === picked;
        return (
          <label
            key={o.id}
            className={`flex cursor-pointer items-start gap-[10px] rounded-[10px] border px-3 py-[10px] has-[:focus]:outline has-[:focus]:outline-2 has-[:focus]:outline-brand ${
              on ? 'border-brand bg-brand-bg' : 'border-line bg-transparent'
            }`}
          >
            <input type="radio" name={group} checked={on} onChange={() => onPick(o.id)} className="sr-only" />
            <span
              aria-hidden="true"
              className={`mt-[3px] inline-block h-4 w-4 shrink-0 rounded-full ${
                on ? 'border-[5px] border-brand' : 'border-[1.5px] border-line-strong'
              }`}
            />
            <span className="block min-w-0 flex-1">
              <span className="flex flex-wrap items-center gap-2">
                <span className="text-[14.5px] font-semibold text-ink">{o.label}</span>
                {o.recommended === true && (
                  <span className="rounded-full border border-green px-2 py-px text-[10.5px] text-green">
                    {recommendedLabel}
                  </span>
                )}
              </span>
              {o.consequence !== undefined && (
                <span className="mt-0.5 block text-[13px] leading-[1.45] text-ink-2">{o.consequence}</span>
              )}
            </span>
          </label>
        );
      })}
    </div>
  );
}

export interface DecisionCardProps {
  /** `lead` is the «Потребує вас» look of plan 097 (mockup merge.png /
   *  question.png): no header band, an outlined kind pill (`pill`), the title
   *  as a 24px `h1`, a 15px body, the options as cards, and the actions right
   *  under the content — a filled main button and a brand way out. */
  variant?: 'default' | 'lead';
  /** The lead look's kind pill; replaces `kind` in the eyebrow. */
  pill?: { label: string; tone: LeadPillTone };
  /** The lead look: the main action is the brand link itself (a card whose
   *  only way on is another screen — mockup question.png). */
  primaryAsLink?: boolean;
  /** Eyebrow type (`guard stop`), when the decision has no permission tier. */
  kind?: string;
  kindTone?: 'amber' | 'red' | 'default';
  tier?: DecisionTier;
  /** The grey half of the eyebrow. */
  meta?: string;
  /** Right edge of the eyebrow, e.g. `expires in 1:18`. */
  expires?: string;
  title: string;
  code?: string;
  body?: ReactNode;
  /** The mono facts line: `touched 2 protected files · contract broken: …`. */
  facts?: ReactNode;
  options?: readonly DecisionOption[];
  /** The picked option id. */
  picked?: string | null;
  onPick?: (id: string) => void;
  /** Long options: the main button repeats the pick's head, up to this many characters. */
  pickLimit?: number;
  /** Inline links under the options that open a field: `+ note`, `own answer…`. */
  tools?: ReactNode;
  note?: { value: string; onChange: (next: string) => void; placeholder: string; maxLength?: number };
  primary: DecisionAction;
  /** Whether the primary button repeats the pick (`answer: <pick>`). Default
   *  true; false when the primary is not the answer (a doc hand-over's
   *  "Revise the plan", whose answer is the secondary). */
  primaryShowsPick?: boolean;
  /** The primary button, for a key that must only move focus onto it. */
  primaryRef?: Ref<HTMLButtonElement>;
  /** Whether `e` reaches the primary button, so it carries the key's hint. Default true. */
  primaryKey?: boolean;
  secondary?: DecisionAction;
  /** Whether `x` runs the secondary button, so it carries the key's hint. Default true. */
  secondaryKey?: boolean;
  /** Extra button between the two, e.g. `always allow in <project>`. */
  extra?: DecisionAction;
  /** Right edge of the actions: `phase review →`. */
  link?: { label: string; onClick: () => void };
  /** Right edge of the actions when it is a note, not a way out. */
  foot?: string;
  /** The compact card in a session's detail. */
  gate?: boolean;
}

const KIND_TONE = { amber: 'text-amber', red: 'text-red', default: 'text-ink-dim' } as const;

/** The pick as the button says it: the part before ` ·`, cut at `limit`. */
function pickHead(label: string, limit: number | undefined): string {
  if (limit === undefined) return label;
  const head = (label.split(' ·')[0] ?? label).slice(0, limit);
  return label.length > limit ? `${head}…` : head;
}

const quietButton = (gate: boolean): string =>
  `rounded-[7px] border border-line-strong bg-transparent font-mono text-[11.5px] leading-[normal] text-ink-2 disabled:opacity-50 ${
    gate ? 'px-3 py-1.5' : 'px-[13px] py-[7px]'
  }`;

export function DecisionCard(props: DecisionCardProps): JSX.Element {
  return props.variant === 'lead' ? <LeadCard {...props} /> : <DefaultCard {...props} />;
}

/** The lead look (plan 097): see DecisionCardProps.variant. */
function LeadCard({
  pill,
  kind,
  meta,
  expires,
  title,
  code,
  body,
  facts,
  options,
  picked = null,
  onPick,
  pickLimit,
  tools,
  note,
  primary,
  primaryShowsPick = true,
  primaryRef,
  primaryAsLink = false,
  secondary,
  extra,
  link,
  foot,
}: DecisionCardProps): JSX.Element {
  const { t } = useLingui();
  const chosen = options?.find((o) => o.id === picked);
  const primaryLabel =
    chosen === undefined || !primaryShowsPick ? primary.label : `${primary.label}: ${pickHead(chosen.label, pickLimit)}`;
  // The mockup's way out sits beside a lone main button and on the right edge
  // when quieter buttons share the row (decision.png vs merge.png).
  const crowded = secondary !== undefined || extra !== undefined;
  return (
    <div className="flex min-h-full flex-col pt-[22px]">
      <div className="flex min-w-0 flex-wrap items-center gap-2 font-mono text-[10.5px] leading-[normal]">
        {pill !== undefined ? (
          <LeadPill label={pill.label} tone={pill.tone} />
        ) : (
          kind !== undefined && <span className="shrink-0 font-bold whitespace-nowrap text-ink-dim">{kind}</span>
        )}
        {meta !== undefined && <span className="min-w-0 truncate text-ink-faint">{`· ${meta}`}</span>}
        {expires !== undefined && <span className="ml-auto shrink-0 text-brand">{expires}</span>}
      </div>
      <h1 className="mt-[14px] text-[24px] leading-[1.3] font-semibold text-balance text-ink">{title}</h1>
      {code !== undefined && (
        <code className="mt-[10px] block rounded-[6px] border border-line bg-surface px-[10px] py-2 font-mono text-[12px] leading-[normal] whitespace-pre-wrap [overflow-wrap:anywhere] text-ink-2">
          {code}
        </code>
      )}
      {body !== undefined && <div className="mt-[14px] max-w-[70ch] text-[15px] leading-[1.65] text-ink-2">{body}</div>}
      {facts !== undefined && (
        <div className="mt-2 font-mono text-[10.5px] leading-[1.6] text-ink-faint">{facts}</div>
      )}
      {options !== undefined && options.length > 0 && (
        <LeadOptions
          label={title}
          options={options}
          picked={picked}
          onPick={(id) => onPick?.(id)}
          recommendedLabel={t`recommended`}
        />
      )}
      {tools !== undefined && (
        <div className="mt-[10px] flex flex-wrap items-baseline gap-x-3 gap-y-1 font-mono text-[10.5px] leading-[normal]">
          {tools}
        </div>
      )}
      {note !== undefined && (
        <input
          value={note.value}
          onChange={(e) => note.onChange(e.target.value)}
          placeholder={note.placeholder}
          aria-label={note.placeholder}
          {...(note.maxLength === undefined ? {} : { maxLength: note.maxLength })}
          className="mt-3 w-full rounded-[7px] border border-line bg-bg px-[10px] py-2 text-[13px] leading-[normal] text-ink outline-none focus:border-brand"
        />
      )}
      <div className="mt-[18px] flex flex-wrap items-center gap-2.5">
        {primaryAsLink ? (
          <button
            ref={primaryRef}
            type="button"
            onClick={primary.onClick}
            disabled={primary.disabled}
            className={`${LEAD_LINK} disabled:opacity-50`}
          >
            {primaryLabel}
          </button>
        ) : (
          <button ref={primaryRef} type="button" onClick={primary.onClick} disabled={primary.disabled} className={LEAD_PRIMARY}>
            {primaryLabel}
          </button>
        )}
        {extra !== undefined && (
          <button type="button" onClick={extra.onClick} disabled={extra.disabled} className={LEAD_QUIET}>
            {extra.label}
          </button>
        )}
        {secondary !== undefined && (
          <button type="button" onClick={secondary.onClick} disabled={secondary.disabled} className={LEAD_QUIET}>
            {secondary.label}
          </button>
        )}
        {link !== undefined && (
          <button type="button" onClick={link.onClick} className={`${LEAD_LINK} ${crowded ? 'ml-auto' : ''}`}>
            {link.label}
          </button>
        )}
        {foot !== undefined && (
          <span className="ml-auto font-mono text-[10.5px] leading-[normal] text-ink-faint">{foot}</span>
        )}
      </div>
    </div>
  );
}

function DefaultCard({
  kind,
  kindTone = 'amber',
  tier,
  meta,
  expires,
  title,
  code,
  body,
  facts,
  options,
  picked = null,
  onPick,
  pickLimit,
  tools,
  note,
  primary,
  primaryShowsPick = true,
  primaryRef,
  primaryKey = true,
  secondary,
  secondaryKey = true,
  extra,
  link,
  foot,
  gate = false,
}: DecisionCardProps): JSX.Element {
  const { i18n } = useLingui();
  // One radio group per card, whatever its title: two cards on a page never share one.
  const group = useId();
  const tierDef = tier === undefined ? undefined : TIERS[tier];
  const chosen = options?.find((o) => o.id === picked);
  // `reply: <pick>` — the button says exactly what will go out.
  const primaryLabel =
    chosen === undefined || !primaryShowsPick ? primary.label : `${primary.label}: ${pickHead(chosen.label, pickLimit)}`;
  // The tier's colour is the gate's: a whole pane speaks in the one accent.
  const primaryTone = gate ? (tierDef?.primary ?? PRIMARY_DEFAULT) : PRIMARY_DEFAULT;

  const head = (
    <>
      <div className={`flex min-w-0 items-center font-mono text-[10.5px] leading-[normal] ${gate ? 'gap-[10px]' : 'gap-2'}`}>
        {tierDef !== undefined ? (
          <span className={`shrink-0 px-[7px] py-px font-bold whitespace-nowrap ${tierDef.badge} ${gate ? '' : '-my-0.5'}`}>
            {`${tierDef.glyph} ${i18n._(tierDef.label)}`}
          </span>
        ) : (
          kind !== undefined && (
            <span className={`shrink-0 font-bold whitespace-nowrap ${KIND_TONE[kindTone]}`}>{kind}</span>
          )
        )}
        {meta !== undefined && (
          <span className={`min-w-0 truncate ${gate ? 'text-ink-3' : 'text-ink-faint'}`}>{gate ? meta : `· ${meta}`}</span>
        )}
        {expires !== undefined && <span className="ml-auto shrink-0 text-brand">{expires}</span>}
      </div>

      {gate ? (
        <h3 className="mt-[10px] text-[14px] leading-[1.4] font-medium text-balance text-ink">{title}</h3>
      ) : (
        <h2 className="mt-[10px] text-[20px] leading-[1.3] font-semibold tracking-[-0.015em] text-balance text-ink">
          {title}
        </h2>
      )}

      {code !== undefined && (
        <code
          className={`block rounded-[6px] border border-line px-[10px] py-2 font-mono text-[12px] whitespace-pre-wrap [overflow-wrap:anywhere] text-ink-2 ${
            gate ? 'mt-2 bg-bg' : 'mt-[10px] bg-surface leading-[normal]'
          }`}
        >
          {code}
        </code>
      )}
    </>
  );

  return (
    <div
      className={
        gate
          ? `mt-[18px] rounded-[10px] border bg-bg px-4 py-[14px] ${tierDef?.border ?? 'border-line-strong'}`
          : 'flex min-h-full flex-col'
      }
    >
      {gate ? (
        head
      ) : (
        <DetailHeader bleed>{head}</DetailHeader>
      )}

      {body !== undefined && (
        <div
          className={`max-w-[70ch] ${
            gate ? 'mt-[10px] text-[13px] leading-[1.55] text-ink-3' : 'mt-4 text-[13.5px] leading-[1.6] text-ink-2'
          }`}
        >
          {body}
        </div>
      )}

      {facts !== undefined && (
        <div className="mt-2 font-mono text-[10.5px] leading-[1.6] text-ink-faint">{facts}</div>
      )}

      {options !== undefined && options.length > 0 && (
        <div
          role="radiogroup"
          aria-label={title}
          className={`flex flex-col gap-1 ${gate ? 'mt-3' : 'mt-[14px]'}`}
        >
          {options.map((o) => {
            const on = o.id === picked;
            return (
              <label
                key={o.id}
                className={`grid cursor-pointer grid-cols-[14px_minmax(0,1fr)] items-start gap-[10px] rounded-[8px] border px-3 py-[9px] has-[:focus]:outline has-[:focus]:outline-2 has-[:focus]:outline-brand ${
                  on ? 'border-brand bg-brand-bg' : 'border-line bg-transparent'
                }`}
              >
                <input
                  type="radio"
                  name={group}
                  checked={on}
                  onChange={() => onPick?.(o.id)}
                  className="sr-only"
                />
                <span
                  aria-hidden="true"
                  className={`mt-[3px] inline-block h-3 w-3 rounded-full ${
                    on ? 'border-4 border-brand' : 'border-[1.5px] border-line-strong'
                  }`}
                />
                <span className="block min-w-0">
                  <span className="block text-[13px] leading-[1.4] font-medium text-ink">{o.label}</span>
                  {o.consequence !== undefined && (
                    <span className="mt-0.5 block text-[12px] leading-[1.45] text-ink-dim">{o.consequence}</span>
                  )}
                </span>
              </label>
            );
          })}
        </div>
      )}

      {tools !== undefined && (
        <div className="mt-[10px] flex flex-wrap items-baseline gap-x-3 gap-y-1 font-mono text-[10.5px] leading-[normal]">
          {tools}
        </div>
      )}

      {note !== undefined && (
        <input
          value={note.value}
          onChange={(e) => note.onChange(e.target.value)}
          placeholder={note.placeholder}
          aria-label={note.placeholder}
          {...(note.maxLength === undefined ? {} : { maxLength: note.maxLength })}
          className="mt-[10px] w-full rounded-[7px] border border-line bg-bg px-[10px] py-[7px] text-[12.5px] leading-[normal] text-ink outline-none focus:border-brand"
        />
      )}

      <div className={`flex flex-wrap items-center gap-2 ${gate ? 'mt-[14px]' : 'mt-auto pt-[22px]'}`}>
        <button
          ref={primaryRef}
          type="button"
          onClick={primary.onClick}
          disabled={primary.disabled}
          className={`max-w-[460px] truncate rounded-[7px] border font-mono text-[11.5px] leading-[normal] font-bold disabled:opacity-50 ${
            gate ? 'px-3 py-1.5' : 'px-[13px] py-[7px]'
          } ${primaryTone}`}
        >
          {primaryLabel}
          {primaryKey && <span className="font-normal opacity-55"> e</span>}
        </button>
        {extra !== undefined && (
          <button type="button" onClick={extra.onClick} disabled={extra.disabled} className={quietButton(gate)}>
            {extra.label}
          </button>
        )}
        {secondary !== undefined && (
          <button type="button" onClick={secondary.onClick} disabled={secondary.disabled} className={quietButton(gate)}>
            {secondary.label}
            {secondaryKey && <span className="opacity-55"> x</span>}
          </button>
        )}
        {link !== undefined && (
          <button
            type="button"
            onClick={link.onClick}
            className="ml-auto font-mono text-[10.5px] leading-[normal] text-ink-faint transition-colors hover:text-brand"
          >
            {link.label}
          </button>
        )}
        {foot !== undefined && (
          <span className="ml-auto font-mono text-[10.5px] leading-[normal] text-ink-faint">{foot}</span>
        )}
      </div>
    </div>
  );
}
