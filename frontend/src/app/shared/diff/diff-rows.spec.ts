import { DiffLine, FileDiff, Hunk, LineKind } from '../../core/wails/backend';
import { TWO_HUNKS } from '../../testing/diff-fixture';
import { changedLinesBetween, changedLinesOfHunk, diffLinesBetween, functionContext, longestLine, longestSides, splitRows, unifiedRows } from './diff-rows';

describe('regelsleutels', () => {
  it('geven elke regel zijn hunk en index mee', () => {
    const rows = unifiedRows(TWO_HUNKS);

    expect(rows[2]).toMatchObject({ type: 'line', content: 'twee', hunk: 0, line: 1 });
    expect(rows[7]).toMatchObject({ type: 'line', content: 'nieuw', hunk: 1, line: 1 });
    expect(splitRows(TWO_HUNKS)[2]).toMatchObject({ type: 'pair', left: { hunk: 0, line: 1 }, right: { hunk: 0, line: 2 } });
  });

  it('kiezen bij Shift-klik alle gewijzigde regels ertussen, ook over hunks heen', () => {
    expect(changedLinesBetween(TWO_HUNKS, '0:1', '1:1')).toEqual(['0:1', '0:2', '1:1']);
    expect(changedLinesBetween(TWO_HUNKS, '1:1', '0:2')).toEqual(['0:2', '1:1']);
  });

  it('geven per hunk alle gewijzigde regels', () => {
    expect(changedLinesOfHunk(TWO_HUNKS, 0)).toEqual(['0:1', '0:2']);
    expect(changedLinesOfHunk(TWO_HUNKS, 1)).toEqual(['1:1']);
    expect(changedLinesOfHunk(TWO_HUNKS, 9)).toEqual([]);
  });
});

describe('diffLinesBetween', () => {
  // Ingesprongen regels, zoals in een functie: zonder kopregel in de hunk telt die achter de hunk-kop.
  const indented = (hunk: Hunk): Hunk => ({ ...hunk, lines: hunk.lines.map((l) => ({ ...l, content: `\t${l.content}` })) });
  const withFunction: FileDiff = { ...TWO_HUNKS, hunks: [{ ...indented(TWO_HUNKS.hunks[0]), header: '@@ -1,3 +1,3 @@ func Een() {' }, indented(TWO_HUNKS.hunks[1])] };

  it('neemt de functie boven de regel in de hunk, aan de gevolgde kant, voor die van de hunk-kop', () => {
    const diff: FileDiff = {
      ...TWO_HUNKS,
      hunks: [
        {
          ...TWO_HUNKS.hunks[0],
          header: '@@ -6,6 +6,7 @@ func Optellen() {',
          lines: [
            line(LineKind.LineContext, '\treturn som', 6, 6),
            line(LineKind.LineContext, '}', 7, 7),
            line(LineKind.LineDeleted, 'func Oud() {', 8, 0),
            line(LineKind.LineAdded, 'func Aftrekken() {', 0, 8),
            line(LineKind.LineAdded, '\tverschil := a - b', 0, 9),
            line(LineKind.LineDeleted, '\treturn a - b', 9, 0),
          ],
        },
      ],
    };

    expect(diffLinesBetween(diff, '0:4', '0:4')?.functionLine).toBe('func Aftrekken() {');
    expect(diffLinesBetween(diff, '0:5', '0:5')?.functionLine).toBe('func Oud() {');
    expect(diffLinesBetween(diff, '0:0', '0:0')?.functionLine).toBe('func Optellen() {');
    // "}" begint niet met een letter; de regel erna wel, maar is geen functie.
    expect(diffLinesBetween({ ...diff, hunks: [{ ...diff.hunks[0], lines: [line(LineKind.LineContext, 'var x = 1', 1, 1)] }] }, '0:0', '0:0')?.functionLine).toBe('');
  });

  it('geeft de regels aan beide kanten, in welke volgorde de selectie ook liep', () => {
    expect(diffLinesBetween(withFunction, '0:0', '0:3')).toEqual({ old: { start: 1, end: 3 }, new: { start: 1, end: 3 }, functionLine: 'func Een() {' });
    // Over twee hunks heen: drie, twintig en de nieuwe regel 21; de functie is die van de eerste hunk.
    expect(diffLinesBetween(withFunction, '1:1', '0:3')).toEqual({ old: { start: 3, end: 20 }, new: { start: 3, end: 21 }, functionLine: 'func Een() {' });
  });

  it('heeft geen oude kant bij alleen toegevoegde regels, en geen nieuwe bij alleen verwijderde', () => {
    expect(diffLinesBetween(withFunction, '0:2', '0:2')).toEqual({ old: null, new: { start: 2, end: 2 }, functionLine: 'func Een() {' });
    expect(diffLinesBetween(withFunction, '0:1', null)).toEqual({ old: { start: 2, end: 2 }, new: null, functionLine: 'func Een() {' });
  });

  it('geeft op de kop van een hunk alleen de functie, en buiten de diff niets', () => {
    expect(diffLinesBetween(withFunction, null, null, 0)).toEqual({ old: null, new: null, functionLine: 'func Een() {' });
    expect(diffLinesBetween(withFunction, null, null)).toBeNull();
    expect(diffLinesBetween(withFunction, '9:9', '9:9')).toBeNull();
  });

  it('haalt de functie achter de hunk-kop vandaan', () => {
    expect(functionContext('@@ -10,7 +10,8 @@ func (r *Runner) Blame(ctx context.Context) {')).toBe('func (r *Runner) Blame(ctx context.Context) {');
    expect(functionContext('@@ -1 +1 @@')).toBe('');
  });
});

