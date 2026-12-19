// The Document tab (plan phase 2): the old Edit tab's editor, plus the raw-doc
// viewer that used to sit folded under Criteria — moved here as-is, the tab
// SC-7 (phase 6) rebuilds into an outline on the left and the rendered doc on
// the right: the long agent prompt folded into a closed <details>, an empty
// Completion Report shown as a visible stub instead of silently vanishing,
// and an `edit` button that opens the same editor this tab used to show
// outright. A `done` phase retires editing (the doc is the record of shipped
// work) and never shows that button.

import { Trans, useLingui } from '@lingui/react/macro';
import { useState } from 'react';
import { Loading } from '../../components/ui';
import { InlineMarkdown, Markdown } from '../../lib/markdown';
import { outline, splitSections } from './docOutline';
import type { PhaseTab } from './PhasePanel';
import { DocEditor } from './planDetailShell';

// Doc structure markers, matched against the phase doc's own (always-English)
// `## ` heading text — not user-facing prose to translate.
// i18n-ignore
const PROMPT_HEADING = 'Copy-paste Agent Prompt';
// i18n-ignore
const REPORT_HEADING = 'Completion Report';
// i18n-ignore
const CRITERIA_HEADING = 'Acceptance Criteria';

/** A header row such as `**Repo:** \`swarmery\` · **Depends on:** 2` as a row
 * of chips — one per `**label:** value` segment — instead of raw `**`. A line
 * that is not entirely made of such segments (prose, or the bare `Status:
 * Blocked` line) renders as ordinary markdown. */
function MetaLine({ line }: { line: string }): JSX.Element {
  const segments = line.split(' · ').map((part) => {
    const m = /^\*\*([^*]+):\*\*\s*(.*)$/.exec(part.trim());
    return m === null ? null : { label: m[1] ?? '', value: m[2] ?? '' };
  });
  if (segments.length > 0 && segments.every((s) => s !== null)) {
    return (
      <div className="mb-1.5 flex flex-wrap items-center gap-1.5">
        {segments.map((s, i) => (
          <span
            key={`${s?.label ?? ''}-${String(i)}`}
            className="rounded-full border border-line bg-surface2 px-2 py-0.5 text-[11px] text-ink-2"
          >
            <span className="text-ink-faint">{s?.label}:</span> <InlineMarkdown text={s?.value ?? ''} />
          </span>
        ))}
      </div>
    );
  }
  if (line.trim() === '') return <></>;
  return <Markdown text={line} softWrap />;
}

export function PhaseDocTab({
  taskId,
  docRelPath,
  docUpdatedAt,
  doc,
  editable,
  onSaved,
  onTab,
}: {
  taskId: number;
  docRelPath: string;
  docUpdatedAt: string | null;
  doc: string | null;
  editable: boolean;
  onSaved: () => void;
  /** Lets the Acceptance Criteria section act as a one-line switch to the
   * Criteria tab instead of repeating that tab's own content here. */
  onTab: (tab: PhaseTab) => void;
}): JSX.Element {
  const { t } = useLingui();
  const [editing, setEditing] = useState(false);

  if (editing) {
    return (
      <DocEditor
        taskId={taskId}
        path={docRelPath}
        version={docUpdatedAt}
        onSaved={() => {
          onSaved();
          setEditing(false);
        }}
      />
    );
  }
  if (doc === null) return <Loading label={t`doc…`} />;

  const toc = outline(doc);
  const sections = splitSections(doc);
  const firstHeadingLine = doc.split('\n').findIndex((l) => /^##\s+/.test(l));
  const preambleLines = firstHeadingLine < 0 ? doc.split('\n') : doc.split('\n').slice(0, firstHeadingLine);

  return (
    <div className="flex flex-col gap-4 sm:flex-row sm:gap-6">
      <nav aria-label={t`document outline`} className="shrink-0 space-y-0.5 text-[12px] sm:w-44 sm:border-r sm:border-line sm:pr-4">
        {toc.map((entry) => (
          <a
            key={entry.anchor}
            href={`#${entry.anchor}`}
            className="flex items-center justify-between gap-2 rounded px-1.5 py-1 text-ink-2 hover:bg-surface2 hover:text-ink"
          >
            <span className="truncate">{entry.heading}</span>
            {entry.note !== '' && <span className="shrink-0 font-mono text-[10px] text-ink-faint">{entry.note}</span>}
          </a>
        ))}
      </nav>
      <div className="min-w-0 flex-1">
        {editable && (
          <button
            type="button"
            onClick={() => setEditing(true)}
            className="mb-3 rounded border border-line px-2 py-1 text-[11px] text-ink-2 hover:bg-surface2 hover:text-ink"
          >
            <Trans>edit</Trans>
          </button>
        )}
        {preambleLines.map((line, i) => (
          <MetaLine key={`preamble-${String(i)}`} line={line} />
        ))}
        {sections.map((s) => (
          <div key={s.anchor} id={s.anchor} className="mt-4">
            {s.heading === PROMPT_HEADING ? (
              <details>
                <summary className="cursor-pointer font-semibold text-[13px] text-ink">{s.heading}</summary>
                <Markdown text={s.body} softWrap anchors />
              </details>
            ) : s.heading === REPORT_HEADING && s.body.trim() === '' ? (
              <>
                <h2 className="mb-1.5 font-semibold text-[13px] text-ink">{s.heading}</h2>
                <p className="rounded border border-dashed border-line px-3 py-2 text-ink-faint">
                  <Trans>still empty…</Trans>
                </p>
              </>
            ) : s.heading === CRITERIA_HEADING ? (
              <button type="button" onClick={() => onTab('criteria')} className="font-semibold text-[13px] text-brand hover:underline">
                {s.heading} →
              </button>
            ) : (
              <>
                <h2 className="mb-1.5 font-semibold text-[13px] text-ink">{s.heading}</h2>
                <Markdown text={s.body} softWrap anchors />
              </>
            )}
          </div>
        ))}
      </div>
    </div>
  );
}
