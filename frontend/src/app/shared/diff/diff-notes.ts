import { DiffNote, DiffRow } from './diff-rows';

/** Het regelnummer waar een rij bij hoort aan de oude of nieuwe kant; 0 als de rij daar geen regel heeft. */
export function numberOf(row: DiffRow, side: 'new' | 'old'): number {

  if (row.type === 'line') {
    return side === 'new' ? row.newNumber : row.oldNumber;
  }

  if (row.type === 'pair') {
    return (side === 'new' ? row.right : row.left)?.number ?? 0;
  }

  return 0;
}

/** De hunk van een rij, voor de opmerking die eronder komt te staan. */
function hunkOfRow(row: DiffRow): number {

  return row.type === 'pair' ? (row.left ?? row.right)?.hunk ?? 0 : row.hunk;
}

/**
 * Zet de opmerkingen als eigen rij onder de regel waar ze over gaan. Elke opmerking is één rij van dezelfde hoogte als een
 * regel, zodat virtual scroll met een vaste rijhoogte blijft werken; de volledige tekst staat in de title. Een opmerking
 * waarvan de regel niet in de diff staat (de regel is buiten de hunks gebleven), valt weg: de lijst onder de diff toont ze.
 */
export function withNotes(rows: DiffRow[], notes: readonly DiffNote[]): DiffRow[] {

  if (notes.length === 0) {
    return rows;
  }

  const result: DiffRow[] = [];

  for (const row of rows) {
    result.push(row);

    for (const note of notes) {
      // Bij een reeks regels hoort de opmerking onder de laatste regel.
      if (numberOf(row, note.side) === note.line) {
        result.push({ type: 'note', note, hunk: hunkOfRow(row) });
      }
    }
  }

  return result;
}
