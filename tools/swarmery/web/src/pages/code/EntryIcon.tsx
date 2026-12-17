// The 16 px icon in front of every row of the Code place's tree: a folder, or a
// file mark picked from the entry's name.
//
// The icons are thin outlines, the way an IDE's project tree draws them: folders
// and plain files in the text grey, a known file type in its own hue. Every icon
// draws in currentColor and takes its hue from a theme token, so the set follows
// the light and dark themes. Badge letters are always two
// characters: a row's git status is a lone letter (A/M/D/U/R) and the two must
// never read alike.

import type { SourceEntry } from '../../api/types';

type Glyph =
  | 'folder'
  | 'doc'
  | 'badge'
  | 'braces'
  | 'tags'
  | 'atom'
  | 'terminal'
  | 'config'
  | 'image'
  | 'lock'
  | 'ignore'
  | 'link';

interface IconSpec {
  glyph: Glyph;
  /** Tailwind text colour class: the icon's hue. */
  tone: string;
  /** The two letters of a `badge`. */
  label?: string;
}

const GREY = 'text-ink-3';
const DOC: IconSpec = { glyph: 'doc', tone: GREY };

const badge = (label: string, tone: string): IconSpec => ({ glyph: 'badge', tone, label });

/** Whole file names that say more than their extension does. */
const BY_NAME: Readonly<Record<string, IconSpec>> = {
  makefile: { glyph: 'terminal', tone: 'text-amber' },
  dockerfile: badge('DK', 'text-blue'),
  license: DOC,
  'go.mod': badge('GO', 'text-blue'),
  'go.sum': badge('GO', GREY),
  '.gitignore': { glyph: 'ignore', tone: GREY },
  '.dockerignore': { glyph: 'ignore', tone: GREY },
  '.npmignore': { glyph: 'ignore', tone: GREY },
  '.eslintignore': { glyph: 'ignore', tone: GREY },
  '.prettierignore': { glyph: 'ignore', tone: GREY },
};

const BY_EXT: Readonly<Record<string, IconSpec>> = {
  ts: badge('TS', 'text-blue'),
  mts: badge('TS', 'text-blue'),
  cts: badge('TS', 'text-blue'),
  tsx: { glyph: 'atom', tone: 'text-blue' },
  js: badge('JS', 'text-amber'),
  mjs: badge('JS', 'text-amber'),
  cjs: badge('JS', 'text-amber'),
  jsx: { glyph: 'atom', tone: 'text-amber' },
  go: badge('GO', 'text-blue'),
  py: badge('PY', 'text-amber'),
  rs: badge('RS', 'text-red'),
  rb: badge('RB', 'text-red'),
  java: badge('JV', 'text-red'),
  kt: badge('KT', 'text-purple'),
  swift: badge('SW', 'text-red'),
  c: badge('C·', 'text-blue'),
  h: badge('H·', 'text-purple'),
  cpp: badge('C+', 'text-blue'),
  cs: badge('C#', 'text-green'),
  php: badge('PH', 'text-purple'),
  sql: badge('SQ', 'text-amber'),
  md: badge('MD', 'text-blue'),
  mdx: badge('MD', 'text-blue'),
  css: badge('#', 'text-purple'),
  scss: badge('#', 'text-purple'),
  less: badge('#', 'text-purple'),
  json: { glyph: 'braces', tone: 'text-purple' },
  jsonl: { glyph: 'braces', tone: 'text-purple' },
  json5: { glyph: 'braces', tone: 'text-purple' },
  html: { glyph: 'tags', tone: 'text-amber' },
  htm: { glyph: 'tags', tone: 'text-amber' },
  xml: { glyph: 'tags', tone: 'text-amber' },
  vue: { glyph: 'tags', tone: 'text-green' },
  svelte: { glyph: 'tags', tone: 'text-red' },
  sh: { glyph: 'terminal', tone: 'text-green' },
  bash: { glyph: 'terminal', tone: 'text-green' },
  zsh: { glyph: 'terminal', tone: 'text-green' },
  fish: { glyph: 'terminal', tone: 'text-green' },
  yml: { glyph: 'config', tone: 'text-purple' },
  yaml: { glyph: 'config', tone: 'text-purple' },
  toml: { glyph: 'config', tone: 'text-purple' },
  ini: { glyph: 'config', tone: GREY },
  conf: { glyph: 'config', tone: GREY },
  env: { glyph: 'config', tone: 'text-amber' },
  png: { glyph: 'image', tone: 'text-green' },
  jpg: { glyph: 'image', tone: 'text-green' },
  jpeg: { glyph: 'image', tone: 'text-green' },
  gif: { glyph: 'image', tone: 'text-green' },
  webp: { glyph: 'image', tone: 'text-green' },
  ico: { glyph: 'image', tone: 'text-green' },
  svg: { glyph: 'image', tone: 'text-amber' },
  lock: { glyph: 'lock', tone: GREY },
  pem: { glyph: 'lock', tone: 'text-amber' },
  key: { glyph: 'lock', tone: 'text-amber' },
};

