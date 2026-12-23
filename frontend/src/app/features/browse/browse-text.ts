import { FileContent } from '../../core/wails/backend';
import { isImagePath } from '../../shared/diff/diff-preferences';

/** Een binair of te groot bestand heeft geen tekst; van de afbeeldingen is alleen een SVG tekst. */
export function hasText(file: FileContent): boolean {

  return !file.binary && !file.tooLarge && (!isImagePath(file.path) || file.path.toLowerCase().endsWith('.svg'));
}

/** Of een pad een Markdown-bestand is, dat gerenderd te zien is. */
export function isMarkdownPath(path: string): boolean {

  return /\.(md|markdown|mdown|mkd)$/i.test(path);
}

/** Hoeveel regels een tekst heeft; het regeleinde achter de laatste regel begint geen nieuwe regel. */
export function lineCount(text: string): number {

  return text === '' ? 0 : text.replace(/\n$/, '').split('\n').length;
}

/** De regels (vanaf 0) waarin `needle` staat, hoofdletters gelijk; leeg bij een lege zoektekst. */
export function linesContaining(text: string, needle: string): ReadonlySet<number> {

  const wanted = needle.trim().toLowerCase();
  const hits = new Set<number>();

  if (wanted === '' || text === '') {
    return hits;
  }

  text.split('\n').forEach((line, index) => {
    if (line.toLowerCase().includes(wanted)) {
      hits.add(index);
    }
  });

  return hits;
}
