import { plural } from '../../shared/format';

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
