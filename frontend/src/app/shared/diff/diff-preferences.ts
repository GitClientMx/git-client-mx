import { Injectable, effect, signal } from '@angular/core';

const IGNORE_WHITESPACE_KEY = 'diff-ignore-whitespace';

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
  readonly ignoreWhitespace = signal(read(IGNORE_WHITESPACE_KEY) === 'true');

  constructor() {

    effect(() => write(IGNORE_WHITESPACE_KEY, String(this.ignoreWhitespace())));
  }

  toggleWhitespace(): void {

    this.ignoreWhitespace.update((ignore) => !ignore);
  }
}

function read(key: string): string | null {

  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}

function write(key: string, value: string): void {

  try {
    localStorage.setItem(key, value);
  } catch {
    // Zonder opslag geldt de keuze alleen deze sessie.
  }
}
