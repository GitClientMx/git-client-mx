import { FileDiff, LineKind } from '../../core/wails/backend';
import { Token, TokenKind, canHighlight, highlightLines } from '../syntax/highlight';
import { lineKey } from './diff-rows';
import { Segment } from './word-diff';

/** Zoveel regels van één diff worden gekleurd; wat daarna komt, blijft gewone tekst, zodat een enorm bestand snel blijft. */
export const MAX_COLORED_LINES = 5000;
/** Een hunk met een regel langer dan dit (een geminificeerd bestand) wordt niet gekleurd: één regel van megabytes is te traag. */
export const MAX_COLORED_LINE_LENGTH = 2000;

/** Een stuk van een regel in de weergave: de soort code, en of het woord veranderde ten opzichte van de andere kant. */
export interface Piece {
  text: string;
  kind: TokenKind;
  changed: boolean;
}

/** Het pad waarvan de extensie de taal bepaalt: dat van de nieuwe kant, of van de oude bij een verwijderd bestand. */
export function languagePath(diff: FileDiff): string {

  return diff.newPath !== '' && diff.newPath !== '/dev/null' ? diff.newPath : diff.oldPath;
}

/**
 * De gekleurde stukken per regel van een diff, onder de sleutel van die regel ("hunk:regel"). Elke kant wordt per hunk apart
 * gekleurd (oud: ongewijzigd en verwijderd, nieuw: ongewijzigd en toegevoegd), zodat een tekst of opmerking over meer regels
 * binnen een hunk goed loopt. Een tekst die in een eerdere hunk begint, kan fout kleuren: dat nemen we aan. Regels buiten de
 * grens (MAX_COLORED_LINES) en een taal die we niet kennen, staan niet in de uitkomst en blijven gewone tekst.
 */
export function diffTokens(diff: FileDiff): Map<string, Token[]> {

  const tokens = new Map<string, Token[]>();
  const path = languagePath(diff);

  if (!canHighlight(path)) {

    return tokens;
  }

  let budget = MAX_COLORED_LINES;

  for (let h = 0; h < diff.hunks.length; h++) {
    const lines = diff.hunks[h].lines;

    if (lines.length > budget) {
      break;
    }

    budget -= lines.length;

    if (lines.some((line) => line.content.length > MAX_COLORED_LINE_LENGTH)) {
      continue;
    }

    const before = highlightLines(lines.filter((line) => line.kind !== LineKind.LineAdded).map((line) => line.content), path);
    const after = highlightLines(lines.filter((line) => line.kind !== LineKind.LineDeleted).map((line) => line.content), path);
    let oldIndex = 0;
    let newIndex = 0;

    lines.forEach((line, i) => {
      // Een regel heeft maar aan één kant of aan beide een plek; de tellers lopen mee zoals de gefilterde lijsten.
      const old = line.kind === LineKind.LineAdded ? undefined : before[oldIndex++];
      const next = line.kind === LineKind.LineDeleted ? undefined : after[newIndex++];
      const picked = line.kind === LineKind.LineDeleted ? old : next;

      if (picked !== undefined && picked.length > 0) {
        tokens.set(lineKey(h, i), picked);
      }
    });
  }

  return tokens;
}

/**
 * Legt de kleur en de woordverschillen over elkaar: het resultaat knipt de regel op elke grens van een van beide, zodat een
 * veranderd woord zijn markering houdt (een tint op de achtergrond) boven de kleur van de code (de letters). Zonder een van
 * beide is dat de ander; zonder allebei `null`, en toont de weergave de gewone tekst.
 */
export function mergePieces(content: string, tokens: readonly Token[] | undefined, segments: readonly Segment[] | null): Piece[] | null {

  const colored = tokens !== undefined && tokens.length > 0 && tokens.reduce((sum, token) => sum + token.text.length, 0) === content.length;

  if (!colored && segments === null) {

    return null;
  }

  const kinds: Token[] = colored ? [...tokens] : [{ text: content, kind: '' }];
  const words: readonly Segment[] = segments ?? [{ text: content, changed: false }];
  const pieces: Piece[] = [];
  let k = 0;
  let w = 0;
  let kindLeft = kinds[0]?.text ?? '';
  let wordLeft = words[0]?.text ?? '';

  while (k < kinds.length && w < words.length) {
    const length = Math.min(kindLeft.length, wordLeft.length);

    if (length > 0) {
      pieces.push({ text: kindLeft.slice(0, length), kind: kinds[k].kind, changed: words[w].changed });
    }

    kindLeft = kindLeft.slice(length);
    wordLeft = wordLeft.slice(length);

    if (kindLeft === '') {
      k++;
      kindLeft = kinds[k]?.text ?? '';
    }

    if (wordLeft === '') {
      w++;
      wordLeft = words[w]?.text ?? '';
    }
  }

  return pieces;
}
