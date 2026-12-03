import { Injectable, effect, signal } from '@angular/core';

import { BlameMoves } from '../../core/wails/backend';
import { ColorBy } from './blame-summary';
import { readStored, writeStored } from '../../shared/storage';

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

  readonly ignoreRevs = signal(readStored(IGNORE_REVS_KEY) !== 'false');
  readonly moves = signal(readMoves());
  readonly historyWidth = signal(Number(readStored(HISTORY_WIDTH_KEY)) || HISTORY_WIDTH);
  readonly colorBy = signal(readColorBy());

  constructor() {

    effect(() => writeStored(IGNORE_REVS_KEY, String(this.ignoreRevs())));
    effect(() => writeStored(MOVES_KEY, this.moves()));
    effect(() => writeStored(HISTORY_WIDTH_KEY, String(this.historyWidth())));
    effect(() => writeStored(COLOR_BY_KEY, this.colorBy()));
  }

  toggleIgnoreRevs(): void {

    this.ignoreRevs.update((ignore) => !ignore);
  }
}

function readColorBy(): ColorBy {

  const stored = readStored(COLOR_BY_KEY);

  return stored === 'commit' || stored === 'author' ? stored : 'age';
}

function readMoves(): BlameMoves {

  const stored = readStored(MOVES_KEY);

  return stored === BlameMoves.BlameMovesFile || stored === BlameMoves.BlameMovesFiles ? stored : BlameMoves.BlameMovesOff;
}
