import { Injectable, effect, signal } from '@angular/core';

import { BlameMoves } from '../../core/wails/backend';
import { ColorBy } from './blame-summary';

const IGNORE_REVS_KEY = 'blame-ignore-revs';
const MOVES_KEY = 'blame-moves';
const HISTORY_WIDTH_KEY = 'blame-history-width';
const COLOR_BY_KEY = 'blame-color-by';

/** Zo breed is het paneel met de regelgeschiedenis als er niets onthouden is, in pixels. */
const HISTORY_WIDTH = 420;

/**
 * Keuzes in de toolbar van Blame, onthouden per gebruiker op deze machine: commits uit
 * `.git-blame-ignore-revs` overslaan (standaard aan), verplaatste regels volgen (standaard uit),
 * hoe breed de kolom rechts is, en waarnaar de streep bij elke regel kleurt (standaard de leeftijd).
 */
@Injectable({ providedIn: 'root' })
export class BlamePreferences {

  readonly ignoreRevs = signal(read(IGNORE_REVS_KEY) !== 'false');
  readonly moves = signal(readMoves());
  readonly historyWidth = signal(Number(read(HISTORY_WIDTH_KEY)) || HISTORY_WIDTH);
  readonly colorBy = signal(readColorBy());

  constructor() {

    effect(() => write(IGNORE_REVS_KEY, String(this.ignoreRevs())));
    effect(() => write(MOVES_KEY, this.moves()));
    effect(() => write(HISTORY_WIDTH_KEY, String(this.historyWidth())));
    effect(() => write(COLOR_BY_KEY, this.colorBy()));
  }

  toggleIgnoreRevs(): void {

    this.ignoreRevs.update((ignore) => !ignore);
  }
}

function readColorBy(): ColorBy {

  const stored = read(COLOR_BY_KEY);

  return stored === 'commit' || stored === 'author' ? stored : 'age';
}

function readMoves(): BlameMoves {

  const stored = read(MOVES_KEY);

  return stored === BlameMoves.BlameMovesFile || stored === BlameMoves.BlameMovesFiles ? stored : BlameMoves.BlameMovesOff;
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