function line(kind: LineKind, content: string, oldNumber: number, newNumber: number): DiffLine {

  return { kind, content, oldNumber, newNumber, noNewline: false };
}

const DIFF: FileDiff = {
  oldPath: 'a.txt',
  newPath: 'a.txt',
  binary: false,
  tooLarge: false,
  oldMode: '',
  newMode: '',
  submodule: null,
  lfs: null,
  hunks: [
    {
      header: '@@ -1,4 +1,4 @@',
      oldStart: 1,
      oldLines: 4,
      newStart: 1,
      newLines: 4,
      lines: [
        line(LineKind.LineContext, 'een', 1, 1),
        line(LineKind.LineDeleted, 'twee', 2, 0),
        line(LineKind.LineDeleted, 'drie', 3, 0),
        line(LineKind.LineAdded, 'TWEE', 0, 2),
        line(LineKind.LineContext, 'vier', 4, 3),
        line(LineKind.LineAdded, '\tvijf', 0, 4),
      ],
    },
  ],
};

describe('unifiedRows', () => {
  it('geeft een kop per hunk en een rij per regel', () => {
    const rows = unifiedRows(DIFF);

    expect(rows).toHaveLength(7);
    expect(rows[0]).toEqual({ type: 'hunk', header: '@@ -1,4 +1,4 @@', hunk: 0 });
    expect(rows[2]).toMatchObject({ type: 'line', kind: LineKind.LineDeleted, oldNumber: 2, newNumber: 0, content: 'twee' });
  });
});

describe('splitRows', () => {
  it('zet verwijderd en toegevoegd naast elkaar en vult de rest leeg aan', () => {
    const rows = splitRows(DIFF);

    expect(rows.map((row) => (row.type === 'pair' ? [row.left?.content ?? null, row.right?.content ?? null] : row.type))).toEqual([
      'hunk',
      ['een', 'een'],
      ['twee', 'TWEE'],
      ['drie', null],
      ['vier', 'vier'],
      [null, '\tvijf'],
    ]);
  });

  it('houdt de regelnummers per kant', () => {
    const pair = splitRows(DIFF)[2];

    expect(pair).toMatchObject({ type: 'pair', left: { number: 2 }, right: { number: 2 } });
  });

  it('begint een nieuw blok als er na toevoegingen weer iets verwijderd wordt', () => {
    const diff: FileDiff = {
      ...DIFF,
      hunks: [{ ...DIFF.hunks[0], lines: [line(LineKind.LineAdded, 'a', 0, 1), line(LineKind.LineDeleted, 'b', 1, 0), line(LineKind.LineAdded, 'c', 0, 2)] }],
    };

    const pairs = splitRows(diff).filter((row) => row.type === 'pair');

    expect(pairs.map((row) => [row.left?.content ?? null, row.right?.content ?? null])).toEqual([
      [null, 'a'],
      ['b', 'c'],
    ]);
  });
});

describe('longestLine', () => {
  it('neemt ook de hunk-kop mee', () => {
    expect(longestLine(DIFF)).toBe('@@ -1,4 +1,4 @@'.length);
  });

  it('telt een tab als vier tekens', () => {
    const diff: FileDiff = { ...DIFF, hunks: [{ ...DIFF.hunks[0], header: '@@', lines: [line(LineKind.LineAdded, '\t\tx', 0, 1)] }] };

    expect(longestLine(diff)).toBe(9);
  });
});

describe('longestSides', () => {
  it('meet links de oude versie en rechts de nieuwe, zonder de hunk-kop', () => {
    const diff: FileDiff = {
      ...DIFF,
      hunks: [
        {
          ...DIFF.hunks[0],
          header: '@@ een hele lange kop die niet meetelt @@',
          lines: [
            line(LineKind.LineContext, 'zelfde', 1, 1),
            line(LineKind.LineDeleted, 'oud en lang', 2, 0),
            line(LineKind.LineAdded, 'nieuw, en nog veel langer', 0, 2),
            line(LineKind.LineAdded, '	x', 0, 3),
          ],
        },
      ],
    };

    expect(longestSides(diff)).toEqual({ left: 'oud en lang'.length, right: 'nieuw, en nog veel langer'.length });
  });
});
