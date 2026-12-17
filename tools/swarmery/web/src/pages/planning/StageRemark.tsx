// The remark of a review stop: what the operator sends back with "Return".
// Quotes from the open file land here (StageReview appends them); after a
// quote the caret moves past it, so typing continues under the quote.

import { useLingui } from '@lingui/react/macro';
import { useLayoutEffect, useRef } from 'react';

export function StageRemark({
  value,
  onChange,
  disabled,
  caretAt,
}: {
  value: string;
  onChange: (next: string) => void;
  disabled: boolean;
  /** Bumped by the parent after a quote: put the caret at the end and focus. */
  caretAt: number;
}): JSX.Element {
  const { t } = useLingui();
  const ref = useRef<HTMLTextAreaElement>(null);
  useLayoutEffect(() => {
    if (caretAt === 0) return;
    const el = ref.current;
    if (el === null) return;
    el.focus();
    el.setSelectionRange(el.value.length, el.value.length);
    el.scrollTop = el.scrollHeight;
  }, [caretAt]);

  return (
    <textarea
      ref={ref}
      value={value}
      disabled={disabled}
      onChange={(e) => onChange(e.target.value)}
      rows={4}
      aria-label={t`remark for the planner`}
      placeholder={t`what should the planner change? select text in a file and quote it`}
      className="w-full resize-y rounded-lg border border-line bg-field px-2.5 py-2 font-mono text-[11.5px] leading-relaxed text-ink outline-none transition-colors placeholder:text-ink-faint focus:border-brand/50 disabled:opacity-60"
    />
  );
}
