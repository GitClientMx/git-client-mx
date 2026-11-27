import { formatDate } from '@angular/common';

import { RecentRepository } from '../../core/wails/backend';

/**
 * De recente repositories op het startscherm (canvas D25): worktrees onder hun repository, mappen die er niet meer zijn
 * apart, en tijden zoals mensen ze zeggen.
 */

/** Een worktree van agents (`.claude/worktrees/x`) of van taken (`.task/x`) onder de map van zijn repository. */
const NESTED = /^(.*?)[\\/](\.claude[\\/]worktrees|\.task)[\\/]([^\\/]+)[\\/]?$/i;

/** Een recente repository met de worktrees eronder die ook in de lijst staan. */
export interface RecentGroup {
  repository: RecentRepository;
  /** Waar hij woont als hij zelf een worktree is ("worktree", "in .task"); leeg voor een gewone repository. */
  kind: string;
  worktrees: RecentWorktree[];
}

export interface RecentWorktree {
  repository: RecentRepository;
  kind: string;
  /** Het pad onder de repository: `.claude\worktrees\nov-27`. */
  relative: string;
}

export interface RecentList {
  groups: RecentGroup[];
  /** Mappen die er niet meer zijn; die staan samen op één regel. */
  missing: RecentRepository[];
}

/** De repository waar een worktree onder valt, of `null` als het pad geen worktree-map is. */
export function parentOf(path: string): { root: string; kind: string; relative: string } | null {

  const match = NESTED.exec(path);

  if (match === null) {
    return null;
  }

  const kind = match[2].toLowerCase() === '.task' ? 'in .task' : 'worktree';

  return { root: match[1], kind, relative: path.slice(match[1].length + 1) };
}

/**
 * Groepeert de recente repositories: elke worktree onder zijn repository als die ook in de lijst staat, anders los met
 * waar hij woont. De volgorde blijft die van de lijst (laatst geopend eerst). Met `filter` alleen wat in de naam of de
 * map het getypte heeft.
 */
export function recentList(recent: readonly RecentRepository[], filter = ''): RecentList {

  const query = filter.trim().toLowerCase();
  const matches = (
    item: RecentRepository,
  ): boolean => query === '' || item.name.toLowerCase().includes(query) || item.path.toLowerCase().includes(query);
  const present = recent.filter((item) => item.exists && matches(item));
  const roots = new Map<string, RecentGroup>();
  const groups: RecentGroup[] = [];
  const same = (a: string, b: string): boolean => a.replace(/[\\/]+$/, '').toLowerCase() === b.replace(/[\\/]+$/, '').toLowerCase();

  // Eerst de gewone repositories, zodat een worktree zijn repository vindt, ook als die later in de lijst staat.
  for (const item of present) {
    if (parentOf(item.path) === null) {
      roots.set(item.path.toLowerCase(), { repository: item, kind: '', worktrees: [] });
    }
  }

  for (const item of present) {
    const parent = parentOf(item.path);

    if (parent === null) {
      groups.push(roots.get(item.path.toLowerCase()) as RecentGroup);
      continue;
    }

    const home = [...roots.values()].find((group) => same(group.repository.path, parent.root));

    if (home === undefined) {
      groups.push({ repository: item, kind: parent.kind, worktrees: [] });
    } else {
      home.worktrees.push({ repository: item, kind: parent.kind, relative: parent.relative });
    }
  }

  return { groups, missing: query === '' ? recent.filter((item) => !item.exists) : [] };
}

/** Wanneer een repository open was: "today 20:25", "yesterday 09:10", "24 Nov" of "24 Nov 2025". */
export function whenText(date: Date, now = new Date()): string {

  const day = (value: Date): number => new Date(value.getFullYear(), value.getMonth(), value.getDate()).getTime();
  const days = Math.round((day(now) - day(date)) / 86_400_000);
  const time = formatDate(date, 'HH:mm', 'en-US');

  if (days === 0) {
    return `today ${time}`;
  }

  if (days === 1) {
    return `yesterday ${time}`;
  }

  return formatDate(date, date.getFullYear() === now.getFullYear() ? 'd MMM' : 'd MMM y', 'en-US');
}

/** "removed worktrees, mostly" als de meeste verdwenen mappen worktrees waren. */
export function missingText(missing: readonly RecentRepository[]): string {

  const count = missing.length;
  const worktrees = missing.filter((item) => parentOf(item.path) !== null).length;
  const head = count === 1 ? '1 folder no longer exists' : `${count} folders no longer exist`;

  if (worktrees === count) {
    return `${head} · ${count === 1 ? 'a removed worktree' : 'removed worktrees'}`;
  }

  return worktrees * 2 > count ? `${head} · removed worktrees, mostly` : head;
}