/** The icon an entry gets. Exported for the tests. */
export function iconFor(entry: Pick<SourceEntry, 'name' | 'type' | 'secret'>): IconSpec {
  const name = entry.name.toLowerCase();
  if (entry.secret) return { glyph: 'lock', tone: 'text-amber' };
  if (entry.type === 'dir') return { glyph: 'folder', tone: GREY };
  if (entry.type === 'symlink') return { glyph: 'link', tone: GREY };
  const named = BY_NAME[name];
  if (named !== undefined) return named;
  if (name.startsWith('.env')) return { glyph: 'config', tone: 'text-amber' };
  if (name.startsWith('dockerfile')) return badge('DK', 'text-blue');
  const dot = name.lastIndexOf('.');
  const ext = dot > 0 || (dot === 0 && name.indexOf('.', 1) === -1) ? name.slice(dot + 1) : '';
  return BY_EXT[ext] ?? DOC;
}

function shapes(spec: IconSpec): JSX.Element {
  switch (spec.glyph) {
    case 'folder':
      return (
        <path
          d="M1.5 4.5a1 1 0 0 1 1-1h3.3l1.5 1.5h6.2a1 1 0 0 1 1 1v6.5a1 1 0 0 1-1 1h-11a1 1 0 0 1-1-1z"
        />
      );
    case 'badge':
      return (
        <>
          <rect x="1.5" y="1.5" width="13" height="13" rx="2.5" fill="currentColor" fillOpacity="0.14" stroke="none" />
          <text
            x="8"
            y="10.8"
            textAnchor="middle"
            fontSize={spec.label?.length === 1 ? 9 : 7}
            fontWeight="700"
            fontFamily="ui-sans-serif, system-ui, sans-serif"
            fill="currentColor"
            stroke="none"
          >
            {spec.label}
          </text>
        </>
      );
    case 'braces':
      return (
        <path d="M6 2.5c-1.4 0-2 .6-2 1.8v1.9c0 .9-.4 1.5-1.5 1.8C3.6 8.3 4 8.9 4 9.8v1.9c0 1.2.6 1.8 2 1.8M10 2.5c1.4 0 2 .6 2 1.8v1.9c0 .9.4 1.5 1.5 1.8-1.1.3-1.5.9-1.5 1.8v1.9c0 1.2-.6 1.8-2 1.8" />
      );
    case 'tags':
      return <path d="M4.5 4.5 1 8l3.5 3.5M11.5 4.5 15 8l-3.5 3.5M9.5 3l-3 10" />;
    case 'atom':
      return (
        <>
          <ellipse cx="8" cy="8" rx="6.5" ry="2.6" />
          <ellipse cx="8" cy="8" rx="6.5" ry="2.6" transform="rotate(60 8 8)" />
          <ellipse cx="8" cy="8" rx="6.5" ry="2.6" transform="rotate(120 8 8)" />
          <circle cx="8" cy="8" r="1" fill="currentColor" stroke="none" />
        </>
      );
    case 'terminal':
      return (
        <>
          <rect x="1.5" y="2.5" width="13" height="11" rx="2" />
          <path d="M4.5 6 7 8l-2.5 2M8.5 10.5h3" />
        </>
      );
    case 'config':
      return (
        <>
          <path d="M2 4.5h7M12 4.5h2M2 8h2M7 8h7M2 11.5h6M11 11.5h3" />
          <circle cx="10.5" cy="4.5" r="1.5" />
          <circle cx="5.5" cy="8" r="1.5" />
          <circle cx="9.5" cy="11.5" r="1.5" />
        </>
      );
    case 'image':
      return (
        <>
          <rect x="1.5" y="2.5" width="13" height="11" rx="2" />
          <circle cx="5.5" cy="6" r="1.2" />
          <path d="m2 12 3.5-3.5 2.5 2.5 2-2 4 4" />
        </>
      );
    case 'lock':
      return (
        <>
          <rect x="3" y="7" width="10" height="7" rx="1.5" />
          <path d="M5.5 7V5a2.5 2.5 0 0 1 5 0v2" />
        </>
      );
    case 'ignore':
      return (
        <>
          <circle cx="8" cy="8" r="6" />
          <path d="M3.8 12.2 12.2 3.8" />
        </>
      );
    case 'link':
      return <path d="M6.5 9.5 9.5 6.5M7 4.5l1-1a2.5 2.5 0 0 1 3.5 3.5l-1 1M9 11.5l-1 1A2.5 2.5 0 0 1 4.5 9l1-1" />;
    case 'doc':
      return (
        <>
          <path
            d="M4 1.5h5.5L13 5v8.5a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1v-11a1 1 0 0 1 1-1z"
          />
          <path d="M9.5 1.5V5H13M5.5 8.5h5M5.5 11h5" />
        </>
      );
  }
}

export interface EntryIconProps {
  entry: Pick<SourceEntry, 'name' | 'type' | 'secret'>;
}

/** Decorative: the row's name and aria state already say what the entry is. */
export function EntryIcon({ entry }: EntryIconProps): JSX.Element {
  const spec = iconFor(entry);
  return (
    <svg
      aria-hidden="true"
      data-icon={spec.glyph}
      viewBox="0 0 16 16"
      width="16"
      height="16"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.1"
      strokeLinecap="round"
      strokeLinejoin="round"
      className={`shrink-0 ${spec.tone}`}
    >
      {shapes(spec)}
    </svg>
  );
}
