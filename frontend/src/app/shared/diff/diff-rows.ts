import { FileDiff, Hunk, LineKind } from '../../core/wails/backend';

/** Een kant van een regel in de weergave naast elkaar. */
export interface Cell {
  number: number;
  content: string;
  kind: LineKind;
  noNewline: boolean;
}

/** Een rij in de diff-weergave; elke rij is even hoog, zodat virtual scroll eenvoudig blijft. */
export type DiffRow =
  | { type: 'hunk'; header: string }
  | { type: 'line'; kind: LineKind; oldNumber: number; newNumber: number; content: string; noNewline: boolean }
  | { type: 'pair'; left: Cell | null; right: Cell | null };

/** De rijen onder elkaar: elke regel één rij, zoals `git diff`. */
export function unifiedRows(diff: FileDiff): DiffRow[] {

  const rows: DiffRow[] = [];

  for (const hunk of diff.hunks) {
    rows.push({ type: 'hunk', header: hunk.header });

    for (const line of hunk.lines) {
      rows.push({ type: 'line', kind: line.kind, oldNumber: line.oldNumber, newNumber: line.newNumber, content: line.content, noNewline: line.noNewline });
    }
  }

  return rows;
}

/**
 * De rijen naast elkaar: links de oude versie, rechts de nieuwe. Een blok verwijderde regels
 * gevolgd door toegevoegde wordt regel voor regel naast elkaar gezet; wat aan één kant overblijft,
 * krijgt aan de andere kant een lege cel.
 */
export function splitRows(diff: FileDiff): DiffRow[] {

  const rows: DiffRow[] = [];

  for (const hunk of diff.hunks) {
    rows.push({ type: 'hunk', header: hunk.header });
    rows.push(...pairHunk(hunk));
  }

  return rows;
}

function pairHunk(hunk: Hunk): DiffRow[] {

  const rows: DiffRow[] = [];
  let deleted: Cell[] = [];
  let added: Cell[] = [];

  const flush = (): void => {
    for (let i = 0; i < Math.max(deleted.length, added.length); i++) {
      rows.push({ type: 'pair', left: deleted[i] ?? null, right: added[i] ?? null });
    }

    deleted = [];
    added = [];
  };

  for (const line of hunk.lines) {
    if (line.kind === LineKind.LineDeleted) {
      // Een verwijdering na toevoegingen begint een nieuw blok.
      if (added.length > 0) {
        flush();
      }

      deleted.push({ number: line.oldNumber, content: line.content, kind: line.kind, noNewline: line.noNewline });
    } else if (line.kind === LineKind.LineAdded) {
      added.push({ number: line.newNumber, content: line.content, kind: line.kind, noNewline: line.noNewline });
    } else {
      flush();
      rows.push({
        type: 'pair',
        left: { number: line.oldNumber, content: line.content, kind: line.kind, noNewline: line.noNewline },
        right: { number: line.newNumber, content: line.content, kind: line.kind, noNewline: line.noNewline },
      });
    }
  }

  flush();

  return rows;
}

/**
 * De breedte van de langste regel in tekens, met een tab als vier. Daarmee krijgt elke rij
 * dezelfde breedte, ook de rijen die virtual scroll nog niet getekend heeft.
 */
export function longestLine(diff: FileDiff): number {

  let longest = 0;

  for (const hunk of diff.hunks) {
    longest = Math.max(longest, hunk.header.length);

    for (const line of hunk.lines) {
      longest = Math.max(longest, line.content.length + 3 * (line.content.split('\t').length - 1));
    }
  }

  return longest;
}
