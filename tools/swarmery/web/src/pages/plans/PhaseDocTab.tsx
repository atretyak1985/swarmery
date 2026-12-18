// The Document tab (plan phase 2): the old Edit tab's editor, plus the raw-doc
// viewer that used to sit folded under Criteria — moved here as-is, the tab
// SC-7 (phase 6) gives a table of contents, a collapsed agent prompt and a
// visible stub for an empty Completion Report. A `done` phase retires editing
// (the doc is the record of shipped work) and reads the doc instead.

import { useLingui } from '@lingui/react/macro';
import { Loading } from '../../components/ui';
import { Markdown } from '../../lib/markdown';
import { DocEditor } from './planDetailShell';

export function PhaseDocTab({
  taskId,
  docRelPath,
  docUpdatedAt,
  doc,
  editable,
  onSaved,
}: {
  taskId: number;
  docRelPath: string;
  docUpdatedAt: string | null;
  doc: string | null;
  editable: boolean;
  onSaved: () => void;
}): JSX.Element {
  const { t } = useLingui();
  if (editable) {
    return <DocEditor taskId={taskId} path={docRelPath} version={docUpdatedAt} onSaved={onSaved} />;
  }
  if (doc === null) return <Loading label={t`doc…`} />;
  return <Markdown text={doc} softWrap />;
}
