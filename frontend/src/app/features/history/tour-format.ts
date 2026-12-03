import { Tour, TourDir, TourMapStatus } from '../../core/wails/backend';
import { plural, shortHash } from '../../shared/format';

const DAY = 24 * 60 * 60 * 1000;

/** Hoe lang geleden iets was, grof: "today", "3 days ago", "2 months ago". */
export function recency(date: Date, now: Date): string {

  const days = Math.floor((now.getTime() - date.getTime()) / DAY);

  if (days < 1) {

    return 'today';
  }

  if (days < 30) {

    return `${plural(days, 'day')} ago`;
  }

  if (days < 365) {

    return `${plural(Math.floor(days / 30), 'month')} ago`;
  }

  return `${plural(Math.floor(days / 365), 'year')} ago`;
}

/** De naam van een map voor de schermen: de root heet "(root files)", de rest krijgt een slash. */
export function dirLabel(path: string): string {

  return path === '.' ? '(root files)' : `${path}/`;
}

/** Het venster kort, voor de schakelaar (canvas D29): "3 m", "12 m", "2 y". */
export function windowLabel(months: number): string {

  return months > 12 && months % 12 === 0 ? `${months / 12} y` : `${months} m`;
}

/** De breedte van een balk in procenten van de grootste; een balk met iets erin is altijd even te zien. */
export function share(value: number, max: number): number {

  if (max <= 0 || value <= 0) {

    return 0;
  }

  return Math.max(2, Math.round((value / max) * 100));
}

/** De naam van een map midden in een zin. */
function inSentence(path: string): string {

  return path === '.' ? 'the root files' : `${path}/`;
}

/**
 * De ene zin bovenaan de tour (canvas D29): hoeveel commits, door wie als het er één was, waar het meeste werk zat, en of die
 * twee mappen meestal samen veranderen. Het aantal auteurs over de hele repository kent de tour niet, dus alleen "all by"
 * als elke map één en dezelfde auteur heeft.
 */
export function tourSentence(tour: Tour): string {

  const window = plural(tour.months, 'month');

  if (tour.commits === 0) {

    return `No commits in the last ${window}.`;
  }

  const dirs = tour.dirs.filter((dir) => dir.depth === 1 && dir.commits > 0).sort((a, b) => b.commits - a.commits);
  const names = new Set(dirs.map((dir) => dir.top.name));
  const solo = dirs.length > 0 && names.size === 1 && dirs.every((dir) => dir.authors <= 1);
  const count = `${plural(tour.commits, 'commit')} in ${window}${solo ? `, all by ${dirs[0].top.name}` : ''}.`;
  const [first, second] = dirs;

  if (first === undefined) {

    return count;
  }

  if (second === undefined || second.commits * 4 < first.commits) {

    return `${count} Most of it in ${inSentence(first.path)}.`;
  }

  return `${count} Most of it in ${inSentence(first.path)} and ${inSentence(second.path)}${together(tour, first, second) ? ', and they usually change together' : ''}.`;
}

/** Of twee mappen in minstens de helft van de commits van de kleinste samen veranderden. */
function together(tour: Tour, first: TourDir, second: TourDir): boolean {

  const pair = tour.pairs.find((item) => (item.a === first.path && item.b === second.path) || (item.a === second.path && item.b === first.path));

  return pair !== undefined && pair.commits * 2 >= Math.min(first.commits, second.commits);
}

/** De stand van de kaart in ARCHITECTURE.md als één regel, met een kleur: verouderd, bij, of (nog) geen kaart. */
export interface MapLine {
  tone: 'warn' | 'ok' | 'none';
  text: string;
}

/** Zegt hoe de kaart in ARCHITECTURE.md ervoor staat (canvas D29, de kaart rechtsonder). */
export function mapLine(status: TourMapStatus): MapLine {

  if (!status.exists) {

    return { tone: 'none', text: `There is no ${status.file} yet.` };
  }

  if (!status.hasMap) {

    return { tone: 'none', text: `${status.file} has no map from history yet.` };
  }

  if (!status.stale) {

    return { tone: 'ok', text: `Its map from ${status.date} is up to date.` };
  }

  if (status.behind < 0) {

    return { tone: 'warn', text: `Its map from ${status.date} was made at ${shortHash(status.commit)}, a commit that is no longer in the history.` };
  }

  return { tone: 'warn', text: `Its map from ${status.date} is ${plural(status.behind, 'commit')} behind${status.days > 0 ? ` (${plural(status.days, 'day')})` : ''}.` };
}

/** Wanneer de tour gemaakt is: "today 15:46" op dezelfde dag, anders "2026-11-22 10:00". */
export function madeText(date: Date, now: Date): string {

  const pad = (value: number): string => String(value).padStart(2, '0');
  const time = `${pad(date.getHours())}:${pad(date.getMinutes())}`;

  if (date.toDateString() === now.toDateString()) {

    return `today ${time}`;
  }

  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${time}`;
}
