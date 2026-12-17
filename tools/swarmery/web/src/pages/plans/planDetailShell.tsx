// What the phase and plan detail panels share: the shell, the tab bar, the doc editor
// and the parse of a doc's acceptance criteria.

import { Trans, useLingui } from '@lingui/react/macro';
import { type ReactNode, useCallback, useEffect, useRef, useState } from 'react';
import { Link, type BlockerFunction, useBlocker } from 'react-router-dom';
import { fetchPlanDoc, savePlanDoc } from '../../api';
import { Loading } from '../../components/ui';

/** One acceptance checkbox: its 0-based SOURCE line (what the PATCH endpoint
 * addresses), tick state and label. */
export interface Check {
  line: number;
  text: string;
  done: boolean;
}

/** Acceptance-criteria checkbox lines of a markdown doc, in order. The line
 * index is what makes the list toggleable — togglePlanCheckbox rewrites that
 * exact `- [ ]`↔`- [x]` line. */
export function extractChecks(md: string): Check[] {
  const out: Check[] = [];
  // Fence rules mirror internal/mdfence.ForEachLine, the walker behind the
  // daemon's CountCheckboxes: a line of 3+ backticks or tildes (at most 3
  // spaces in) opens a fence; only the same character, at least as long,
  // closes it; an unclosed fence hides the rest. A checkbox quoted in a fence is
  // an example, and counting it would put the list out of step with the index.
  let fenceChar = '';
  let fenceLen = 0;
  md.split('\n').forEach((raw, i) => {
    const fence = /^ {0,3}(`{3,}|~{3,})/.exec(raw)?.[1];
    if (fence !== undefined) {
      if (fenceLen === 0) [fenceChar, fenceLen] = [fence[0] ?? '', fence.length];
      else if (fence[0] === fenceChar && fence.length >= fenceLen) [fenceChar, fenceLen] = ['', 0];
      return;
    }
    if (fenceLen > 0) return;
    const m = /^\s*[-*]\s+\[( |x)\]\s+(.*)$/i.exec(raw);
    if (m !== null) out.push({ line: i, done: (m[1] ?? '').toLowerCase() === 'x', text: m[2] ?? '' });
  });
  return out;
}


/** Shell of the inline detail panel: an identity header, an optional tab bar
 * and the body — full column width (the parent column owns the scroll), so
 * plan docs and completion reports read as prose instead of a 360px rail. The
 * back control lives outside, above the panel (see BackToPhases). */
export function DetailShell({
  ariaLabel,
  header,
  tabBar,
  children,
}: {
  ariaLabel: string;
  header: ReactNode;
  tabBar?: ReactNode;
  children: ReactNode;
}): JSX.Element {
  return (
    <section
      aria-label={ariaLabel}
      className="overflow-hidden rounded-xl border border-line bg-surface"
    >
      <div className="border-b border-line px-4 pt-3 pb-3">{header}</div>
      {tabBar}
      <div className="px-4 py-3 text-[13px] leading-relaxed">{children}</div>
    </section>
  );
}

/** The shared tab bar of both detail panels. With `hrefFor` each tab is a real
 * link (its click navigates, `onTab` is not called as well). */
export function DetailTabs<T extends string>({
  label,
  tabs,
  active,
  onTab,
  hrefFor,
}: {
  label: string;
  tabs: { id: T; label: string }[];
  active: T;
  onTab: (tab: T) => void;
  hrefFor?: ((tab: T) => string) | undefined;
}): JSX.Element {
  return (
    <div
      className="flex shrink-0 flex-wrap gap-0.5 border-b border-line px-4"
      role="tablist"
      aria-label={label}
    >
      {tabs.map((tab) => {
        const className = `-mb-px shrink-0 border-b-2 px-3 py-[8px] text-[12.5px] font-medium whitespace-nowrap transition-colors ${
          active === tab.id ? 'border-brand text-brand' : 'border-transparent text-ink-dim hover:text-ink'
        }`;
        return hrefFor !== undefined ? (
          <Link key={tab.id} to={hrefFor(tab.id)} role="tab" aria-selected={active === tab.id} className={className}>
            {tab.label}
          </Link>
        ) : (
          <button
            key={tab.id}
            type="button"
            role="tab"
            aria-selected={active === tab.id}
            onClick={() => onTab(tab.id)}
            className={className}
          >
            {tab.label}
          </button>
        );
      })}
    </div>
  );
}

/** Where a DocEditor reads and writes its doc when it is not a saved plan's
 * (Files mode over another source). `save` answers with the stored text. */
export interface DocEditorIO {
  load: () => Promise<{ content: string }>;
  save: (content: string) => Promise<{ content: string; backup?: string }>;
}

/** Inline raw-markdown editor — the Edit tab of the phase panel and the Edit
 * view of Files mode. Loads the doc itself, PUTs on Save (the daemon writes a
 * timestamped backup), and tells the page to refetch so the rollup follows.
 * Replaces the doc modal. With `io` it reads and writes through that instead
 * of the plan docs endpoint. */
export function DocEditor({
  taskId,
  io,
  path,
  version,
  onSaved,
  onDirtyChange,
}: {
  path: string;
  /** Bumps to re-fetch when the doc changed server-side. */
  version: string | null;
  onSaved: () => void;
  /** Told whenever the draft starts or stops differing from the saved text. */
  onDirtyChange?: ((dirty: boolean) => void) | undefined;
} & ({ taskId: number; io?: undefined } | { taskId?: undefined; io: DocEditorIO })): JSX.Element {
  const { t } = useLingui();
  const [content, setContent] = useState<string | null>(null);
  const [draft, setDraft] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [note, setNote] = useState<string | null>(null);

  // The latest io: a caller may build it inline, and it must not re-fetch.
  const ioRef = useRef(io);
  ioRef.current = io;
  useEffect(() => {
    let alive = true;
    setContent(null);
    setError(null);
    setNote(null);
    const load = ioRef.current?.load ?? (() => fetchPlanDoc(taskId ?? 0, path));
    load()
      .then((d) => {
        if (!alive) return;
        setContent(d.content);
        setDraft(d.content);
      })
      .catch((e: unknown) => {
        if (alive) setError(e instanceof Error ? e.message : String(e));
      });
    return () => {
      alive = false;
    };
  }, [taskId, path, version]);

  const save = (): void => {
    setSaving(true);
    setError(null);
    const write = ioRef.current?.save ?? ((text: string) => savePlanDoc(taskId ?? 0, path, text));
    write(draft)
      .then((doc) => {
        setContent(doc.content);
        setDraft(doc.content);
        setNote(doc.backup !== undefined ? t`saved · backup written` : t`saved`);
        onSaved();
      })
      .catch((e: unknown) => setError(e instanceof Error ? e.message : String(e)))
      .finally(() => setSaving(false));
  };

  // Unsaved work cannot be lost without a prompt (SC-12). In-app navigation —
  // Back, a tab, a plan link — that would leave this location is blocked and
  // confirmed; a reload or a closed tab gets the native beforeunload prompt
  // (the pages/Memory.tsx idiom).
  const unsaved = content !== null && draft !== content;
  const dirtyChangeRef = useRef(onDirtyChange);
  dirtyChangeRef.current = onDirtyChange;
  useEffect(() => {
    dirtyChangeRef.current?.(unsaved);
  }, [unsaved]);
  const shouldBlock = useCallback<BlockerFunction>(
    ({ currentLocation, nextLocation }) =>
      unsaved &&
      `${currentLocation.pathname}${currentLocation.search}` !== `${nextLocation.pathname}${nextLocation.search}`,
    [unsaved],
  );
  const blocker = useBlocker(shouldBlock);
  useEffect(() => {
    if (blocker.state !== 'blocked') return;
    if (window.confirm(t`Discard unsaved changes to ${path}?`)) blocker.proceed();
    else blocker.reset();
  }, [blocker, path, t]);
  const unsavedRef = useRef(unsaved);
  unsavedRef.current = unsaved;
  useEffect(() => {
    const onBeforeUnload = (e: BeforeUnloadEvent): void => {
      if (unsavedRef.current) {
        e.preventDefault();
        e.returnValue = '';
      }
    };
    window.addEventListener('beforeunload', onBeforeUnload);
    return () => window.removeEventListener('beforeunload', onBeforeUnload);
  }, []);

  if (content === null && error === null) return <Loading label={t`doc…`} />;
  const dirty = draft !== content;

  return (
    <div className="space-y-2">
      <div className="font-mono text-[10px] text-ink-faint">{path}</div>
      {error !== null && (
        <div
          role="alert"
          className="rounded-md border border-red/40 bg-red/10 px-2.5 py-1.5 font-mono text-[11px] text-red"
        >
          {error}
        </div>
      )}
      {note !== null && !dirty && (
        <div className="rounded-md border border-green/30 bg-green/10 px-2.5 py-1.5 font-mono text-[11px] text-green">
          {note}
        </div>
      )}
      <textarea
        value={draft}
        onChange={(e) => setDraft(e.target.value)}
        spellCheck={false}
        aria-label={t`plan doc source`}
        className="min-h-[460px] w-full resize-y rounded-lg border border-line bg-field px-3.5 py-3 font-mono text-[12.5px] leading-relaxed text-ink outline-none focus:border-ink-dim"
      />
      <div className="flex items-center justify-end gap-2">
        <button
          type="button"
          disabled={!dirty || saving}
          onClick={() => setDraft(content ?? '')}
          className="rounded-md border border-line px-3 py-1.5 font-mono text-[11px] text-ink-dim transition-colors hover:text-ink disabled:cursor-not-allowed disabled:text-ink-faint focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-brand"
        >
          <Trans>revert</Trans>
        </button>
        <button
          type="button"
          disabled={!dirty || saving}
          onClick={save}
          className="rounded-md border border-line-strong bg-surface2 px-3 py-1.5 font-mono text-[11px] text-brand transition-colors hover:bg-surface2/70 disabled:cursor-not-allowed disabled:text-ink-faint focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-brand"
        >
          {saving ? t`saving…` : t`Save`}
        </button>
      </div>
    </div>
  );
}
