import { Clipboard } from '@angular/cdk/clipboard';
import { CdkContextMenuTrigger, CdkMenu, CdkMenuItem, CdkMenuItemCheckbox, CdkMenuItemRadio, CdkMenuTrigger } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, DestroyRef, ElementRef, computed, effect, inject, input, linkedSignal, output, signal, untracked } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { PartialWait } from '../ui/partial-wait';
import { AppError } from '../../core/wails/app-error';
import { Backend, FileDiff, ImagePair, LineKind, Structure } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { splitPath } from '../paths';
import { Icon, IconName } from '../ui/icon';
import { beforeContextMenus, linesAt, selectedLinesIn, selectedTextAt } from '../ui/selection';
import { DiffPreferences } from './diff-preferences';
import { DiffLines, DiffNote, diffLinesBetween } from './diff-rows';
import { DiffSummary } from './diff-summary';
import { DiffMode, DiffReveal, DiffViewer, HunkAction, LineToggle } from './diff-viewer';
import { ImageDiff } from './image-diff';
import { StructureScope, movedLinesOf } from './structure';
import { StructureSummary } from './structure-summary';
import { readStored, writeStored } from '../storage';
import { CopyText } from '../ui/copy-text';

/** Een actie van de pagina in het contextmenu van de diff, zoals historie of de gekozen regels stagen. */
export interface DiffMenuAction {
  label: string;
  icon: IconName;
  /** Een uitleg onder het label, zoals de regels of de functie waar het om gaat. */
  hint?: string;
  disabled?: boolean;
  run: () => void;
}

