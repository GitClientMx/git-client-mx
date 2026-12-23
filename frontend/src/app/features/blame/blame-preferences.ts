import { Injectable } from '@angular/core';

import { BlameMoves } from '../../core/wails/backend';
import { ColorBy } from './blame-summary';
import { storedFlag, storedNumber, storedSignal } from '../../shared/storage';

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

  readonly ignoreRevs = storedFlag(IGNORE_REVS_KEY, true);
  readonly moves = storedSignal(MOVES_KEY, readMoves);
  readonly historyWidth = storedNumber(HISTORY_WIDTH_KEY, HISTORY_WIDTH);
  readonly colorBy = storedSignal(COLOR_BY_KEY, readColorBy);

  toggleIgnoreRevs(): void {

    this.ignoreRevs.update((ignore) => !ignore);
  }
}

function readColorBy(stored: string | null): ColorBy {

  return stored === 'commit' || stored === 'author' ? stored : 'age';
}

function readMoves(stored: string | null): BlameMoves {

  return stored === BlameMoves.BlameMovesFile || stored === BlameMoves.BlameMovesFiles ? stored : BlameMoves.BlameMovesOff;
}
