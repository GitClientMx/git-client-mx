import { FileDiff, LineKind } from '../../core/wails/backend';
import { lineKey } from './diff-rows';

/** Een stuk van een regel: gelijk aan de andere kant, of veranderd. */
export interface Segment {
  text: string;
  changed: boolean;
}

/** Langer dan dit vergelijkt de diff niet per woord: te traag, en zelden zinnig. */
const MAX_LINE = 500;
/** Grootste aantal woordparen voor de LCS-tabel. */
const MAX_CELLS = 40_000;
/** Minder gemeen dan dit (als deel van de langste regel): dan is de regel gewoon anders. */
const MIN_COMMON = 0.3;

/** Woorden, witruimte en losse leestekens: de stukken waarop vergeleken wordt. */
export function tokenize(line: string): string[] {

  return line.match(/[\p{L}\p{N}_]+|\s+|[^\p{L}\p{N}_\s]/gu) ?? [];
}

/**
 * Wat er binnen een regel veranderde, voor beide kanten. `null` als de regels te lang zijn of te
 * weinig gemeen hebben: dan zegt een markering per woord niets meer.
 */
export function wordDiff(before: string, after: string): { before: Segment[]; after: Segment[] } | null {

  if (before.length > MAX_LINE || after.length > MAX_LINE || before === after) {
    return null;
  }

  const a = tokenize(before);
  const b = tokenize(after);

  if (a.length * b.length > MAX_CELLS) {
    return null;
  }

  // LCS van achteren naar voren, zodat het terugwandelen van voren kan.
  const table = Array.from({ length: a.length + 1 }, () => new Uint16Array(b.length + 1));

  for (let i = a.length - 1; i >= 0; i--) {
    for (let j = b.length - 1; j >= 0; j--) {
      table[i][j] = a[i] === b[j] ? table[i + 1][j + 1] + 1 : Math.max(table[i + 1][j], table[i][j + 1]);
    }
  }

  const left: Segment[] = [];
  const right: Segment[] = [];
  let common = 0;
  let i = 0;
  let j = 0;

  while (i < a.length || j < b.length) {
    if (i < a.length && j < b.length && a[i] === b[j]) {
      push(left, a[i], false);
      push(right, b[j], false);
      common += a[i].length;
      i++;
      j++;
    } else if (j < b.length && (i === a.length || table[i][j + 1] >= table[i + 1][j])) {
      push(right, b[j++], true);
    } else {
      push(left, a[i++], true);
    }
  }

  if (common < MIN_COMMON * Math.max(before.length, after.length)) {
    return null;
  }

  return { before: left, after: right };
}

/** Voegt een stuk toe, en plakt het aan het vorige als dat dezelfde soort is. */
function push(segments: Segment[], text: string, changed: boolean): void {

  const last = segments.at(-1);

  if (last?.changed === changed) {
    last.text += text;
  } else {
    segments.push({ text, changed });
  }
}

/**
 * De stukken per gewijzigde regel van een diff, onder de sleutel van die regel. Een blok
 * verwijderde regels gevolgd door toegevoegde wordt regel voor regel gekoppeld, net als in de
 * weergave naast elkaar; regels zonder tegenhanger krijgen geen stukken.
 */
export function lineSegments(diff: FileDiff): Map<string, Segment[]> {

  const segments = new Map<string, Segment[]>();

  diff.hunks.forEach((hunk, h) => {
    let deleted: number[] = [];
    let added: number[] = [];

    const flush = (): void => {
      for (let k = 0; k < Math.min(deleted.length, added.length); k++) {
        const pair = wordDiff(hunk.lines[deleted[k]].content, hunk.lines[added[k]].content);

        if (pair !== null) {
          segments.set(lineKey(h, deleted[k]), pair.before);
          segments.set(lineKey(h, added[k]), pair.after);
        }
      }

      deleted = [];
      added = [];
    };

    hunk.lines.forEach((line, i) => {
      if (line.kind === LineKind.LineDeleted) {
        if (added.length > 0) {
          flush();
        }

        deleted.push(i);
      } else if (line.kind === LineKind.LineAdded) {
        added.push(i);
      } else {
        flush();
      }
    });

    flush();
  });

  return segments;
}
