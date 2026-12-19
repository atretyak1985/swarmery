import { describe, expect, it } from 'vitest';
import { classifyForecastFiles, globMatches } from './forecastFilesModel';

describe('globMatches', () => {
  it('a single * matches within one path segment', () => {
    expect(globMatches('internal/planmigrate/*.go', 'internal/planmigrate/apply.go')).toBe(true);
  });

  it('a single * does not cross a path segment', () => {
    expect(globMatches('internal/planmigrate/*.go', 'internal/planmigrate/sub/x.go')).toBe(false);
  });

  it('** matches across segments', () => {
    expect(globMatches('internal/planmigrate/**', 'internal/planmigrate/sub/x.go')).toBe(true);
    expect(globMatches('internal/planmigrate/**', 'internal/planmigrate/apply.go')).toBe(true);
  });

  it('a glob with no wildcard matches only that exact path', () => {
    expect(globMatches('internal/planmigrate/apply.go', 'internal/planmigrate/apply.go')).toBe(true);
    expect(globMatches('internal/planmigrate/apply.go', 'internal/planmigrate/apply.go.bak')).toBe(false);
    expect(globMatches('internal/planmigrate/apply.go', 'internal/planmigrate/apply2.go')).toBe(false);
  });

  it('escapes regex-special characters in the glob', () => {
    expect(globMatches('internal/planmigrate/apply.go', 'internal/planmigrateXapplyXgo')).toBe(false);
  });
});

describe('classifyForecastFiles', () => {
  it('classifies changed paths as planned or unplanned, and lists untouched globs separately', () => {
    const rows = classifyForecastFiles(
      ['internal/planmigrate/*.go', 'internal/other/**'],
      ['internal/planmigrate/apply.go', 'internal/planmigrate/sub/x.go'],
    );
    expect(rows).toEqual([
      { path: 'internal/planmigrate/apply.go', status: 'planned-changed' },
      { path: 'internal/planmigrate/sub/x.go', status: 'unplanned' },
      { path: 'internal/other/**', status: 'planned-untouched' },
    ]);
  });

  it('every changed path is unplanned when the forecast declares no files', () => {
    const rows = classifyForecastFiles([], ['a.go', 'b.go']);
    expect(rows).toEqual([
      { path: 'a.go', status: 'unplanned' },
      { path: 'b.go', status: 'unplanned' },
    ]);
  });

  it('every forecast glob is untouched when nothing changed', () => {
    const rows = classifyForecastFiles(['a.go', 'b/**'], []);
    expect(rows).toEqual([
      { path: 'a.go', status: 'planned-untouched' },
      { path: 'b/**', status: 'planned-untouched' },
    ]);
  });
});
