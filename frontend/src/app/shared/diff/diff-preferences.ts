import { Injectable } from '@angular/core';
import { storedFlag, storedSignal } from '../storage';

const IGNORE_WHITESPACE_KEY = 'diff-ignore-whitespace';
const SPLIT_RATIO_KEY = 'diff-split-ratio';
const STRUCTURE_KEY = 'diff-structure';
const SYNTAX_KEY = 'diff-syntax';

/** Naast elkaar: de oude kant is minstens een tiende en hooguit negen tienden van het geheel. */
const SPLIT_RATIO_MIN = 0.1;
const SPLIT_RATIO_MAX = 0.9;

/** De afbeeldingen die de app naast elkaar kan tonen, op extensie. */
const IMAGE_EXTENSIONS = new Set(['png', 'jpg', 'jpeg', 'gif', 'webp', 'avif', 'bmp', 'ico', 'svg']);

/** Of een pad een afbeelding is die de diff naast elkaar kan tonen. */
export function isImagePath(path: string): boolean {

  return IMAGE_EXTENSIONS.has(path.split('.').pop()?.toLowerCase() ?? '');
}

/**
 * Keuzes voor elke diff in de app, onthouden per machine. Witruimte negeren geldt overal tegelijk:
 * bij Wijzigingen, Historie en Stashes.
 */
@Injectable({ providedIn: 'root' })
export class DiffPreferences {

  /** Verschillen in witruimte weglaten; regels stagen kan dan niet. */
  readonly ignoreWhitespace = storedFlag(IGNORE_WHITESPACE_KEY, false);
  /** De structuurweergave: een samenvatting boven de diff en verplaatste blokken gedempt. Uit is de gewone diff. */
  readonly structure = storedFlag(STRUCTURE_KEY, false);
  /** Kleur voor code in de diff en in Blame (commentaar, tekst, getallen, sleutelwoorden). Standaard aan. */
  readonly syntax = storedFlag(SYNTAX_KEY, true);
  /** Naast elkaar: hoe breed de oude kant is, als deel van de hele breedte. */
  readonly splitRatio = storedSignal(SPLIT_RATIO_KEY, readSplitRatio);

  /** Zet de verhouding, binnen de grenzen; half om half als hij niet te lezen is. */
  setSplitRatio(ratio: number): void {

    this.splitRatio.set(clampRatio(ratio));
  }

  toggleStructure(): void {

    this.structure.update((on) => !on);
  }

  toggleSyntax(): void {

    this.syntax.update((on) => !on);
  }

  toggleWhitespace(): void {

    this.ignoreWhitespace.update((ignore) => !ignore);
  }
}

function readSplitRatio(stored: string | null): number {

  return stored === null ? 0.5 : clampRatio(Number(stored));
}

function clampRatio(ratio: number): number {

  return Number.isFinite(ratio) ? Math.min(SPLIT_RATIO_MAX, Math.max(SPLIT_RATIO_MIN, ratio)) : 0.5;
}
