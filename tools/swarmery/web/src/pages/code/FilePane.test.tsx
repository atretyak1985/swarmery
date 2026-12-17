// @vitest-environment jsdom
//
// FilePane — the Code place's right pane for one open file.
//
//   SC-2 — a text file opens in the (read-only) viewer; a binary file and a
//          file over 1 MB say why there is nothing to show; a secret file
//          (403, code=secret_file) says so and shows none of its content.
//   SC-5 — a file the agent changed (status ≠ null) gets a File / Diff
//          switch; Diff fetches the working-tree patch and renders it through
//          DiffView's splitPatch.
//   Fresh: the open file is re-asked every POLL_MS and re-rendered only when
//          its hash changed.
//
// CodeMirror measures layout, which jsdom cannot do: the viewer is mocked.

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { SourceError, fetchSourceDiff, fetchSourceFile } from '../../api/source';
import type { SourceFile } from '../../api/types';
import { act, cleanup, fireEvent, render, screen } from '../../test/render';
import { FilePane } from './FilePane';

vi.mock('./CodeViewer', () => ({
  default: ({ content, language }: { content: string; language: string }) => (
    <pre data-testid="code-viewer" data-language={language}>
      {content}
    </pre>
  ),
}));

vi.mock('../../api/source', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../../api/source')>()),
  fetchSourceFile: vi.fn(),
  fetchSourceDiff: vi.fn(),
}));

const getFile = vi.mocked(fetchSourceFile);
const getDiff = vi.mocked(fetchSourceDiff);

function file(over: Partial<SourceFile> = {}): SourceFile {
  return { content: 'const a = 1;\n', size: 13, binary: false, truncated: false, language: 'typescript', hash: 'h1', ...over };
}

const PATCH = [
  'diff --git a/src/a.ts b/src/a.ts',
  'index 1111111..2222222 100644',
  '--- a/src/a.ts',
  '+++ b/src/a.ts',
  '@@ -1 +1,2 @@',
  ' const a = 1;',
  '+const b = 2;',
].join('\n');

/** Let pending fetch promises settle without moving the clock. */
async function flush(): Promise<void> {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(0);
  });
}

beforeEach(() => {
  vi.useFakeTimers();
  Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => 'visible' });
  getFile.mockReset();
  getDiff.mockReset();
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

