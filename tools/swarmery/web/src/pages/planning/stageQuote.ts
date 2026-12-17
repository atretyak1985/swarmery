// A fragment of a plan file quoted into the remark of a review stop: the
// operator selects text in the open file and the remark gets it as a markdown
// quote that names its file, so the planner knows exactly what the remark is
// about without the operator retelling it.

/** A quote longer than this is cut (with an ellipsis): the remark goes to the
 * planner whole, and the server caps it. */
export const MAX_QUOTE_CHARS = 1000;

export interface StageQuote {
  path: string;
  text: string;
}

/** `> line` for every line of the fragment, then `— <path>`, then a newline. */
export function formatQuote(q: StageQuote): string {
  let text = q.text.replace(/\r\n?/g, '\n').trim();
  if (text.length > MAX_QUOTE_CHARS) text = `${text.slice(0, MAX_QUOTE_CHARS).trimEnd()}…`;
  const lines = text.split('\n').map((l) => (l === '' ? '>' : `> ${l}`));
  return `${lines.join('\n')}\n— ${q.path}\n`;
}

/** The remark with the quote added at its end, after a blank line; an empty
 * remark becomes the quote alone. */
export function appendQuote(remark: string, q: StageQuote): string {
  const head = remark.trimEnd();
  return head === '' ? formatQuote(q) : `${head}\n\n${formatQuote(q)}`;
}
