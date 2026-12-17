// Files mode's open files, one tab each, over the file pane. The Code place's
// tab strip, reused as it is: × or a middle click closes a tab, Delete closes
// the focused one. The state is usePlanFiles'.

import { FileTabs } from '../../code/FileTabs';

export interface PlanFileTabsProps {
  open: readonly string[];
  active: string | null;
  onActivate: (path: string) => void;
  onClose: (path: string) => void;
}

export function PlanFileTabs({ open, active, onActivate, onClose }: PlanFileTabsProps): JSX.Element | null {
  return <FileTabs tabs={open} active={active} onActivate={onActivate} onClose={onClose} />;
}
