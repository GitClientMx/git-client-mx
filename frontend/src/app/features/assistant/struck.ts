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

const FENCE_OPEN = /^<data-[0-9a-f]{16}>$/;

/**
 * Of regel `index` de afbakening is van tekst van anderen in een stuk, zoals `fenceAt` in Go: de eerste regel `<data-CODE>`
 * en de laatste regel `</data-CODE>` die hem sluit. Zo'n regel gaat altijd mee: zonder zou de tekst van anderen als tekst van
 * de app gelden. Een nagemaakte afbakening in de tekst zelf is een gewone regel.
 */
export function isFenceLine(part: PromptPart, index: number): boolean {

  if (!part.others) {
    return false;
  }

  const lines = partLines(part);
  const opening = lines.findIndex((line) => FENCE_OPEN.test(line));
  const last = lines.length - 1;

  if (opening < 0 || last <= opening || lines[last] !== `</${lines[opening].slice(1)}`) {
    return false;
  }

  return index === opening || index === last;
}

/**
 * De tekst van een stuk na het doorstrepen, zoals de backend hem verstuurt (`Prompt.User`). Alleen een optioneel stuk
 * kan korter worden, en de afbakening blijft staan. Geeft `null` als er niets van over is: het hele stuk is doorgestreept,
 * of alleen lege regels en de afbakening blijven staan.
 */
export function keptText(part: PromptPart, struck: ReadonlySet<string>): string | null {

  if (!part.optional) {
    return part.text;
  }

  if (struck.has(part.id)) {
    return null;
  }

  const lines = partLines(part);
  const kept = lines.map((_line, index) => index).filter((index) => isFenceLine(part, index) || !struck.has(lineId(part, index)));
  const left = kept.some((index) => !isFenceLine(part, index) && lines[index].trim() !== '');

  return left ? kept.map((index) => lines[index]).join('\n') : null;
}

/** Of er na het doorstrepen iets te lezen overblijft. Zonder optionele stukken gaat de tekst als geheel en kan hij niet leeg raken. */
export function hasRemaining(parts: readonly PromptPart[], struck: ReadonlySet<string>): boolean {

  const optional = parts.filter((part) => part.optional);

  return optional.length === 0 || optional.some((part) => keptText(part, struck) !== null);
}
