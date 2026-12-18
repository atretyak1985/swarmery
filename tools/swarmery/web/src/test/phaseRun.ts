// The step a test takes after pressing a phase's run button: the dialog asks how
// the phase should run (pages/plans/PhaseRunModal.tsx), and these tests are about
// the plain run the button used to start at once.

import { fireEvent, screen, within } from './render';

/** Picks "plain run" in the open phase-run dialog and confirms it. */
export function confirmPlainRun(): void {
  const dialog = screen.getByRole('dialog', { name: 'How should this phase run?' });
  fireEvent.click(within(dialog).getByRole('radio', { name: /plain run/ }));
  fireEvent.click(within(dialog).getByRole('button', { name: '▶ Run' }));
}
