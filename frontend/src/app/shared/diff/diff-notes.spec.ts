import { describe, expect, it } from 'vitest';

import { LineKind } from '../../core/wails/backend';
import { DiffNote, DiffRow } from './diff-rows';
import { withNotes } from './diff-notes';

const NOTE: DiffNote = { id: 'n', author: 'you', side: 'new', line: 5, text: 'Why?', badge: 'open' };

const ROWS: DiffRow[] = [
  { type: 'hunk', header: '@@', hunk: 0 },
  { type: 'line', kind: LineKind.LineContext, oldNumber: 4, newNumber: 4, content: 'a', noNewline: false, hunk: 0, line: 0 },
  { type: 'line', kind: LineKind.LineContext, oldNumber: 5, newNumber: 6, content: 'b', noNewline: false, hunk: 0, line: 1 },
  { type: 'line', kind: LineKind.LineContext, oldNumber: 6, newNumber: 5, content: 'c', noNewline: false, hunk: 0, line: 2 },
];

describe('withNotes', () => {
  it('geeft de rijen ongewijzigd zonder opmerkingen', () => {
    expect(withNotes(ROWS, [])).toBe(ROWS);
  });

  it('zet een opmerking onder de regel met dat nieuwe nummer', () => {
    const rows = withNotes(ROWS, [NOTE]);

    expect(rows.map((row) => row.type)).toEqual(['hunk', 'line', 'line', 'line', 'note']);
    expect(rows[4]).toMatchObject({ type: 'note', hunk: 0, note: NOTE });
  });

  it('telt een opmerking bij de oude versie met de oude nummers', () => {
    const rows = withNotes(ROWS, [{ ...NOTE, side: 'old' }]);

    expect(rows.map((row) => row.type)).toEqual(['hunk', 'line', 'line', 'note', 'line']);
  });

  it('laat een opmerking weg waarvan de regel niet in de diff staat', () => {
    expect(withNotes(ROWS, [{ ...NOTE, line: 99 }])).toHaveLength(ROWS.length);
  });

  it('werkt ook naast elkaar: onder het paar met de regel aan de rechterkant', () => {
    const cell = { number: 5, content: 'x', kind: LineKind.LineContext, noNewline: false, hunk: 2, line: 0 };
    const rows = withNotes([{ type: 'pair', left: null, right: cell }], [NOTE]);

    expect(rows[1]).toMatchObject({ type: 'note', hunk: 2 });
  });
});