/** Of de gebruiker in een tekstveld typt: dan is C gewoon een letter. */
function typing(target: EventTarget | null): boolean {

  return target instanceof HTMLElement && (target.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName));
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
  imports: [PartialWait, DiffViewer, DiffSummary, StructureSummary, ImageDiff, Icon, CdkContextMenuTrigger, CdkMenu, CdkMenuItem, CdkMenuItemCheckbox, CdkMenuItemRadio, CdkMenuTrigger],
  templateUrl: './diff-panel.html',
  styleUrl: './diff-panel.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '(document:keydown)': 'onKey($event)' },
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
  /** Opmerkingen bij regels, als rij onder die regel (zie DiffViewer). */
  readonly notes = input<readonly DiffNote[]>([]);
  /** De acties van de pagina in het contextmenu, per groep. */
  readonly menuActions = input<DiffMenuAction[][]>([]);
  /** De acties voor de regels onder de muis of in de selectie, zoals "History of these lines". */
  readonly lineMenu = input<((lines: DiffLines) => DiffMenuAction[]) | null>(null);
  /**
   * Commentaar schrijven bij regels: met een functie heeft elke regel een + bij aanwijzen, en schrijft de toets C bij
   * de geselecteerde regels. De functie krijgt de regels (de selectie als de + daarin valt, anders die ene regel).
   */
  readonly comment = input<((lines: DiffLines) => void) | null>(null);
  /** Een regel om naartoe te scrollen zodra de diff er is (zie DiffViewer). */
  readonly reveal = input<DiffReveal | null>(null);

  /**
   * Waar de structuurweergave over gaat. Met een scope heeft de kop de schakelaar "Structure"; zonder
   * (`null`) is die er niet. De weergave is een toevoeging: de gewone regel-diff blijft de standaard.
   */
  readonly structureScope = input<StructureScope | null>(null);

  readonly toggleLine = output<LineToggle>();
  readonly hunkAction = output<{ hunk: number; action: string }>();
  /** Een klik op een opmerking onder een regel, met de id van die opmerking. */
  readonly noteClick = output<string>();

  protected readonly preferences = inject(DiffPreferences);
  protected readonly clipboard = inject(Clipboard);
  protected readonly copyText = inject(CopyText);
  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  /**
   * Wat git aan de wijzigingen herkent, alleen opgehaald als de schakelaar aan staat. Bij de werkmap hoort
   * de diff erbij als sleutel: na stagen of een bewerking verandert de uitkomst. Een mislukte aanroep geeft
   * `null`: dan blijft alleen de gewone diff.
   */
  private readonly structureState = signal<Structure | null>(null);

  /** De samenvatting, als de weergave aan staat en er iets te melden is. */
  protected readonly summary = computed(() => (this.preferences.structure() ? this.structureState() : null));

  /** De verplaatste regels van het bestand dat nu getoond wordt. */
  protected readonly moved = computed(() => movedLinesOf(this.summary(), this.path()));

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

  /** Het pad in de kop: de map gedempt, de naam vet. */
  protected readonly place = computed(() => splitPath(this.path() ?? ''));

  /** Regels erbij en eraf in de diff, naast het pad; `null` als er geen tekst-diff is. */
  protected readonly counts = computed(() => {
    const diff = this.diff();

    if (diff === null || diff.binary || diff.tooLarge || diff.hunks.length === 0) {
      return null;
    }

    let added = 0;
    let deleted = 0;

    for (const hunk of diff.hunks) {
      for (const line of hunk.lines) {
        if (line.kind === LineKind.LineAdded) {
          added++;
        } else if (line.kind === LineKind.LineDeleted) {
          deleted++;
        }
      }
    }

    return { added, deleted };
  });

  /** Wat er onder ⋯ staat, voor de tooltip. */
  protected readonly moreTitle = computed(() => [...this.menuActions().flat().map((action) => action.label), 'Copy path'].join(', '));

  /** Begint met de onthouden keuze; setMode past hem aan en onthoudt de nieuwe. */
  protected readonly mode = linkedSignal<DiffMode>(() => (readStored(this.storageKey()) === 'split' ? 'split' : 'unified'));
  protected readonly errorMessage = errorText(this.error);

  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;

  constructor() {

    beforeContextMenus(this.host, (event) => this.onContextMenu(event), inject(DestroyRef));

    effect((onCleanup) => {
      const scope = this.structureScope();
      const root = this.repositories.repository()?.root;
      // Bij de werkmap is de diff een sleutel: na stagen of een bewerking verandert de uitkomst.
      const trigger = scope?.kind === 'worktree' ? this.diff() : null;

      if (!this.preferences.structure() || scope === null || !root) {
        untracked(() => this.structureState.set(null));

        return;
      }

      let current = true;

      onCleanup(() => (current = false));
      void trigger;
      untracked(() => {
        void this.loadStructure(root, scope).then((structure) => {
          if (current) {
            this.structureState.set(structure);
          }
        });
      });
    });
  }

  /** Vraagt de structuur van de wijzigingen aan de backend; een mislukte aanroep geeft `null`, dan blijft alleen de gewone diff. */
  private async loadStructure(root: string, scope: StructureScope): Promise<Structure | null> {

    try {
      switch (scope.kind) {
        case 'worktree':
          return await this.backend.structureWorktree(root, scope.staged);
        case 'range':
          return await this.backend.structureRange(root, scope.from, scope.to);
        case 'commit':
          return await this.backend.structureCommit(root, scope.hash);
      }
    } catch {
      return null;
    }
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

  /** De + van een regel: de selectie als de klik daarin valt, anders die ene regel (zoals het contextmenu). */
  protected onComment(event: MouseEvent): void {

    const comment = this.comment();
    const diff = this.diff();
    const at = linesAt(event, 'line');

    if (comment === null || diff === null || at === null) {
      return;
    }

    const lines = diffLinesBetween(diff, at.from, at.to);

    if (lines !== null) {
      comment(lines);
    }
  }

  /** C met regels geselecteerd in deze diff: commentaar bij die regels. Niet in een tekstveld en niet met een modifier. */
  protected onKey(event: KeyboardEvent): void {

    const comment = this.comment();
    const diff = this.diff();

    if (comment === null || diff === null || event.key.toLowerCase() !== 'c' || event.ctrlKey || event.metaKey || event.altKey || typing(event.target)) {
      return;
    }

    const at = selectedLinesIn(this.host, 'line');
    const lines = at === null ? null : diffLinesBetween(diff, at.from, at.to);

    if (lines !== null) {
      event.preventDefault();
      comment(lines);
    }
  }

  protected setMode(mode: DiffMode): void {

    this.mode.set(mode);
    writeStored(this.storageKey(), mode);
  }
}
