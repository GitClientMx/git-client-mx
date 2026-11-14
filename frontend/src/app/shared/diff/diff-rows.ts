import { FileDiff, Hunk, LineKind } from '../../core/wails/backend';

/** Een kant van een regel in de weergave naast elkaar. */
export interface Cell {
  number: number;
  content: string;
  kind: LineKind;
  noNewline: boolean;
  /** Waar de regel in de diff staat: hunk en index in die hunk. */
  hunk: number;
  line: number;
}

/** Een rij in de diff-weergave; elke rij is even hoog, zodat virtual scroll eenvoudig blijft. */
export type DiffRow =
  | { type: 'hunk'; header: string; hunk: number }
  | { type: 'line'; kind: LineKind; oldNumber: number; newNumber: number; content: string; noNewline: boolean; hunk: number; line: number }
  | { type: 'pair'; left: Cell | null; right: Cell | null };

/** De sleutel van een regel in een selectie: "hunk:regel". */
export function lineKey(hunk: number, line: number): string {

  return `${hunk}:${line}`;
}

/** De rijen onder elkaar: elke regel één rij, zoals `git diff`. */
export function unifiedRows(diff: FileDiff): DiffRow[] {

  const rows: DiffRow[] = [];

  diff.hunks.forEach((hunk, h) => {
    rows.push({ type: 'hunk', header: hunk.header, hunk: h });

    hunk.lines.forEach((line, i) => {
      rows.push({
        type: 'line',
        kind: line.kind,
        oldNumber: line.oldNumber,
        newNumber: line.newNumber,
        content: line.content,
        noNewline: line.noNewline,
        hunk: h,
        line: i,
      });
    });
  });

  return rows;
}

/**
 * De rijen naast elkaar: links de oude versie, rechts de nieuwe. Een blok verwijderde regels
 * gevolgd door toegevoegde wordt regel voor regel naast elkaar gezet; wat aan één kant overblijft,
 * krijgt aan de andere kant een lege cel.
 */
export function splitRows(diff: FileDiff): DiffRow[] {

  const rows: DiffRow[] = [];

  diff.hunks.forEach((hunk, h) => {
    rows.push({ type: 'hunk', header: hunk.header, hunk: h });
    rows.push(...pairHunk(hunk, h));
  });

  return rows;
}

function pairHunk(hunk: Hunk, h: number): DiffRow[] {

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

  hunk.lines.forEach((line, i) => {
    const cell = (number: number): Cell => ({ number, content: line.content, kind: line.kind, noNewline: line.noNewline, hunk: h, line: i });

    if (line.kind === LineKind.LineDeleted) {
      // Een verwijdering na toevoegingen begint een nieuw blok.
      if (added.length > 0) {
        flush();
      }

      deleted.push(cell(line.oldNumber));
    } else if (line.kind === LineKind.LineAdded) {
      added.push(cell(line.newNumber));
    } else {
      flush();
      rows.push({ type: 'pair', left: cell(line.oldNumber), right: cell(line.newNumber) });
    }
  });

  flush();

  return rows;
}

/**
 * De sleutels van alle gewijzigde regels tussen twee regels (inclusief), in de volgorde van de
 * diff. Voor Shift-klik: alles van de vorige klik tot deze.
 */
export function changedLinesBetween(diff: FileDiff, from: string, to: string): string[] {

  const all = diff.hunks.flatMap((hunk, h) => hunk.lines.map((line, i) => ({ key: lineKey(h, i), changed: line.kind !== LineKind.LineContext })));
  const a = all.findIndex((entry) => entry.key === from);
  const b = all.findIndex((entry) => entry.key === to);

  if (a === -1 || b === -1) {
    return [to];
  }

  return all
    .slice(Math.min(a, b), Math.max(a, b) + 1)
    .filter((entry) => entry.changed)
    .map((entry) => entry.key);
}

/** De sleutels van alle gewijzigde regels van één hunk. */
export function changedLinesOfHunk(diff: FileDiff, hunk: number): string[] {

  return (diff.hunks[hunk]?.lines ?? []).flatMap((line, i) => (line.kind === LineKind.LineContext ? [] : [lineKey(hunk, i)]));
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
      longest = Math.max(longest, columnsOf(line.content));
    }
  }

  return longest;
}

/**
 * De langste regel per kant voor naast elkaar, in tekens: links de oude versie (verwijderd en
 * ongewijzigd), rechts de nieuwe (toegevoegd en ongewijzigd). Elke kant scrolt zo ver als zijn
 * eigen langste regel.
 */
export function longestSides(diff: FileDiff): { left: number; right: number } {

  let left = 0;
  let right = 0;

  for (const hunk of diff.hunks) {
    for (const line of hunk.lines) {
      const width = columnsOf(line.content);

      if (line.kind !== LineKind.LineAdded) {
        left = Math.max(left, width);
      }

      if (line.kind !== LineKind.LineDeleted) {
        right = Math.max(right, width);
      }
    }
  }

  return { left, right };
}

/** De breedte van een regel in tekens, met een tab als vier (zoals tab-size in de SCSS). */
function columnsOf(content: string): number {

  return content.length + 3 * (content.split('\t').length - 1);
}
