import { PromptPart } from '../../core/wails/backend';

/** Scheidt het id van een stuk van een regelnummer in de lijst van doorgestreepte onderdelen; zoals `LineMark` in Go. */
export const LINE_MARK = '#';

/** Het id van regel `index` (vanaf 0) van een stuk, zoals de backend het verwacht. */
export function lineId(part: PromptPart, index: number): string {

  return `${part.id}${LINE_MARK}${index}`;
}

/** De regels van een stuk, zoals de backend ze telt: gescheiden door een regeleinde. */
export function partLines(part: PromptPart): string[] {

  return part.text.split('\n');
}

/**
 * De tekst van een stuk na het doorstrepen, zoals de backend hem verstuurt (`Prompt.User`). Alleen een optioneel stuk
 * kan korter worden. Geeft `null` als er niets van over is: het hele stuk is doorgestreept, of alleen lege regels
 * blijven staan.
 */
export function keptText(part: PromptPart, struck: ReadonlySet<string>): string | null {

  if (!part.optional) {
    return part.text;
  }

  if (struck.has(part.id)) {
    return null;
  }

  const text = partLines(part)
    .filter((_line, index) => !struck.has(lineId(part, index)))
    .join('\n');

  return text.trim() === '' ? null : text;
}

/** Of er na het doorstrepen iets te lezen overblijft. Zonder optionele stukken gaat de tekst als geheel en kan hij niet leeg raken. */
export function hasRemaining(parts: readonly PromptPart[], struck: ReadonlySet<string>): boolean {

  const optional = parts.filter((part) => part.optional);

  return optional.length === 0 || optional.some((part) => keptText(part, struck) !== null);
}
