import { CdkMenuItemCheckbox, CdkMenuItemRadio } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, inject, input } from '@angular/core';

import { BlameMoves } from '../../core/wails/backend';
import { DiffPreferences } from '../../shared/diff/diff-preferences';
import { Icon } from '../../shared/ui/icon';
import { BlamePreferences } from './blame-preferences';

/** De keuzes voor verplaatste regels, met hun uitleg. */
const MOVES: { value: BlameMoves; label: string; hint: string }[] = [
  { value: BlameMoves.BlameMovesOff, label: "Don't follow", hint: 'A moved line belongs to the commit that moved it' },
  { value: BlameMoves.BlameMovesFile, label: 'Within this file', hint: 'Lines moved or copied within the file keep their commit (-M)' },
  { value: BlameMoves.BlameMovesFiles, label: 'From other files too', hint: 'Also lines from files changed in the same commit (-C)' },
];

/**
 * De keuzes onder Options in Blame: of hij verplaatste regels volgt, of de code kleurt, en (alleen als de repository
 * `.git-blame-ignore-revs` heeft) of hij de commits daarin overslaat. De app onthoudt ze; de pagina zet de items in een `cdkMenu`.
 */
@Component({
  selector: 'app-blame-options-menu-items',
  imports: [CdkMenuItemCheckbox, CdkMenuItemRadio, Icon],
  templateUrl: './blame-options-menu-items.html',
  styles: ':host { display: contents; }',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class BlameOptionsMenuItems {

  protected readonly preferences = inject(BlamePreferences);
  protected readonly diffPreferences = inject(DiffPreferences);

  /** Of de repository `.git-blame-ignore-revs` heeft. */
  readonly ignoreRevsFile = input.required<boolean>();

  protected readonly moves = MOVES;
}
