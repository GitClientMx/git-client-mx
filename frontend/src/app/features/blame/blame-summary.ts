import { BlameCommit } from '../../core/wails/backend';
import { LineRange } from '../../shared/diff/diff-rows';
import { plural } from '../../shared/format';

/**
 * Wat Blame over een bestand samenvat (canvas D15): welke commits en auteurs de regels schreven, hoe oud ze zijn, en de
 * kleur van de streep per regel.
 */

/** Waarnaar de streep links van een regel kleurt. */
export type ColorBy = 'age' | 'commit' | 'author';

/** Eén regel zoals Blame hem toont. */
export interface BlameRow {
  line: number;
  text: string;
  commit: BlameCommit | null;
  /** Waar de regel stond in zijn commit: het regelnummer, en het pad in de ouder (voor "Blame before this change"). */
  origLine: number;
  previousPath: string;
  /** De eerste regel van een reeks met dezelfde commit: daar staat het onderwerp. */
  first: boolean;
  /** De tweede regel van een reeks: daar staan wie en wanneer. */
  second: boolean;
  /** Even of oneven reeks, voor de achtergrond. */
  odd: boolean;
}

/** Een commit met zijn regels in dit bestand. */
export interface CommitShare {
  commit: BlameCommit;
  lines: number;
  /** De aaneengesloten stukken, zoals 11–12 en 17. */
  places: LineRange[];
}

/** Een auteur met zijn regels in dit bestand. */
export interface AuthorShare {
  name: string;
  lines: number;
}

/** Hoe sterk de streep is per leeftijd, van de nieuwste naar de oudste kwart. */
const AGE_STRENGTH = [100, 65, 40, 18];

/** Het aantal kleuren in het palet van de graph (--graph-0 tot en met --graph-7). */
const GRAPH_COLORS = 8;

/** De commits met hun regels, de meeste regels eerst (bij gelijk aantal de nieuwste). */
export function commitShares(rows: readonly BlameRow[]): CommitShare[] {

  const byHash = new Map<string, { commit: BlameCommit; lines: number[] }>();

  for (const row of rows) {
    if (row.commit !== null) {
      const entry = byHash.get(row.commit.hash) ?? { commit: row.commit, lines: [] };

      entry.lines.push(row.line);
      byHash.set(row.commit.hash, entry);
    }
  }

  return [...byHash.values()]
    .map(({ commit, lines }) => ({ commit, lines: lines.length, places: places(lines) }))
    .sort((a, b) => b.lines - a.lines || time(b.commit) - time(a.commit));
}

/** Regelnummers (oplopend) als aaneengesloten stukken. */
export function places(lines: readonly number[]): LineRange[] {

  const ranges: LineRange[] = [];

  for (const line of lines) {
    const last = ranges.at(-1);

    if (last !== undefined && line === last.end + 1) {
      last.end = line;
    } else {
      ranges.push({ start: line, end: line });
    }
  }

  return ranges;
}

/** "lines 11–12 and 17". */
export function placesText(ranges: readonly LineRange[]): string {

  const parts = ranges.map((range) => (range.start === range.end ? `${range.start}` : `${range.start}–${range.end}`));
  const single = ranges.length === 1 && ranges[0].start === ranges[0].end;
  const word = single ? 'line' : 'lines';

  return parts.length <= 1 ? `${word} ${parts.join('')}` : `${word} ${parts.slice(0, -1).join(', ')} and ${parts.at(-1)}`;
}

/** De auteurs met hun regels, de meeste eerst. */
export function authorShares(rows: readonly BlameRow[]): AuthorShare[] {

  const byName = new Map<string, number>();

  for (const row of rows) {
    if (row.commit !== null) {
      byName.set(row.commit.authorName, (byName.get(row.commit.authorName) ?? 0) + 1);
    }
  }

  return [...byName.entries()].map(([name, lines]) => ({ name, lines })).sort((a, b) => b.lines - a.lines);
}

/** De auteurs in een zin: "Ann wrote all 17 lines" of "Ann wrote 12 lines, Bob 5". */
export function authorsText(authors: readonly AuthorShare[], total: number): string {

  if (authors.length === 0) {
    return 'No line is committed yet.';
  }

  if (authors.length === 1 && authors[0].lines === total) {
    return `${authors[0].name} wrote ${total === 1 ? 'the only line' : `all ${total} lines`}.`;
  }

  const [first, ...rest] = authors;

  return `${first.name} wrote ${plural(first.lines, 'line')}${rest.map((author) => `, ${author.name} ${author.lines}`).join('')}.`;
}

/** De kleur van de streep per commit (op hash), voor de gekozen manier van kleuren. */
export function commitColors(commits: readonly BlameCommit[], by: ColorBy): Map<string, string> {

  const colors = new Map<string, string>();

  if (by === 'age') {
    const newestFirst = [...commits].sort((a, b) => time(b) - time(a));

    newestFirst.forEach((commit, index) => {
      const quarter = Math.min(AGE_STRENGTH.length - 1, Math.floor((index * AGE_STRENGTH.length) / Math.max(1, newestFirst.length)));

      colors.set(commit.hash, `color-mix(in srgb, var(--color-accent) ${AGE_STRENGTH[quarter]}%, transparent)`);
    });

    return colors;
  }

  const keys: string[] = [];

  for (const commit of commits) {
    const key = by === 'author' ? commit.authorName : commit.hash;

    if (!keys.includes(key)) {
      keys.push(key);
    }

    colors.set(commit.hash, `var(--graph-${keys.indexOf(key) % GRAPH_COLORS})`);
  }

  return colors;
}

/** De leeftijd van de regels in een zin: de oudste, de nieuwste, en hoeveel er in de laatste week veranderden. */
export function ageText(rows: readonly BlameRow[], now: Date = new Date()): string {

  const times = rows.flatMap((row) => (row.commit === null ? [] : [time(row.commit)]));

  if (times.length === 0) {
    return 'No line is committed yet.';
  }

  const day = 24 * 60 * 60 * 1000;
  const days = (at: number): number => Math.max(0, Math.floor((now.getTime() - at) / day));
  const oldest = Math.min(...times);
  const newest = Math.max(...times);
  const recent = times.filter((at) => now.getTime() - at < 7 * day).length;

  return `Oldest line ${plural(days(oldest), 'day')} old, newest ${plural(days(newest), 'day')}. ${recent} of ${times.length} changed in the last week.`;
}

function time(commit: BlameCommit): number {

  return new Date(commit.authorTime).getTime();
}
