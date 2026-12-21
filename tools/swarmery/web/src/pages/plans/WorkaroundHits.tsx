// The places where a phase's agent said it changed the plan (verify-not-trust
// phase 5, D23): workaround words — "instead", "for now", "pre-existing",
// "поки що" — found in the agent's own prose, each with the sentence before and
// after, inline on the phase card. A hint for the human (the reviewer gets the
// same list as "look first"); nothing gates on it.

import { Trans, useLingui } from '@lingui/react/macro';
import { useEffect, useState } from 'react';
import type { WorkaroundHit } from '../../api/types';

/** How many hits show before "Show all" — the card stays a card. */
export const HITS_FOLDED = 5;

/** Splits a sentence around every case-insensitive occurrence of the matched
 *  word (a phrase's words may be separated by any whitespace), so the word can
 *  be marked. Falls back to the whole sentence when it is not found verbatim. */
export function markWord(sentence: string, word: string): { text: string; hit: boolean }[] {
  const parts = word.trim().split(/\s+/).filter(Boolean);
  if (parts.length === 0) return [{ text: sentence, hit: false }];
  const pattern = parts.map((p) => p.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('\\s+');
  const re = new RegExp(pattern, 'giu');
  const out: { text: string; hit: boolean }[] = [];
  let last = 0;
  for (const m of sentence.matchAll(re)) {
    const at = m.index ?? 0;
    if (at > last) out.push({ text: sentence.slice(last, at), hit: false });
    out.push({ text: m[0], hit: true });
    last = at + m[0].length;
  }
  if (last < sentence.length) out.push({ text: sentence.slice(last), hit: false });
  return out.length > 0 ? out : [{ text: sentence, hit: false }];
}

export interface WorkaroundHitsProps {
  phaseId: number;
  hits: WorkaroundHit[];
  /** Every hit, including the ones past the per-session cap kept without text. */
  total: number;
}

export function WorkaroundHits({ phaseId, hits, total }: WorkaroundHitsProps): JSX.Element | null {
  const { t } = useLingui();
  const [open, setOpen] = useState(false);
  // Stepping to another phase folds the list again.
  useEffect(() => {
    setOpen(false);
  }, [phaseId]);
  if (hits.length === 0 && total === 0) return null;
  const shown = open ? hits : hits.slice(0, HITS_FOLDED);
  const count = String(total);
  const allCount = String(hits.length);
  const capped = String(total - hits.length);
  return (
    <section
      aria-label={t`Places where the agent changed the plan`}
      className="flex flex-col gap-3 rounded-xl border border-amber/40 bg-amber/[0.07] px-[22px] py-5"
    >
      <h3 className="flex flex-wrap items-baseline gap-x-2 gap-y-1">
        <span className="font-mono text-[12px] font-semibold tracking-[0.14em] text-amber uppercase">
          <Trans>Worth checking · {count}</Trans>
        </span>
        <span className="text-[13.5px] font-normal text-ink-2">{t`places where the agent went around something`}</span>
      </h3>
      <ul className="grid gap-3">
        {shown.map((h) => {
          const context = [h.before, h.after].filter((s) => s !== '').join(' ');
          return (
            <li key={h.id} className="flex flex-col gap-1 sm:flex-row sm:items-start sm:gap-3">
              <span className="shrink-0 self-start rounded border border-amber/50 px-2 py-0.5 font-mono text-[12px] text-amber">
                {[h.word, ...(h.turnSeq > 0 ? [t`turn ${h.turnSeq}`] : [])].join(' · ')}
              </span>
              <div className="min-w-0">
                <p className="text-[14px] leading-[1.5] text-ink">
                  {markWord(h.sentence, h.word).map((part, i) =>
                    part.hit ? (
                      <mark key={i} className="rounded-sm bg-amber/25 px-0.5 text-ink">
                        {part.text}
                      </mark>
                    ) : (
                      <span key={i}>{part.text}</span>
                    ),
                  )}
                </p>
                {context !== '' && (
                  <p className="mt-1 text-[12.5px] leading-[1.5] text-ink-dim italic">“{context}”</p>
                )}
                {h.agentName !== '' && <p className="mt-0.5 font-mono text-[11px] text-ink-faint">{h.agentName}</p>}
              </div>
            </li>
          );
        })}
      </ul>
      {hits.length > HITS_FOLDED && (
        <button
          type="button"
          onClick={() => setOpen((o) => !o)}
          className="self-start font-mono text-[11px] text-brand hover:underline"
        >
          {open ? t`Show fewer` : t`Show all ${allCount}`}
        </button>
      )}
      {total > hits.length && (
        <p className="font-mono text-[11px] text-ink-faint">
          <Trans>{capped} more past the per-session cap — counted, not stored.</Trans>
        </p>
      )}
    </section>
  );
}
