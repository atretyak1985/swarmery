// The text a `[MANUAL]` command's copy button puts on the clipboard (plan 102,
// AD-7, SC-6): a subshell that enters the prepared check checkout first, so the
// command runs there from any directory and the operator's terminal stays put.
// For POSIX shells (bash, zsh); fish is not covered.

/** The two paths of a prepared checkout the text needs. */
export interface CheckoutPaths {
  path: string;
  /** The repository the checkout belongs to — a command naming it as a path
   *  prefix is pointed at the checkout instead. */
  repoRoot: string;
}

/** `s` single-quoted for a POSIX shell, a quote inside written as `'\''`. */
export function shellQuote(s: string): string {
  return `'${s.replaceAll("'", "'\\''")}'`;
}

function escapeRe(s: string): string {
  return s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

/** `(cd '<path>' && <command>)`, with every whole-path `repoRoot` prefix in the
 *  command replaced by the checkout's path. */
export function checkCommand(command: string, checkout: CheckoutPaths): string {
  const root = checkout.repoRoot.replace(/\/+$/, '');
  let body = command;
  if (root !== '') {
    const re = new RegExp(`(^|[\\s'"=:])${escapeRe(root)}(?=$|[/\\s'":;)])`, 'g');
    body = command.replace(re, (_m, lead: string) => `${lead}${checkout.path}`);
  }
  return `(cd ${shellQuote(checkout.path)} && ${body})`;
}
