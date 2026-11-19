import { Clipboard } from '@angular/cdk/clipboard';
import { CdkContextMenuTrigger, CdkMenu, CdkMenuItem, CdkMenuItemCheckbox, CdkMenuItemRadio } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, DestroyRef, ElementRef, computed, inject, input, linkedSignal, output, signal } from '@angular/core';

import { AppError } from '../../core/wails/app-error';
import { FileDiff, ImagePair } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { Icon, IconName } from '../ui/icon';
import { beforeContextMenus, linesAt, selectedTextAt } from '../ui/selection';
import { DiffPreferences } from './diff-preferences';
import { DiffLines, diffLinesBetween } from './diff-rows';
import { DiffSummary } from './diff-summary';
import { DiffMode, DiffViewer, HunkAction, LineToggle } from './diff-viewer';
import { ImageDiff } from './image-diff';

/** Een actie van de pagina in het contextmenu van de diff, zoals historie of de gekozen regels stagen. */
export interface DiffMenuAction {
  label: string;
  icon: IconName;
  /** Een uitleg onder het label, zoals de regels of de functie waar het om gaat. */
  hint?: string;
  disabled?: boolean;
  run: () => void;
}

/**
 * De diff van één bestand met een kop erboven: het pad (met het oude pad bij een hernoeming),
 * waar de diff over gaat, en de keuze onder elkaar of naast elkaar. Toont ook de gevallen zonder
 * tekst-diff: binair, te groot, alleen hernoemd of alleen een andere modus, een submodule (de
 * commits ervoor en erna) en een bestand in Git LFS (de grootte in plaats van de pointer).
 *
 * Met `selectable` en `hunkActions` zijn regels en hunks te kiezen (zie DiffViewer); een balk met
 * acties voor de gekozen regels komt via `<ng-content select="[diffToolbar]">` onder de kop, en
 * knoppen voor het hele bestand via `[diffActions]` in de kop.
 *
 * Een rechtsklik opent een menu: de geselecteerde tekst kopiëren, de acties van de hunk onder de
 * muis, de acties voor de regels daar (`lineMenu`), de acties van de pagina (`menuActions`, in
 * groepen met een streep ertussen), het pad kopiëren en de weergave.
 *
 * De regels van `lineMenu` zijn de geselecteerde regels als de klik op de selectie valt, en anders
 * de regel onder de muis; zo kiest de gebruiker regels door hun tekst te selecteren.
 */
@Component({
  selector: 'app-diff-panel',
  imports: [DiffViewer, DiffSummary, ImageDiff, Icon, CdkContextMenuTrigger, CdkMenu, CdkMenuItem, CdkMenuItemCheckbox, CdkMenuItemRadio],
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
  readonly emptyMessage = input('Select a file to see its changes.');
  readonly selectable = input(false);
  readonly selected = input<ReadonlySet<string>>(new Set());
  readonly hunkActions = input<HunkAction[]>([]);
  /** De acties van de pagina in het contextmenu, per groep. */
  readonly menuActions = input<DiffMenuAction[][]>([]);
  /** De acties voor de regels onder de muis of in de selectie, zoals "History of these lines". */
  readonly lineMenu = input<((lines: DiffLines) => DiffMenuAction[]) | null>(null);

  readonly toggleLine = output<LineToggle>();
  readonly hunkAction = output<{ hunk: number; action: string }>();

  protected readonly preferences = inject(DiffPreferences);
  protected readonly clipboard = inject(Clipboard);

  /** Waar de rechtsklik op viel: de geselecteerde tekst daar, de hunk en de regels. */
  protected readonly menuTarget = signal<{ text: string; hunk: number | null; lines: DiffLines | null }>({ text: '', hunk: null, lines: null });

  /** De acties van `lineMenu` voor de regels waar de rechtsklik op viel. */
  protected readonly lineActions = computed(() => {
    const lines = this.menuTarget().lines;
    const menu = this.lineMenu();

    return lines === null || menu === null ? [] : menu(lines);
  });

  /** De tekst van een LFS-pointer tonen in plaats van "LFS object"; weer uit bij een andere diff. */
  protected readonly pointerText = linkedSignal({ source: this.diff, computation: () => false });

  /** Begint met de onthouden keuze; setMode past hem aan en onthoudt de nieuwe. */
  protected readonly mode = linkedSignal<DiffMode>(() => (read(this.storageKey()) === 'split' ? 'split' : 'unified'));
  protected readonly errorMessage = errorText(this.error);

  constructor() {

    beforeContextMenus(inject<ElementRef<HTMLElement>>(ElementRef).nativeElement, (event) => this.onContextMenu(event), inject(DestroyRef));
  }

  /** Een rechtsklik: de selectie, de hunk en de regels daar, voor het menu (zie beforeContextMenus). */
  private onContextMenu(event: MouseEvent): void {

    const row = event.target instanceof Element ? event.target.closest<HTMLElement>('[data-hunk]') : null;
    const hunk = row?.dataset['hunk'] === undefined ? null : Number(row.dataset['hunk']);
    const diff = this.diff();
    const at = linesAt(event, 'line');
    const lines = diff === null || this.lineMenu() === null ? null : diffLinesBetween(diff, at?.from ?? null, at?.to ?? null, hunk);

    this.menuTarget.set({ text: selectedTextAt(event), hunk, lines });
  }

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
