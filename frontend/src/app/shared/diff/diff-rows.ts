import { FileDiff, Hunk, LineKind } from '../../core/wails/backend';
import { functionLineAt } from './function-line';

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
  | { type: 'pair'; left: Cell | null; right: Cell | null }
  | { type: 'note'; note: DiffNote; hunk: number };

/** Wie een opmerking schreef: de gebruiker of Claude (de review van de wachtrij). */
export type NoteAuthor = 'you' | 'claude';

/**
 * Een opmerking bij een regel van het bestand dat de diff toont. `side` is `new` voor het regelnummer van de nieuwe
 * versie en `old` voor dat van de oude; `line` is de laatste regel van een reeks.
 */
export interface DiffNote {
  id: string;
  author: NoteAuthor;
  side: 'new' | 'old';
  line: number;
  text: string;
  /** Een korte stand erachter, zoals "open" of "error"; leeg als er niets te zeggen is. */
  badge: string;
}

/** Het teken voor een regel: + erbij, - eraf, een spatie voor context. */
export function lineMarker(kind: LineKind): string {

  switch (kind) {
    case LineKind.LineAdded:
      return '+';
    case LineKind.LineDeleted:
      return '-';
    default:
      return ' ';
  }
}

/** De klasse voor de achtergrond van een regel: `is-added`, `is-deleted` of niets. */
export function lineKindClass(kind: LineKind | undefined): string {

  switch (kind) {
    case LineKind.LineAdded:
      return 'is-added';
    case LineKind.LineDeleted:
      return 'is-deleted';
    default:
      return '';
  }
}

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

/** Een reeks regels in een bestand, vanaf 1 en inclusief. */
export interface LineRange {
  start: number;
  end: number;
}

/** Welke regels van het bestand een stuk van de diff beslaat, aan beide kanten, voor "History of these lines". */
export interface DiffLines {
  /** De regels aan de oude kant (verwijderd en ongewijzigd); `null` als het alleen toegevoegde regels zijn. */
  old: LineRange | null;
  /** De regels aan de nieuwe kant (toegevoegd en ongewijzigd); `null` als het alleen verwijderde regels zijn. */
  new: LineRange | null;
  /**
   * De kopregel van de functie waar het stuk in staat: de eerste erboven in de hunk, of anders die
   * git achter de hunk-kop zette (de functie van het begin van de hunk). Leeg als die er niet is.
   */
  functionLine: string;
}

/**
 * De regels tussen twee regels van de diff ("hunk:regel", inclusief, in welke volgorde ook), aan
 * beide kanten. Zonder regels, alleen een hunk (de muis op de kop): alleen de functie van die hunk.
 */
export function diffLinesBetween(diff: FileDiff, from: string | null, to: string | null, hunk: number | null = null): DiffLines | null {

  const all = diff.hunks.flatMap((h, index) => h.lines.map((line, i) => ({ key: lineKey(index, i), hunk: index, line })));
  const keys = [from ?? to, to ?? from];
  const a = all.findIndex((entry) => entry.key === keys[0]);
  const b = all.findIndex((entry) => entry.key === keys[1]);

  if (a === -1 || b === -1) {
    const header = hunk === null ? undefined : diff.hunks[hunk]?.header;

    return header === undefined ? null : { old: null, new: null, functionLine: functionContext(header) };
  }

  const first = Math.min(a, b);
  const picked = all.slice(first, Math.max(a, b) + 1);
  const range = { old: rangeOf(picked.map((entry) => entry.line.oldNumber)), new: rangeOf(picked.map((entry) => entry.line.newNumber)) };
  // De functie aan de kant die gevolgd wordt (de nieuwe als die er is): de regels van de hunk tot
  // en met de eerste gekozen regel, zonder die van de andere kant.
  const hunkLines = all.slice(0, first + 1).filter((entry) => entry.hunk === all[first].hunk);
  const skipped = range.new === null ? LineKind.LineAdded : LineKind.LineDeleted;
  const side = hunkLines.filter((entry) => entry.line.kind !== skipped).map((entry) => entry.line.content);
  const found = functionLineAt(side, side.length - 1);

  // Geen kopregel in de hunk boven de regel: dan de functie die git achter de hunk-kop zette.
  return { ...range, functionLine: found === undefined ? functionContext(diff.hunks[all[first].hunk].header) : (found ?? '') };
}

/** De functie achter een hunk-kop: "@@ -1,3 +1,4 @@ func Een() {" geeft "func Een() {". */
export function functionContext(header: string): string {

  return /^@@ [^@]* @@(.*)$/.exec(header)?.[1].trim() ?? '';
}

/** De kleinste en grootste van de regelnummers; 0 betekent dat de regel aan die kant niet bestaat. */
function rangeOf(numbers: number[]): LineRange | null {

  // Niet Math.min(...numbers): een selectie over een hele grote diff zijn te veel argumenten.
  const present = numbers.filter((n) => n > 0);

  return present.length === 0 ? null : { start: present.reduce((a, b) => Math.min(a, b)), end: present.reduce((a, b) => Math.max(a, b)) };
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
