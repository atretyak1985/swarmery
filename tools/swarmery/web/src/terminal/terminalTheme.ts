// xterm themes that follow the app's light/dark mode and palette. Surface colours
// (background, foreground, cursor, selection) are read from the live CSS tokens
// in index.css so a palette switch recolours the terminal too; the 16 ANSI
// colours are fixed per mode, because a palette hue is not a safe terminal colour
// (the light set is picked to keep >= 4.5:1 on a near-white background).

import type { ITheme } from '@xterm/xterm';
import { useEffect, useState } from 'react';
import type { ResolvedMode } from '../theme/palettes';

/** Token values the terminal surface is built from (CSS colour strings). */
export interface TerminalTokens {
  readonly background: string;
  readonly foreground: string;
  readonly cursor: string;
  readonly selection: string;
}

const FALLBACK_TOKENS: Readonly<Record<ResolvedMode, TerminalTokens>> = {
  dark: { background: '#0e0f12', foreground: '#ece7df', cursor: '#e8a13a', selection: '#30343d' },
  light: { background: '#f7f5f0', foreground: '#201c16', cursor: '#93590c', selection: '#d5cfc0' },
};

type Ansi = Pick<
  ITheme,
  | 'black'
  | 'red'
  | 'green'
  | 'yellow'
  | 'blue'
  | 'magenta'
  | 'cyan'
  | 'white'
  | 'brightBlack'
  | 'brightRed'
  | 'brightGreen'
  | 'brightYellow'
  | 'brightBlue'
  | 'brightMagenta'
  | 'brightCyan'
  | 'brightWhite'
>;

export const ANSI_DARK: Readonly<Ansi> = {
  black: '#0b0d10',
  red: '#e5675f',
  green: '#58c08a',
  yellow: '#e8a13a',
  blue: '#6fa8dc',
  magenta: '#c58be0',
  cyan: '#5cc3c9',
  white: '#d6dae0',
  brightBlack: '#8b8f99',
  brightRed: '#f08a84',
  brightGreen: '#7dd4a5',
  brightYellow: '#f2b95e',
  brightBlue: '#93bfe8',
  brightMagenta: '#d7a8ec',
  brightCyan: '#82d6db',
  brightWhite: '#ffffff',
};

// Each colour is >= 4.5:1 on the light page (#f7f5f0) and on white (pinned by a test).
export const ANSI_LIGHT: Readonly<Ansi> = {
  black: '#201c16',
  red: '#bc3f36',
  green: '#2e7d4f',
  yellow: '#8a5a00',
  blue: '#1f5fa8',
  magenta: '#7b4fa3',
  cyan: '#0b6e75',
  white: '#5a554b',
  brightBlack: '#6e685c',
  brightRed: '#a6322a',
  brightGreen: '#256a42',
  brightYellow: '#7a5000',
  brightBlue: '#1a5190',
  brightMagenta: '#693e8e',
  brightCyan: '#0a5d63',
  brightWhite: '#3a362e',
};

/** The xterm theme for a resolved mode; `tokens` override the fallback surface colours. */
export function getTerminalTheme(mode: ResolvedMode, tokens: TerminalTokens = FALLBACK_TOKENS[mode]): ITheme {
  return {
    background: tokens.background,
    foreground: tokens.foreground,
    cursor: tokens.cursor,
    cursorAccent: tokens.background,
    selectionBackground: tokens.selection,
    ...(mode === 'light' ? ANSI_LIGHT : ANSI_DARK),
  };
}

function token(style: CSSStyleDeclaration, name: string, fallback: string): string {
  const v = style.getPropertyValue(name).trim();
  return v === '' ? fallback : v;
}

/** Reads the live surface tokens off <html>; missing tokens fall back per mode. */
export function readTerminalTokens(mode: ResolvedMode): TerminalTokens {
  const fb = FALLBACK_TOKENS[mode];
  const style = getComputedStyle(document.documentElement);
  return {
    background: token(style, '--color-bg', fb.background),
    foreground: token(style, '--color-ink', fb.foreground),
    cursor: token(style, '--color-brand', fb.cursor),
    selection: token(style, '--color-line-strong', fb.selection),
  };
}

function currentMode(): ResolvedMode {
  return document.documentElement.dataset.mode === 'light' ? 'light' : 'dark';
}

function currentTheme(): ITheme {
  const mode = currentMode();
  return getTerminalTheme(mode, readTerminalTokens(mode));
}

/**
 * The terminal theme for the app's current mode + palette, updated live. It
 * watches the attributes ThemeProvider writes on <html> (rather than the React
 * context) so the tokens are read AFTER the new mode's CSS applies — a child
 * effect runs before the provider's, and would read the previous mode's colours.
 */
export function useTerminalTheme(): ITheme {
  const [theme, setTheme] = useState<ITheme>(currentTheme);
  useEffect(() => {
    const mo = new MutationObserver(() => setTheme(currentTheme()));
    mo.observe(document.documentElement, { attributes: true, attributeFilter: ['data-mode', 'data-palette'] });
    setTheme(currentTheme());
    return () => mo.disconnect();
  }, []);
  return theme;
}
