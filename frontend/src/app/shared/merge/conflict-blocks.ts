/** Een stuk tekst tussen twee conflictmarkeringen, als posities in de hele tekst. */
export interface Section {
  from: number;
  to: number;
  text: string;
}

/**
 * Eén conflict in een tekst met conflictmarkeringen:
 *
 * ```
 * <<<<<<< ons
 * (ours)
 * ||||||| basis      (alleen in de diff3- en zdiff3-stijl)
 * (base)
 * =======
 * (theirs)
 * >>>>>>> hun
 * ```
 */
export interface ConflictBlock {
  /** Het begin van de regel met `<<<<<<<`. */
  from: number;
  /** Het einde van de regel met `>>>>>>>`, na het regeleinde. */
  to: number;
  /** Het regelnummer (vanaf 1) van `<<<<<<<`. */
  line: number;
  ours: Section;
  /** `null` als de markeringen geen basis bevatten. */
  base: Section | null;
  theirs: Section;
  /** De regels met markeringen, voor de opmaak. */
  markers: readonly { from: number; to: number }[];
}

/** Wat er van een conflict overblijft. */
export type BlockChoice = 'ours' | 'theirs' | 'base' | 'ours-theirs' | 'theirs-ours';

type State = 'outside' | 'ours' | 'base' | 'theirs';

/**
 * Vindt de conflicten in `text` (met "\n" als regeleinde; een "\r" ervoor mag). Een blok dat niet
 * netjes afgesloten wordt, telt niet mee: dat is tekst die toevallig op een markering lijkt.
 */
export function parseConflicts(text: string): ConflictBlock[] {

  const blocks: ConflictBlock[] = [];
  let state: State = 'outside';
  let start = { from: 0, line: 0 };
  let markers: { from: number; to: number }[] = [];
  let sectionStart = 0;
  let ours: Section | null = null;
  let base: Section | null = null;
  let position = 0;
  let lineNumber = 1;

  while (position <= text.length) {
    const newline = text.indexOf('\n', position);
    const end = newline === -1 ? text.length : newline;
    const next = newline === -1 ? text.length + 1 : newline + 1;
    const line = text.slice(position, end);
    const marker = { from: position, to: end };
    const section = (to: number): Section => ({ from: sectionStart, to, text: text.slice(sectionStart, to) });

    if (isMarker(line, '<')) {
      // Ook midden in een blok: het vorige was dan niet compleet.
      state = 'ours';
      start = { from: position, line: lineNumber };
      markers = [marker];
      sectionStart = Math.min(next, text.length);
      base = null;
    } else if (state === 'ours' && isMarker(line, '|')) {
      ours = section(position);
      markers.push(marker);
      sectionStart = Math.min(next, text.length);
      state = 'base';
    } else if ((state === 'ours' || state === 'base') && isMarker(line, '=')) {
      if (state === 'ours') {
        ours = section(position);
      } else {
        base = section(position);
      }

      markers.push(marker);
      sectionStart = Math.min(next, text.length);
      state = 'theirs';
    } else if (state === 'theirs' && isMarker(line, '>') && ours !== null) {
      markers.push(marker);
      blocks.push({ from: start.from, to: Math.min(next, text.length), line: start.line, ours, base, theirs: section(position), markers });
      state = 'outside';
    }

    position = next;
    lineNumber++;
  }

  return blocks;
}

/** De tekst die een conflict vervangt bij een keuze. */
export function resolveBlock(block: ConflictBlock, choice: BlockChoice): string {

  switch (choice) {
    case 'ours':
      return block.ours.text;
    case 'theirs':
      return block.theirs.text;
    case 'base':
      return block.base?.text ?? '';
    case 'ours-theirs':
      return block.ours.text + block.theirs.text;
    case 'theirs-ours':
      return block.theirs.text + block.ours.text;
  }
}

/** Het blok waar `position` in staat, of anders het eerste erna; `-1` als er geen is. */
export function blockAt(blocks: readonly ConflictBlock[], position: number): number {

  return blocks.findIndex((block) => position < block.to);
}

/**
 * Een markering is zeven keer hetzelfde teken aan het begin van een regel. `=======` staat
 * alleen; achter de andere mag na een spatie een naam staan.
 */
function isMarker(line: string, char: '<' | '|' | '=' | '>'): boolean {

  const text = line.endsWith('\r') ? line.slice(0, -1) : line;

  if (!text.startsWith(char.repeat(7))) {
    return false;
  }

  return char === '=' ? text.length === 7 : text.length === 7 || text[7] === ' ';
}
