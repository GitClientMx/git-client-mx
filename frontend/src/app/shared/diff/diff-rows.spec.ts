import { DiffLine, FileDiff, LineKind } from '../../core/wails/backend';
import { longestLine, splitRows, unifiedRows } from './diff-rows';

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
    expect(rows[0]).toEqual({ type: 'hunk', header: '@@ -1,4 +1,4 @@' });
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
