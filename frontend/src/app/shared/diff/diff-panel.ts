import { ChangeDetectionStrategy, Component, computed, inject, input, linkedSignal, output } from '@angular/core';

import { AppError } from '../../core/wails/app-error';
import { FileDiff, ImagePair } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { Icon } from '../ui/icon';
import { DiffPreferences } from './diff-preferences';
import { DiffMode, DiffViewer, HunkAction, LineToggle } from './diff-viewer';
import { ImageDiff } from './image-diff';

/**
 * De diff van één bestand met een kop erboven: het pad (met het oude pad bij een hernoeming),
 * waar de diff over gaat, en de keuze onder elkaar of naast elkaar. Toont ook de gevallen zonder
 * tekst-diff: binair, te groot, alleen hernoemd of alleen een andere modus.
 *
 * Met `selectable` en `hunkActions` zijn regels en hunks te kiezen (zie DiffViewer); een balk met
 * acties voor de gekozen regels komt via `<ng-content select="[diffToolbar]">` onder de kop, en
 * knoppen voor het hele bestand via `[diffActions]` in de kop.
 */
@Component({
  selector: 'app-diff-panel',
  imports: [DiffViewer, ImageDiff, Icon],
  templateUrl: './diff-panel.html',
  styleUrl: './diff-panel.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DiffPanel {

  /** Het bestand; `null` als er niets gekozen is. */
  readonly path = input<string | null>(null);
  readonly origPath = input('');
  /** Waar de diff over gaat, zoals "Gestaged" of een korte hash; leeg voor geen label. */
  readonly label = input('');
  readonly diff = input<FileDiff | null>(null);
  /** Bij een gewijzigde afbeelding: voor en na, in plaats van de melding dat het binair is. */
  readonly images = input<ImagePair | null>(null);
  readonly loading = input(false);
  readonly error = input<AppError | null>(null);
  /** Een melding in plaats van de diff, zoals bij een conflict. */
  readonly notice = input<string | null>(null);
  /** Onder welke sleutel de keuze onder elkaar of naast elkaar onthouden wordt. */
  readonly storageKey = input('diff-mode');
  readonly emptyMessage = input('Kies een bestand om de wijzigingen te zien.');
  readonly selectable = input(false);
  readonly selected = input<ReadonlySet<string>>(new Set());
  readonly hunkActions = input<HunkAction[]>([]);

  readonly toggleLine = output<LineToggle>();
  readonly hunkAction = output<{ hunk: number; action: string }>();

  protected readonly preferences = inject(DiffPreferences);

  /** Begint met de onthouden keuze; setMode past hem aan en onthoudt de nieuwe. */
  protected readonly mode = linkedSignal<DiffMode>(() => (read(this.storageKey()) === 'split' ? 'split' : 'unified'));
  protected readonly errorMessage = computed(() => {
    const error = this.error();

    return error === null ? null : describeError(error);
  });

  protected setMode(mode: DiffMode): void {

    this.mode.set(mode);
    write(this.storageKey(), mode);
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
