// @vitest-environment jsdom
//
// The phase page's card primitive (plan 001 phase 8): every block of the
// mockup is one of these, so the claims are structural — title as an h2, the
// optional `right` slot, and the amber "needs a look" tone — not visual.

import { afterEach, describe, expect, it } from 'vitest';
import { cleanup, render } from '../../test/render';
import { MonoNote, PhaseSection, SectionLabel } from './PhaseSection';

afterEach(cleanup);

describe('PhaseSection', () => {
  it('renders the title as an h2', () => {
    const { getByRole } = render(<PhaseSection title="Overview">body</PhaseSection>);
    const heading = getByRole('heading', { level: 2 });
    expect(heading.textContent).toBe('Overview');
  });

  it('renders the right slot beside the title', () => {
    const { getByText } = render(
      <PhaseSection title="Runs" right={<span>3 runs</span>}>
        body
      </PhaseSection>,
    );
    expect(getByText('3 runs')).not.toBeNull();
  });

  it('renders its children', () => {
    const { getByText } = render(<PhaseSection title="Doc">the body text</PhaseSection>);
    expect(getByText('the body text')).not.toBeNull();
  });

  it('defaults to the plain tone', () => {
    const { container } = render(<PhaseSection title="Overview">body</PhaseSection>);
    const card = container.querySelector('[data-phase-section]');
    expect(card?.getAttribute('data-tone')).toBe('default');
    expect(card?.className).toContain('bg-surface');
    expect(card?.className).toContain('border-line');
  });

  it('renders the amber tone with its label, for a "worth checking" block', () => {
    const { container, getByText } = render(
      <PhaseSection title="Risks" tone="amber" label="Варто перевірити">
        body
      </PhaseSection>,
    );
    const card = container.querySelector('[data-phase-section]');
    expect(card?.getAttribute('data-tone')).toBe('amber');
    expect(card?.className).toContain('bg-[#1f1a12]');
    expect(card?.className).toContain('border-[#5a4421]');
    const label = getByText('Варто перевірити');
    expect(label.className).toContain('uppercase');
  });

  it('renders no label when the amber tone is not asked for one', () => {
    const { container } = render(
      <PhaseSection title="Risks" tone="amber">
        body
      </PhaseSection>,
    );
    expect(container.querySelector('[data-phase-section-label]')).toBeNull();
  });
});

describe('SectionLabel', () => {
  it('renders mono, uppercase, tracked text', () => {
    const { getByText } = render(<SectionLabel>criteria</SectionLabel>);
    const el = getByText('criteria');
    expect(el.className).toContain('font-mono');
    expect(el.className).toContain('uppercase');
  });
});

describe('MonoNote', () => {
  it('renders mono dim text', () => {
    const { getByText } = render(<MonoNote>58k tokens</MonoNote>);
    const el = getByText('58k tokens');
    expect(el.className).toContain('font-mono');
    expect(el.className).toContain('text-ink-dim');
  });
});
