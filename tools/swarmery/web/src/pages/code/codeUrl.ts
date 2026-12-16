// The Code place's URL is its selection: `?root=` is the root id the tree
// shows, `?file=` the root-relative path of the selected file. Nothing else
// (expanded folders, the tree width) goes in the URL.

export interface CodeSelection {
  root?: string;
  file?: string;
}

function params(search: string | URLSearchParams): URLSearchParams {
  return new URLSearchParams(search);
}

/** The selection named in a query string; empty values read as absent. */
export function readCodeUrl(search: string | URLSearchParams): CodeSelection {
  const q = params(search);
  const out: CodeSelection = {};
  const root = q.get('root');
  const file = q.get('file');
  if (root !== null && root !== '') out.root = root;
  if (file !== null && file !== '') out.file = file;
  return out;
}

/** `search` with root/file set to `sel` (an absent value drops the key); other keys kept. */
export function writeCodeUrl(
  search: string | URLSearchParams,
  sel: { root?: string | undefined; file?: string | undefined },
): URLSearchParams {
  const q = params(search);
  for (const key of ['root', 'file'] as const) {
    const v = sel[key];
    if (v === undefined || v === '') q.delete(key);
    else q.set(key, v);
  }
  return q;
}
