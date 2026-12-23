import { Blame, BlameCommit } from '../../core/wails/backend';
import { UNCOMMITTED, blameCounts, blameRows, firstLine, parseRange, sameRange } from './blame-lines';

function commit(hash: string, day: number, author = 'Ann'): BlameCommit {

  return { hash, authorName: author, authorEmail: '', authorTime: new Date(`2026-11-${String(day).padStart(2, '0')}T10:00:00Z`), summary: hash, intent: '', origin: null, previous: '' };
}

function blame(lineCommits: string[], commits: BlameCommit[]): Blame {

  return {
    path: 'src/a.ts',
    rev: '',
    lines: lineCommits.map((hash, index) => ({ commit: hash, line: index + 1, text: `line ${index + 1}`, origLine: index + 1 })),
    commits,
    ignoreRevsFile: false,
    ignoredRevs: false,
    ignoreRevsProblem: '',
  };
}

describe('blame-lines', () => {

  it('markeert het begin en de tweede regel van elke reeks, en wisselt de achtergrond per reeks', () => {
    const rows = blameRows(blame(['a', 'a', 'a', 'b', UNCOMMITTED], [commit('a', 1), commit('b', 2)]));

    expect(rows.map((row) => [row.first, row.second, row.odd])).toEqual([
      [true, false, false],
      [false, true, false],
      [false, false, false],
      [true, false, true],
      [true, false, false],
    ]);
    expect(rows[4].commit).toBeNull();
    expect(rows[0].previousPath).toBe('src/a.ts');
  });

  it('telt regels, commits, auteurs en wat nog niet gecommit is', () => {
    const file = blame(['a', 'b', UNCOMMITTED, 'b'], [commit('a', 1), commit('b', 3, 'Bob'), commit('unused', 9)]);

    expect(blameCounts(file, new Date('2026-11-05T10:00:00Z'))).toEqual(['4 lines from 2 commits by 2 authors', '1 not committed yet', 'last changed 2 days ago']);
  });

  it('leest regels uit de URL en weigert wat geen reeks is', () => {
    expect(parseRange('12-20')).toEqual({ start: 12, end: 20 });
    expect(parseRange('7')).toEqual({ start: 7, end: 7 });
    expect(parseRange('20-12')).toBeNull();
    expect(parseRange('0')).toBeNull();
    expect(parseRange(null)).toBeNull();
    expect(sameRange({ start: 1, end: 2 }, { start: 1, end: 2 })).toBe(true);
    expect(sameRange({ start: 1, end: 2 }, null)).toBe(false);
  });

  it('neemt de eerste regel van de vraag van een agent, zonder Request:', () => {
    expect(firstLine('Request: doe punt 5\nApproach: …')).toBe('doe punt 5');
    expect(firstLine('x'.repeat(100))).toHaveLength(80);
  });
});
