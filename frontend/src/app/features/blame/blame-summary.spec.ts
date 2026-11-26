import { BlameCommit } from '../../core/wails/backend';
import { ageText, BlameRow, commitColors, places, placesText } from './blame-summary';

function commit(hash: string, day: number, author = 'Ann'): BlameCommit {

  return { hash, authorName: author, authorEmail: '', authorTime: new Date(`2026-11-${String(day).padStart(2, '0')}T10:00:00Z`), summary: hash, intent: '', origin: null, previous: '' };
}

function row(line: number, of: BlameCommit | null): BlameRow {

  return { line, text: '', commit: of, origLine: line, previousPath: '', first: false, second: false, odd: false };
}

describe('blame-summary', () => {
  it('maakt van regelnummers aaneengesloten stukken, en zegt ze in woorden', () => {
    expect(places([11, 12, 17])).toEqual([{ start: 11, end: 12 }, { start: 17, end: 17 }]);
    expect(placesText(places([11, 12, 17]))).toBe('lines 11–12 and 17');
    expect(placesText(places([1, 4, 9]))).toBe('lines 1, 4 and 9');
    expect(placesText(places([4]))).toBe('line 4');
  });

  it('kleurt naar leeftijd in vier stappen, de nieuwste het sterkst, en anders per commit of auteur', () => {
    const commits = [commit('a', 1), commit('b', 10), commit('c', 20, 'Bob'), commit('d', 22, 'Bob')];
    const age = commitColors(commits, 'age');

    expect(age.get('d')).toContain('100%');
    expect(age.get('a')).toContain('18%');

    const authors = commitColors(commits, 'author');

    expect([authors.get('a'), authors.get('b'), authors.get('c')]).toEqual(['var(--graph-0)', 'var(--graph-0)', 'var(--graph-1)']);
  });

  it('zegt hoe oud de regels zijn', () => {
    const rows = [row(1, commit('a', 1)), row(2, commit('b', 20)), row(3, null)];

    expect(ageText(rows, new Date('2026-11-23T10:00:00Z'))).toBe('Oldest line 22 days old, newest 3 days. 1 of 2 changed in the last week.');
  });
});
