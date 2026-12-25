// The places where a phase's agent said it changed the plan (verify-not-trust
// phase 5, D23): workaround words — "instead", "for now", "pre-existing",
// "поки що" — found in the agent's own prose, each with the sentence before and
// after, inline on the phase card. A hint for the human (the reviewer gets the
// same list as "look first"); nothing gates on it.

import { Trans, useLingui } from '@lingui/react/macro';
import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import type { WorkaroundHit } from '../../api/types';
import { useSessionHref } from '../../lib/sessionHref';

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
  const sessionHref = useSessionHref();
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
      className="flex flex-col gap-2.5 rounded-lg border border-line bg-brand-bg px-4 py-3.5"
    >
      <h2 className="text-[15px] leading-6 font-semibold text-brand">
        <Trans>Worth checking · {count}</Trans>
      </h2>
      <ul className="flex flex-col gap-3">
        {shown.map((h) => {
          const context = [h.before, h.after].filter((s) => s !== '').join(' ');
          return (
            <li key={h.id} className="flex flex-col gap-0.5">
              <p className="text-[13px] leading-5 text-pretty text-ink-2">
                {markWord(h.sentence, h.word).map((part, i) =>
                  part.hit ? (
                    <mark key={i} className="bg-transparent font-semibold text-ink">
                      {part.text}
                    </mark>
                  ) : (
                    <span key={i}>{part.text}</span>
                  ),
                )}
              </p>
              {context !== '' && <p className="text-[12px] leading-[17px] text-ink-dim">“{context}”</p>}
              <p className="mt-0.5 flex flex-wrap items-baseline gap-x-3 text-[12px] leading-5 text-ink-dim">
                <Link
                  to={sessionHref(h.sessionUuid)}
                  className="text-[13px] font-medium whitespace-nowrap text-brand hover:underline"
                >
                  {t`Open the session →`}
                </Link>
                {h.turnSeq > 0 && <span>{t`turn ${h.turnSeq}`}</span>}
                {h.agentName !== '' && <span>{h.agentName}</span>}
              </p>
            </li>
          );
        })}
      </ul>
      {hits.length > HITS_FOLDED && (
        <button
          type="button"
          onClick={() => setOpen((o) => !o)}
          className="cursor-pointer self-start text-[13px] font-medium text-brand hover:underline"
        >
          {open ? t`Show fewer` : t`Show all ${allCount}`}
        </button>
      )}
      {total > hits.length && (
        <p className="text-[12px] text-ink-dim">
          <Trans>{capped} more past the per-session cap — counted, not stored.</Trans>
        </p>
      )}
    </section>
  );
}