describe('FilePane', () => {
  it('SC-2: a text file opens in the viewer with its language', async () => {
    getFile.mockResolvedValue(file());
    render(<FilePane slug="shop" rootId="r1" path="src/a.ts" status={null} />);
    await flush();
    const viewer = screen.getByTestId('code-viewer');
    expect(viewer.textContent).toBe('const a = 1;\n');
    expect(viewer.dataset.language).toBe('typescript');
    expect(getFile).toHaveBeenCalledWith('shop', 'r1', 'src/a.ts');
  });

  it('SC-2: a binary file says so instead of showing content', async () => {
    getFile.mockResolvedValue(file({ content: '', binary: true, language: '' }));
    render(<FilePane slug="shop" rootId="r1" path="logo.png" status={null} />);
    await flush();
    expect(screen.getByText(/binary file/i)).toBeTruthy();
    expect(screen.queryByTestId('code-viewer')).toBeNull();
  });

  it('SC-2: a file over 1 MB says so instead of showing content', async () => {
    getFile.mockResolvedValue(file({ content: '', truncated: true, size: 3 << 20 }));
    render(<FilePane slug="shop" rootId="r1" path="big.json" status={null} />);
    await flush();
    expect(screen.getByText(/larger than 1 MB/i)).toBeTruthy();
    expect(screen.queryByTestId('code-viewer')).toBeNull();
  });

  it('SC-2: a secret file (403 secret_file) shows the message and none of the content', async () => {
    getFile.mockRejectedValue(new SourceError('secret file: content withheld', 403, 'secret_file'));
    render(<FilePane slug="shop" rootId="r1" path=".env" status={null} />);
    await flush();
    expect(screen.getByText(/secret file — open it in a terminal/i)).toBeTruthy();
    expect(screen.queryByTestId('code-viewer')).toBeNull();
    expect(screen.queryByText(/content withheld/)).toBeNull();
  });

  it('shows any other error’s text', async () => {
    getFile.mockRejectedValue(new SourceError('path escapes the root', 400));
    render(<FilePane slug="shop" rootId="r1" path="../x" status={null} />);
    await flush();
    expect(screen.getByRole('alert').textContent).toContain('path escapes the root');
  });

  it('an unchanged file has no File / Diff switch', async () => {
    getFile.mockResolvedValue(file());
    render(<FilePane slug="shop" rootId="r1" path="src/a.ts" status={null} />);
    await flush();
    expect(screen.queryByRole('button', { name: 'Diff' })).toBeNull();
  });

  it('SC-5: a modified file’s Diff switch renders its patch via DiffView', async () => {
    getFile.mockResolvedValue(file());
    getDiff.mockResolvedValue({ patch: PATCH, truncated: false });
    render(<FilePane slug="shop" rootId="r1" path="src/a.ts" status="modified" />);
    await flush();
    expect(screen.getByTestId('code-viewer')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Diff' }));
    await flush();
    expect(getDiff).toHaveBeenCalledWith('shop', 'r1', 'src/a.ts');
    const diff = screen.getByTestId('source-diff');
    expect(diff.textContent).toContain('+const b = 2;');
    expect(diff.textContent).toContain('@@ -1 +1,2 @@');
    expect(screen.queryByTestId('code-viewer')).toBeNull();
    expect(screen.getByRole('button', { name: 'Diff' }).getAttribute('aria-pressed')).toBe('true');

    fireEvent.click(screen.getByRole('button', { name: 'File' }));
    expect(screen.getByTestId('code-viewer')).toBeTruthy();
  });

  it('SC-5: says so when the diff is empty or truncated', async () => {
    getFile.mockResolvedValue(file());
    getDiff.mockResolvedValue({ patch: PATCH, truncated: true });
    render(<FilePane slug="shop" rootId="r1" path="src/a.ts" status="modified" />);
    await flush();
    fireEvent.click(screen.getByRole('button', { name: 'Diff' }));
    await flush();
    expect(screen.getByText(/diff truncated/i)).toBeTruthy();
  });

  it('re-reads the file every 5 s and re-renders only when its hash changed', async () => {
    getFile.mockResolvedValue(file());
    render(<FilePane slug="shop" rootId="r1" path="src/a.ts" status={null} />);
    await flush();
    expect(getFile).toHaveBeenCalledTimes(1);

    // Same hash: the shown content is kept even if the body differs.
    getFile.mockResolvedValue(file({ content: 'ignored\n' }));
    await act(async () => {
      await vi.advanceTimersByTimeAsync(5000);
    });
    expect(getFile).toHaveBeenCalledTimes(2);
    expect(screen.getByTestId('code-viewer').textContent).toBe('const a = 1;\n');

    getFile.mockResolvedValue(file({ content: 'const a = 2;\n', hash: 'h2' }));
    await act(async () => {
      await vi.advanceTimersByTimeAsync(5000);
    });
    expect(screen.getByTestId('code-viewer').textContent).toBe('const a = 2;\n');
  });

  it('a new path loads that file', async () => {
    getFile.mockImplementation((_s, _r, path) => Promise.resolve(file({ content: `// ${path}\n`, hash: path })));
    const { rerender } = render(<FilePane slug="shop" rootId="r1" path="a.ts" status={null} />);
    await flush();
    expect(screen.getByTestId('code-viewer').textContent).toBe('// a.ts\n');
    rerender(<FilePane slug="shop" rootId="r1" path="b.ts" status={null} />);
    await flush();
    expect(screen.getByTestId('code-viewer').textContent).toBe('// b.ts\n');
  });
  it('a markdown file opens rendered, with its raw text under File', async () => {
    getFile.mockResolvedValue(file({ content: '# Title\n\nSome **bold** text.\n', language: 'markdown' }));
    render(<FilePane slug="shop" rootId="r1" path="docs/README.md" status={null} />);
    await flush();
    const preview = screen.getByTestId('source-markdown');
    expect(preview.querySelector('h2')?.textContent).toBe('Title');
    expect(preview.querySelector('strong')?.textContent).toBe('bold');
    expect(screen.queryByTestId('code-viewer')).toBeNull();
    expect(screen.getByRole('button', { name: 'Preview' }).getAttribute('aria-pressed')).toBe('true');
    expect(screen.queryByRole('button', { name: 'Diff' })).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: 'File' }));
    await flush();
    expect(screen.getByTestId('code-viewer').textContent).toBe('# Title\n\nSome **bold** text.\n');
    expect(screen.queryByTestId('source-markdown')).toBeNull();
  });

  it('a changed markdown file offers Preview, File and Diff', async () => {
    getFile.mockResolvedValue(file({ content: '# Title\n', language: 'markdown' }));
    getDiff.mockResolvedValue({ patch: PATCH, truncated: false });
    render(<FilePane slug="shop" rootId="r1" path="README.md" status="modified" />);
    await flush();
    expect(screen.getByTestId('source-markdown')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Diff' }));
    await flush();
    expect(screen.getByTestId('source-diff')).toBeTruthy();
  });

  it('leaving a markdown file for a source file drops back to the viewer', async () => {
    getFile.mockImplementation((_s, _r, path) => Promise.resolve(file({ content: `# ${path}\n`, hash: path })));
    const { rerender } = render(<FilePane slug="shop" rootId="r1" path="a.md" status={null} />);
    await flush();
    expect(screen.getByTestId('source-markdown')).toBeTruthy();
    rerender(<FilePane slug="shop" rootId="r1" path="b.ts" status={null} />);
    await flush();
    expect(screen.getByTestId('code-viewer').textContent).toBe('# b.ts\n');
    expect(screen.queryByRole('button', { name: 'Preview' })).toBeNull();
  });
});
