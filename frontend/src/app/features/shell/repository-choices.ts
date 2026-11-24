import { RecentRepository } from '../../core/wails/backend';
import { repositoryNameFromUrl } from '../start/new-repository';

/** Zoveel recente repositories staan er in het menu zolang er niets getypt is; de rest staat op het startscherm. */
const MAX_RECENT = 8;

/** Zoveel tinten heeft de tegel van een repository. */
const TONES = 5;

/**
 * De recente repositories voor het menu: zonder de open repository en zonder mappen die er niet meer zijn. Die laatste staan met
 * een knop om ze te vergeten op het startscherm; in het menu waren ze alleen ruis (uitgegrijsd en niet te openen).
 *
 * Met `filter` alle repositories waarvan de naam of de map het getypte bevat; zonder de eerste acht.
 */
export function menuRecent(recent: readonly RecentRepository[], openRoot: string | undefined, filter = ''): RecentRepository[] {

  const query = filter.trim().toLowerCase();
  const usable = recent.filter((r) => r.exists && r.path !== openRoot);

  if (query === '') {
    return usable.slice(0, MAX_RECENT);
  }

  return usable.filter((r) => r.name.toLowerCase().includes(query) || r.path.toLowerCase().includes(query));
}

/** Of het getypte een adres is om te klonen: HTTPS, `ssh://`, `git://` of `git@host:pad`. */
export function looksLikeAddress(text: string): boolean {

  const value = text.trim();

  return /^(https?|ssh|git):\/\/\S+\/\S+$/i.test(value) || /^[\w.-]+@[\w.-]+:\S+$/.test(value);
}

/** Wat er bij een kloon staat: de naam van de nieuwe map, en waarvandaan ("codeberg.org/MartijnSchimmel"). */
export function cloneSource(url: string): { name: string; from: string } {

  const value = url.trim();
  const rest = value
    .replace(/^[a-z]+:\/\//i, '')
    .replace(/^[^@/]+@/, '')
    .replace(/(\.git)?\/*$/i, '');
  const cut = Math.max(rest.lastIndexOf('/'), rest.lastIndexOf(':'));

  return { name: repositoryNameFromUrl(value), from: cut > 0 ? rest.slice(0, cut).replace(':', '/') : rest };
}

/** De tint van de tegel van een repository: steeds dezelfde voor dezelfde naam. */
export function toneOf(name: string): number {

  let hash = 0;

  for (const char of name) {
    hash = (hash * 31 + char.charCodeAt(0)) % 9973;
  }

  return hash % TONES;
}

/** De letter op de tegel. */
export function letterOf(name: string): string {

  return (name.match(/[a-z0-9]/i)?.[0] ?? '?').toUpperCase();
}
