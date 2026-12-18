// The Runs tab (plan phase 2, D-4): the old Review tab's body — which was
// already empty, the state block's own `detail` half (above every tab body)
// carries the run list and the review ledger. Moved as-is: this tab renders
// nothing of its own; `PhaseDetailPanel` passes `detail={activeTab === 'runs'}`
// to `PhaseStateBlock` so its content unfolds exactly when this tab is active.
// Phase 4 gives the tab a body of its own (the timeline, the run table).

export function PhaseRunsTab(): null {
  return null;
}
