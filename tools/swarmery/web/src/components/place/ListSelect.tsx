// Which slice of a list shows, beside its filter field: a native select, so the
// phone gets its own picker and the keyboard works as everywhere. The closed control
// reads `active 3`; a slice with nothing in it says so without a number.

import { Chevron } from '../Chevron';

export interface ListSlice<T extends string = string> {
  id: T;
  label: string;
  count?: number | undefined;
}

export function ListSelect<T extends string>({
  slices,
  value,
  onChange,
  ariaLabel,
}: {
  slices: readonly ListSlice<T>[];
  value: T;
  onChange: (id: T) => void;
  ariaLabel: string;
}): JSX.Element {
  const text = (s: ListSlice<T>): string => ((s.count ?? 0) > 0 ? `${s.label} ${String(s.count)}` : s.label);
  const current = slices.find((s) => s.id === value);
  return (
    <span className="relative inline-flex h-7 shrink-0 items-center gap-1.5 rounded-md border border-line-strong bg-surface px-[9px] font-mono text-[11px] leading-[normal] whitespace-nowrap text-ink transition-colors focus-within:outline focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-brand hover:border-ink-faint">
      {/* The label sizes the control to the slice on screen; the select covers it. */}
      <span aria-hidden="true">{current === undefined ? '' : text(current)}</span>
      <span aria-hidden="true" className="text-ink-dim">
        <Chevron open />
      </span>
      <select
        aria-label={ariaLabel}
        value={value}
        onChange={(e) => onChange(e.target.value as T)}
        className="absolute inset-0 h-full w-full cursor-pointer appearance-none opacity-0"
      >
        {slices.map((s) => (
          <option key={s.id} value={s.id}>
            {text(s)}
          </option>
        ))}
      </select>
    </span>
  );
}
