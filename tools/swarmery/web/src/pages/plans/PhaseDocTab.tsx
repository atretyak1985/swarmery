// The Document tab (plan phase 2): the old Edit tab's editor, plus the raw-doc
// viewer that used to sit folded under Criteria — moved here as-is, the tab
// SC-7 (phase 6) rebuilds into an outline on the left and the rendered doc on
// the right: the long agent prompt folded into a closed <details>, an empty
// Completion Report shown as a visible stub instead of silently vanishing,
// and an `edit` button that opens the same editor this tab used to show
// outright. A `done` phase retires editing (the doc is the record of shipped
// work) and never shows that button. Phase 14 (SC-15) matches the mockup
// pixel-for-pixel: the outline becomes a "Contents" card naming the doc file
// and its age, the article card's top row collapses the doc's metadata down
// to just Covers/Depends on next to the edit button, the acceptance-criteria
// section is one counted button (never raw `[x]` text), and the prompt's
// closed <details> summary carries its line count.

import { plural } from '@lingui/core/macro';
import { Trans, useLingui } from '@lingui/react/macro';
import { useState } from 'react';
import { Loading } from '../../components/ui';
import { fmtAgo } from '../../lib/format';
import { Markdown } from '../../lib/markdown';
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

/** Doc headings vary in case between authors (`Acceptance criteria` in older
 *  docs, `Acceptance Criteria` in the planner's): match them case-blind. */
function isHeading(heading: string, marker: string): boolean {
  return heading.trim().toLowerCase() === marker.toLowerCase();
}

const H2_CLASS = 'mb-1.5 text-[18px] font-semibold text-ink';

/** Reads a `**label:** value` segment out of the doc's preamble lines (split
 * on ` · ` the same way the old MetaLine chips were), wherever it sits —
 * `Depends on` usually shares its line with `Repo`/`Estimate`, which the
 * mockup's top meta row drops entirely. */
function metaValue(lines: string[], label: string): string | null {
  const re = new RegExp(`^\\*\\*${label}:\\*\\*\\s*(.*)$`);
  for (const line of lines) {
    for (const part of line.split(' · ')) {
      const m = re.exec(part.trim());
      if (m !== null) return (m[1] ?? '').trim();
    }
  }
  return null;
}

/** Lines of the Copy-paste Agent Prompt section's actual content, the fence
 * markers themselves not counted — the mockup's summary count ("64 рядки"). */
function countPromptLines(body: string): number {
  const lines = body.trim().split('\n');
  const isFence = (l: string | undefined): boolean => /^ {0,3}(`{3,}|~{3,})/.test(l ?? '');
  const content = lines.length > 1 && isFence(lines[0]) && isFence(lines[lines.length - 1]) ? lines.slice(1, -1) : lines;
  return content.length;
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
  const covers = metaValue(preambleLines, 'Covers');
  const dependsOn = metaValue(preambleLines, 'Depends on');
  const metaRow = [covers !== null ? `Covers: ${covers}` : null, dependsOn !== null ? `Depends on: ${dependsOn}` : null]
    .filter((v): v is string => v !== null)
    .join(' · ');
  const fileName = docRelPath.split('/').pop() ?? docRelPath;

  const critNote = toc.find((e) => isHeading(e.heading, CRITERIA_HEADING))?.note ?? '';
  const [critDoneStr, critTotalStr] = critNote.split('/');
  const critDone = Number(critDoneStr ?? 0);
  const critTotal = Number(critTotalStr ?? 0);

  return (
    <div className="flex flex-wrap items-start gap-5">
      <nav
        aria-label={t`document outline`}
        className="flex min-w-0 flex-[1_1_220px] flex-col gap-1 rounded-xl border border-line bg-surface px-[18px] py-4 text-[12px]"
      >
        <span className="pb-1.5 font-mono text-[11px] uppercase tracking-[0.1em] text-ink-2">
          <Trans>Contents</Trans>
        </span>
        {toc.map((entry) => (
          <a
            key={entry.anchor}
            href={`#${entry.anchor}`}
            className="flex items-center justify-between gap-2 rounded px-1.5 py-1 text-[13.5px] text-ink-2 hover:bg-surface2 hover:text-ink"
          >
            <span className="truncate">{entry.heading}</span>
            {entry.note !== '' && <span className="shrink-0 font-mono text-[11px] text-ink-faint">{entry.note}</span>}
          </a>
        ))}
        <span className="pt-2 font-mono text-[11px] text-ink-faint">
          {fileName}
          {docUpdatedAt !== null ? ` · ${t`changed ${fmtAgo(docUpdatedAt)}`}` : ''}
        </span>
      </nav>
      <article className="flex min-w-0 flex-[3_1_560px] flex-col gap-3.5 rounded-xl border border-line bg-surface px-7 py-6">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <span className="font-mono text-[12px] text-ink-dim">{metaRow}</span>
          {editable && (
            <button
              type="button"
              onClick={() => setEditing(true)}
              className="rounded-lg border border-line-strong px-3.5 py-2 font-mono text-[12px] text-ink hover:bg-surface2"
            >
              <Trans>edit</Trans>
            </button>
          )}
        </div>
        {sections.map((s) => (
          <div key={s.anchor} id={s.anchor}>
            {isHeading(s.heading, PROMPT_HEADING) ? (
              <>
                <h2 className={H2_CLASS}>{s.heading}</h2>
                <details className="rounded-lg border border-line bg-bg px-3.5 py-2.5">
                  <summary className="cursor-pointer font-mono text-[12.5px] text-ink-2">
                    <Trans>show prompt · {plural(countPromptLines(s.body), { one: '# line', other: '# lines' })}</Trans>
                  </summary>
                  <Markdown text={s.body} softWrap anchors />
                </details>
              </>
            ) : isHeading(s.heading, REPORT_HEADING) && s.body.trim() === '' ? (
              <>
                <h2 className={H2_CLASS}>{s.heading}</h2>
                <p className="rounded-lg border border-dashed border-line px-4 py-3 text-[13.5px] leading-relaxed text-ink-faint">
                  <Trans>
                    still empty. The executor fills this section when it closes the last criterion, and then it appears on the Overview
                    tab.
                  </Trans>
                </p>
              </>
            ) : isHeading(s.heading, CRITERIA_HEADING) ? (
              <>
                <h2 className={H2_CLASS}>{s.heading}</h2>
                <button
                  type="button"
                  onClick={() => onTab('criteria')}
                  className="self-start rounded-lg border border-line-strong bg-surface2 px-3.5 py-2 font-mono text-[12px] text-brand"
                >
                  <Trans>
                    {critTotal} criteria, {critDone} done · open tab →
                  </Trans>
                </button>
              </>
            ) : (
              <>
                <h2 className={H2_CLASS}>{s.heading}</h2>
                <Markdown text={s.body} softWrap anchors />
              </>
            )}
          </div>
        ))}
      </article>
    </div>
  );
}
