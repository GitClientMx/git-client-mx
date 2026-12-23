import { Blame } from '../../core/wails/backend';
import { LineRange } from '../../shared/diff/diff-rows';
import { plural, timeAgo } from '../../shared/format';
import { BlameRow } from './blame-summary';

/** De hash die git geeft voor regels die nog niet gecommit zijn. */
export const UNCOMMITTED = '0000000000000000000000000000000000000000';

/** De regels zoals Blame ze toont: met hun commit, en of ze een reeks van dezelfde commit beginnen. */
export function blameRows(blame: Blame | null): BlameRow[] {

  if (blame === null) {
    return [];
  }

  const commits = new Map(blame.commits.map((commit) => [commit.hash, commit]));
  let previous = '';
  let odd = true;
  let run = 0;

  return blame.lines.map((line) => {
    const first = line.commit !== previous;

    if (first) {
      odd = !odd;
      previous = line.commit;
      run = 0;
    }

    run++;

    return {
      line: line.line,
      text: line.text,
      commit: line.commit === UNCOMMITTED ? null : (commits.get(line.commit) ?? null),
      origLine: line.origLine,
      previousPath: line.previousPath || blame.path,
      first,
      second: run === 2,
      odd,
    };
  });
}

/** Hoeveel regels uit hoeveel commits en van hoeveel auteurs, wat nog niet gecommit is, en wanneer het laatst; voor de kop. */
export function blameCounts(blame: Blame, now = new Date()): string[] {

  // Eén keer door de regels: per commit opnieuw zoeken liep bij een groot bestand met veel commits kwadratisch.
  const hashes = new Set(blame.lines.map((line) => line.commit));
  const used = blame.commits.filter((commit) => hashes.has(commit.hash));
  const authors = new Set(used.map((commit) => commit.authorName));
  const uncommitted = blame.lines.filter((line) => line.commit === UNCOMMITTED).length;
  const newest = Math.max(...used.map((commit) => new Date(commit.authorTime).getTime()));
  const parts = [`${plural(blame.lines.length, 'line')} from ${plural(used.length, 'commit')} by ${plural(authors.size, 'author')}`];

  if (uncommitted > 0) {
    parts.push(`${uncommitted} not committed yet`);
  }

  if (used.length > 0) {
    parts.push(`last changed ${timeAgo(new Date(newest), now)}`);
  }

  return parts;
}

/** "12-20" of "12" uit de URL; `null` als het geen geldige regels zijn. */
export function parseRange(text: string | null): LineRange | null {

  const match = /^(\d+)(?:-(\d+))?$/.exec(text ?? '');

  if (match === null) {
    return null;
  }

  const start = Number(match[1]);
  const end = Number(match[2] ?? match[1]);

  return start < 1 || end < start ? null : { start, end };
}

/** Of twee reeksen regels dezelfde zijn; voor `equal` van een computed. */
export function sameRange(a: LineRange | null, b: LineRange | null): boolean {

  return a === b || (a !== null && b !== null && a.start === b.start && a.end === b.end);
}

/** De eerste regel van de vraag van een agent, zonder "Request: ", voor in het menu. */
export function firstLine(intent: string): string {

  const line = intent.split('\n')[0].replace(/^Request:\s*/, '');

  return line.length > 80 ? `${line.slice(0, 79)}…` : line;
}
