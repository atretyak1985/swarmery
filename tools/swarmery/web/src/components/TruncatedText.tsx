// One line of text that never wraps: whatever does not fit ends in an ellipsis,
// and only then does the element carry a `data-tip` with the full text, so the
// app-wide <TooltipLayer> shows it on hover/focus. Text that fits gets no tip —
// a tooltip repeating what is already visible is noise.

import { useLayoutEffect, useRef, useState } from 'react';

export function TruncatedText({
  text,
  className = '',
  mono = false,
}: {
  text: string;
  className?: string;
  /** Render the tip in monospace (paths, ids, commands). */
  mono?: boolean;
}): JSX.Element {
  const ref = useRef<HTMLSpanElement>(null);
  const [overflows, setOverflows] = useState(false);

  useLayoutEffect(() => {
    const el = ref.current;
    if (el === null) return undefined;
    const measure = (): void => {
      setOverflows(el.scrollWidth > el.clientWidth);
    };
    measure();
    if (typeof ResizeObserver === 'undefined') return undefined;
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    return () => {
      ro.disconnect();
    };
  }, [text]);

  return (
    <span
      ref={ref}
      className={`block min-w-0 truncate ${className}`}
      data-tip={overflows ? text : undefined}
      data-tip-mono={overflows && mono ? '' : undefined}
    >
      {text}
    </span>
  );
}
