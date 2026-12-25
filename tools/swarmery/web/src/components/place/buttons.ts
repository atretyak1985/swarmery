// The buttons of a detail's header and of the cards under it: one height, one type
// size, sentence case. Amber is not a button colour, it marks what waits on the
// operator: only BTN_ANSWER, the button that answers it, carries it.

const BASE =
  'inline-flex h-8 shrink-0 cursor-pointer items-center justify-center gap-1.5 rounded-lg border px-3 text-[13px] leading-none font-medium whitespace-nowrap transition-colors disabled:cursor-not-allowed disabled:opacity-50';

/** An ordinary action. */
export const BTN = `${BASE} border-line-strong bg-surface text-ink hover:border-ink-faint`;
/** The one thing to do next, when it is the operator's to start. */
export const BTN_MAIN = `${BASE} border-ink bg-ink text-bg hover:opacity-90`;
/** Stops or removes something. */
export const BTN_STOP = `${BASE} border-red bg-surface text-red hover:bg-red-bg`;
/** Answers what is waiting on the operator. */
export const BTN_ANSWER = `${BASE} border-brand bg-brand font-semibold text-bg hover:opacity-90`;
