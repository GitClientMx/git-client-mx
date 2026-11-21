import { FileDiff } from '../../core/wails/backend';
import { DiffLines, LineRange } from '../../shared/diff/diff-rows';

/** Waar een lokaal gesprek (nice 65) op staat: de kant, de regels en de tekst ervan. */
export interface ReviewTarget {
  side: 'new' | 'old';
  line: number;
  /** De laatste regel; 0 als het één regel is. */
  endLine: number;
  /** De tekst van de regels, om ze terug te vinden als ze verschuiven. */
  code: string;
}

/**
 * Het gesprek bij de geselecteerde regels van de diff. De nieuwe kant gaat voor: commentaar gaat bijna altijd over wat
 * de agent schreef. Alleen verwijderde regels geven de oude kant. `null` als er geen regels zijn, zoals bij een
 * klik op een hunk-kop.
 */
export function reviewTarget(diff: FileDiff, lines: DiffLines): ReviewTarget | null {

  const side = lines.new === null ? 'old' : 'new';
  const range: LineRange | null = lines.new ?? lines.old;

  if (range === null) {
    return null;
  }

  const texts: string[] = [];

  for (const hunk of diff.hunks) {
    for (const line of hunk.lines) {
      const number = side === 'new' ? line.newNumber : line.oldNumber;

      if (number >= range.start && number <= range.end && number > 0) {
        texts.push(line.content);
      }
    }
  }

  return { side, line: range.start, endLine: range.end > range.start ? range.end : 0, code: texts.join('\n') };
}
