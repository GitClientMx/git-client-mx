import { kindOf } from '../../core/state/file-search-store';

/** Een stuk van een regel: wat de zoekopdracht raakte (`hit`) of de tekst ertussen. */
export interface TextPart {
  text: string;
  hit: boolean;
}

/** De regel in stukken, met wat `pattern` raakte apart, zodat een template het kan oplichten. */
export function highlightParts(text: string, pattern: RegExp | null): TextPart[] {

  const parts: TextPart[] = [];
  let from = 0;

  if (pattern !== null) {
    pattern.lastIndex = 0;

    for (let found = pattern.exec(text); found !== null && found[0] !== ''; found = pattern.exec(text)) {
      if (found.index > from) {
        parts.push({ text: text.slice(from, found.index), hit: false });
      }

      parts.push({ text: found[0], hit: true });
      from = found.index + found[0].length;
    }
  }

  return from < text.length || parts.length === 0 ? [...parts, { text: text.slice(from), hit: false }] : parts;
}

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
