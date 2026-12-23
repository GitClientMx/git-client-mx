import { kindOf } from '../../core/state/file-search-store';

/** De map van een pad, met de slash, en de bestandsnaam: de naam is wat je zoekt, de map is context. */
export function splitFile(path: string): { directory: string; file: string } {

  const slash = path.lastIndexOf('/') + 1;

  return { directory: path.slice(0, slash), file: path.slice(slash) };
}

/** De letters in het tegeltje van een bestand: de extensie, kort. */
export function fileBadge(path: string): string {

  return kindOf(path).slice(1, 4).toUpperCase() || 'TXT';
}

/** De beginletters van een naam, voor het rondje: "Martijn Schimmel" wordt "MS". */
export function initials(name: string): string {

  const words = name.trim().split(/\s+/).filter((word) => word !== '');

  return ((words.at(0)?.[0] ?? '') + (words.length > 1 ? (words.at(-1)?.[0] ?? '') : '')).toUpperCase() || '?';
}
