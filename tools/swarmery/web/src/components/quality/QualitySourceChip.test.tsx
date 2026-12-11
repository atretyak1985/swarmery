// @vitest-environment jsdom
//
// The one chip for "where this level comes from" (proportional quality gates,
// phase 9): one case per source the daemon stamps (quality.Source*), each with
// its words — a chip carries text, never colour alone.

import { afterEach, describe, expect, it } from 'vitest';
import { cleanup, render, screen } from '../../test/render';
import { QualitySourceChip, qualitySourceLabel } from './QualitySourceChip';

afterEach(cleanup);

describe('QualitySourceChip', () => {
  it.each([
    ['header', null, 'header'],
    ['project', null, 'project floor'],
    ['auto', 'S', 'auto (band S)'],
    ['auto', 'XL', 'auto (band XL)'],
    ['default', null, 'default'],
    ['disabled', null, 'disabled globally'],
  ])('source %s (band %s) reads "%s"', (source, band, text) => {
    render(<QualitySourceChip source={source} band={band} />);
    const chip = screen.getByTestId('quality-source');
    expect(chip.textContent).toBe(text);
    expect(qualitySourceLabel(source, band)).toBe(text);
  });

  it('says auto without a band when the phase has no prior forecast', () => {
    render(<QualitySourceChip source="auto" band={null} />);
    expect(screen.getByTestId('quality-source').textContent).toBe('auto');
  });

  it('carries the settings registry sources too, for its Daemon page', () => {
    expect(qualitySourceLabel('stored', null)).toBe('stored');
    expect(qualitySourceLabel('env', null)).toBe('env');
  });

  it('shows an unknown source verbatim instead of guessing', () => {
    render(<QualitySourceChip source="later-source" />);
    expect(screen.getByTestId('quality-source').textContent).toBe('later-source');
  });
});
