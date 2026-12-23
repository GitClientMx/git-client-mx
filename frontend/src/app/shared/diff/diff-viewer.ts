import { CdkVirtualScrollViewport, ScrollingModule } from '@angular/cdk/scrolling';
import { ChangeDetectionStrategy, Component, ElementRef, afterNextRender, computed, effect, inject, input, output, signal, untracked, viewChild } from '@angular/core';

import { FileDiff, LineKind } from '../../core/wails/backend';
import { Token } from '../syntax/highlight';
import { IconName } from '../ui/icon';
import { Splitter } from '../ui/splitter';
import { ViewportSize } from '../ui/viewport-size';
import { DiffPreferences } from './diff-preferences';
import { DiffNote, DiffRow, lineKey, longestLine, longestSides, splitRows, unifiedRows } from './diff-rows';
import { numberOf, withNotes } from './diff-notes';
import { MovedSets } from './structure';
import { Piece, diffTokens, mergePieces } from './diff-syntax';
import { lineSegments } from './word-diff';

/** Onder elkaar of naast elkaar. */
export type DiffMode = 'unified' | 'split';

/** Een regel van het bestand om in beeld te brengen: het nummer aan de nieuwe of de oude kant. */
export interface DiffReveal {
  side: 'new' | 'old';
  line: number;
}

/** Hoeveel rijen boven een gevraagde regel nog in beeld blijven, voor de context. */
const REVEAL_ABOVE = 3;

/** Een knop in de kop van elke hunk, zoals "Hunk stagen"; het icoon staat in het contextmenu. */
export interface HunkAction {
  id: string;
  label: string;
  icon: IconName;
}

/** Een klik op een regel om hem te (de)selecteren. */
export interface LineToggle {
  key: string;
  /** Shift was ingedrukt: alles vanaf de vorige klik. */
  extend: boolean;
}

/** Een kant bij naast elkaar: links de oude versie, rechts de nieuwe. */
type Side = 'left' | 'right';

/** Hoogte van een rij in pixels; moet gelijk zijn aan --diff-row-height in de SCSS. */
const ROW_HEIGHT = 20;
/** Naast elkaar is elke kant minstens zo breed, in pixels. */
const MIN_SIDE = 160;
/** Regelnummer en +/- voor de tekst van een kant, in tekens ($number-width + $marker-width), plus één teken lucht erna. */
const SIDE_GUTTER = 9;
/** Zoveel tekens staan er in de meetstrook (`#probe`). */
const PROBE_LENGTH = 10;
/** Een scrollwiel dat in regels telt in plaats van pixels (DOM_DELTA_LINE). */
const LINE_DELTA = 20;

/**
 * Toont een diff, met virtual scroll zodat ook duizenden regels vlot blijven.
 *
 * Met `selectable` zijn gewijzigde regels te kiezen door op hun regelnummers te klikken (Shift
 * voor een reeks); dat is alleen met de muis. De knoppen in de kop van elke hunk werken ook met
 * het toetsenbord.
 *
 * Naast elkaar staat er een versleepbare lijn tussen oud en nieuw, en scrolt elke kant los van de
 * andere horizontaal: met de balk eronder, of met Shift en het scrollwiel boven die kant. De
 * regelnummers blijven daarbij staan.
 */
@Component({
  selector: 'app-diff-viewer',
  imports: [ScrollingModule, Splitter, ViewportSize],
  templateUrl: './diff-viewer.html',
  styleUrl: './diff-viewer.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {
    '[style.--diff-columns]': 'columns()',
    '[style.--diff-left]': "leftWidth() === null ? null : leftWidth() + 'px'",
    '[style.--diff-shift-left]': "-shift().left + 'px'",
    '[style.--diff-shift-right]': "-shift().right + 'px'",
    // Eén handler voor alle regels; de rijen zelf komen en gaan met virtual scroll.
    '(click)': 'onClick($event)',
    // De + niet de tekstselectie laten opheffen: met een selectie gaat het commentaar over al die regels.
    '(mousedown)': 'onMouseDown($event)',
  },
})
export class DiffViewer {

  readonly diff = input.required<FileDiff>();
  readonly mode = input<DiffMode>('unified');
  readonly selectable = input(false);
  /** Gekozen regels als "hunk:regel". */
  readonly selected = input<ReadonlySet<string>>(new Set());
  readonly hunkActions = input<HunkAction[]>([]);
  /** De regels die git als verplaatst markeerde (structuurweergave); die staan gedempt. `null`: niets dempen. */
  readonly moved = input<MovedSets | null>(null);
  /** Opmerkingen die als eigen rij onder hun regel staan (review-dossier). */
  readonly notes = input<readonly DiffNote[]>([]);
  /** Of elke regel bij aanwijzen een + heeft om er commentaar bij te schrijven (review van een agent-branch). */
  readonly commentable = input(false);
  /** Een regel om naartoe te scrollen; een nieuw object scrolt opnieuw, ook naar dezelfde regel. */
  readonly reveal = input<DiffReveal | null>(null);

  readonly toggleLine = output<LineToggle>();
  readonly hunkAction = output<{ hunk: number; action: string }>();
  /** Een klik op de + van een regel; het event zelf, zodat de ontvanger ook de selectie eromheen kan lezen. */
  readonly comment = output<MouseEvent>();
  /** Een klik op een opmerking onder een regel, met de id van die opmerking. */
  readonly noteClick = output<string>();

  protected readonly preferences = inject(DiffPreferences);
  protected readonly rowHeight = ROW_HEIGHT;
  protected readonly minSide = MIN_SIDE;
  protected readonly movedHint = 'Moved: git found these exact lines on the other side of this change';

  protected readonly rows = computed<DiffRow[]>(() => withNotes(this.mode() === 'split' ? splitRows(this.diff()) : unifiedRows(this.diff()), this.notes()));
  protected readonly columns = computed(() => Math.max(longestLine(this.diff()), 20));
  /** Wat er binnen gekoppelde regels veranderde, per regel. */
  private readonly segments = computed(() => lineSegments(this.diff()));
  /** De kleur van de code per regel; leeg als de schakelaar uit staat, de taal onbekend is of de diff te groot is. */
  private readonly tokens = computed(() => (this.preferences.syntax() ? diffTokens(this.diff()) : new Map<string, Token[]>()));
  /**
   * De stukken per regel die al getekend zijn, leeg bij een andere diff, kleur of woordmarkering. Een wieltik, een scroll of een
   * klik tekent de zichtbare rijen opnieuw; zonder dit werden hun stukken daarbij telkens opnieuw gesneden.
   */
  private readonly pieces = computed(() => {
    this.tokens();
    this.segments();

    return new Map<string, Piece[] | null>();
  });

  private readonly viewport = viewChild.required<CdkVirtualScrollViewport, ElementRef<HTMLElement>>(CdkVirtualScrollViewport, { read: ElementRef });
  private readonly scroller = viewChild.required(CdkVirtualScrollViewport);
  private readonly probe = viewChild.required<ElementRef<HTMLElement>>('probe');
  /** De laatste `reveal` waarheen gescrold is. */
  private revealed: DiffReveal | null = null;
  private readonly leftBar = viewChild<ElementRef<HTMLElement>>('leftBar');
  private readonly rightBar = viewChild<ElementRef<HTMLElement>>('rightBar');

  /** Gemeten: de breedte van de rijen (de viewport zonder zijn scrollbalk) en van één teken. */
  private readonly rowWidth = signal(0);
  private readonly charWidth = signal(0);
  /** Hoe ver elke kant horizontaal gescrold is, in pixels. */
  protected readonly shift = signal({ left: 0, right: 0 });

  /** Naast elkaar: de breedte van de oude kant in pixels; `null` zolang er niets gemeten is (dan half om half). */
  protected readonly leftWidth = computed(() => {
    const width = this.rowWidth();

    return width === 0 ? null : Math.round(Math.min(this.maxLeft(), Math.max(MIN_SIDE, width * this.preferences.splitRatio())));
  });
  protected readonly maxLeft = computed(() => Math.max(MIN_SIDE, this.rowWidth() - MIN_SIDE));

  /** Hoe ver elke kant horizontaal kan scrollen: zijn langste regel min de ruimte die er is. */
  protected readonly overflow = computed(() => {
    const left = this.leftWidth();
    const char = this.charWidth();

    if (left === null || char === 0) {
      return { left: 0, right: 0 };
    }

    const longest = longestSides(this.diff());
    // De rechterkant heeft links een rand van 1px.
    const space = { left, right: this.rowWidth() - left - 1 };

    return {
      left: Math.max(0, Math.ceil((longest.left + SIDE_GUTTER) * char - space.left)),
      right: Math.max(0, Math.ceil((longest.right + SIDE_GUTTER) * char - space.right)),
    };
  });

  constructor() {

    afterNextRender(() => this.measure());

    // Een ander bestand of een andere weergave begint weer links.
    effect(() => {
      this.diff();
      this.mode();
      untracked(() => {
        for (const bar of [this.leftBar(), this.rightBar()]) {
          bar?.nativeElement.scrollTo({ left: 0 });
        }

        this.shift.set({ left: 0, right: 0 });
      });
    });

    // Naar de gevraagde regel scrollen, één keer per vraag: zodra de diff met die regel er is. Daarna scrolt de
    // gebruiker zelf, ook als de rijen veranderen (een opmerking erbij).
    effect(() => {
      const target = this.reveal();
      const rows = this.rows();

      if (target === null || target === this.revealed) {
        return;
      }

      const index = rows.findIndex((row) => numberOf(row, target.side) === target.line);

      if (index !== -1) {
        this.revealed = target;
        untracked(() => this.scroller().scrollToIndex(Math.max(0, index - REVEAL_ABOVE)));
      }
    });
  }

  /** Meet de rijen en de tekens opnieuw; na het starten en als de viewport van grootte verandert. */
  protected measure(): void {

    this.rowWidth.set(this.viewport().nativeElement.clientWidth);
    this.charWidth.set(this.probe().nativeElement.getBoundingClientRect().width / PROBE_LENGTH);
  }

  /** De lijn tussen oud en nieuw is versleept; onthouden als deel van de breedte. */
  protected setLeftWidth(width: number): void {

    const total = this.rowWidth();

    if (total > 0) {
      this.preferences.setSplitRatio(width / total);
    }
  }

  protected resetSplit(): void {

    this.preferences.setSplitRatio(0.5);
  }

  protected onBarScroll(side: Side, event: Event): void {

    const scrolled = (event.target as HTMLElement).scrollLeft;

    this.shift.update((shift) => ({ ...shift, [side]: scrolled }));
  }

  /**
   * Naast elkaar scrolt een horizontale beweging (Shift met het wiel, of opzij op een touchpad)
   * de kant onder de muis, via zijn scrollbalk. Verticaal scrolt de viewport zelf, zoals altijd.
   */
  protected onWheel(event: WheelEvent): void {

    const left = this.leftWidth();

    if (this.mode() !== 'split' || left === null) {
      return;
    }

    const sideways = event.shiftKey ? event.deltaX || event.deltaY : Math.abs(event.deltaX) > Math.abs(event.deltaY) ? event.deltaX : 0;

    if (sideways === 0) {
      return;
    }

    const x = event.clientX - this.viewport().nativeElement.getBoundingClientRect().left;
    const bar = (x < left ? this.leftBar() : this.rightBar())?.nativeElement;

    if (bar !== undefined) {
      bar.scrollLeft += event.deltaMode === WheelEvent.DOM_DELTA_LINE ? sideways * LINE_DELTA : sideways;
      event.preventDefault();
    }
  }

  protected trackRow(index: number): number {

    return index;
  }

  /** De hunk van een rij, voor het contextmenu van het diff-paneel (`data-hunk`). */
  protected hunkOf(row: DiffRow): number | null {

    return row.type === 'pair' ? (row.left ?? row.right)?.hunk ?? null : row.hunk;
  }

  protected isSelected(hunk: number, line: number): boolean {

    return this.selected().has(lineKey(hunk, line));
  }

  /** Of een regel een verplaatst blok is: aan de nieuwe kant een toegevoegde regel, aan de oude kant een verwijderde. */
  protected isMoved(kind: LineKind | undefined, oldNumber: number, newNumber: number): boolean {

    const moved = this.moved();

    if (moved === null) {
      return false;
    }

    return (kind === LineKind.LineAdded && moved.new.has(newNumber)) || (kind === LineKind.LineDeleted && moved.old.has(oldNumber));
  }

  protected isChange(kind: LineKind | undefined): boolean {

    return kind === LineKind.LineAdded || kind === LineKind.LineDeleted;
  }

  protected kindClass(kind: LineKind | undefined): string {

    switch (kind) {
      case LineKind.LineAdded:
        return 'is-added';
      case LineKind.LineDeleted:
        return 'is-deleted';
      default:
        return '';
    }
  }

  protected marker(kind: LineKind): string {

    switch (kind) {
      case LineKind.LineAdded:
        return '+';
      case LineKind.LineDeleted:
        return '-';
      default:
        return ' ';
    }
  }

  protected onClick(event: MouseEvent): void {

    if (!(event.target instanceof Element)) {
      return;
    }

    if (this.commentable() && event.target.closest('[data-comment]') !== null) {
      event.preventDefault();
      this.comment.emit(event);

      return;
    }

    const note = event.target.closest<HTMLElement>('[data-note]')?.dataset['note'];

    if (note !== undefined) {
      this.noteClick.emit(note);

      return;
    }

    if (!this.selectable()) {
      return;
    }

    const gutter = event.target.closest<HTMLElement>('[data-line-key]');
    const key = gutter?.dataset['lineKey'];

    if (key !== undefined) {
      event.preventDefault();
      this.toggleLine.emit({ key, extend: event.shiftKey });
    }
  }

  protected onMouseDown(event: MouseEvent): void {

    if (event.target instanceof Element && event.target.closest('[data-comment]') !== null) {
      event.preventDefault();
    }
  }

  /** De stukken van een regel met kleur en woordmarkering samen, of `null` als de regel gewone tekst is. */
  protected piecesOf(hunk: number, line: number, content: string): Piece[] | null {

    const key = lineKey(hunk, line);
    const known = this.pieces();
    let pieces = known.get(key);

    if (pieces === undefined) {
      pieces = mergePieces(content, this.tokens().get(key), this.segments().get(key) ?? null);
      known.set(key, pieces);
    }

    return pieces;
  }

  protected pieceClass(piece: Piece): string {

    return (piece.kind === '' ? '' : `tok-${piece.kind}`) + (piece.changed ? ' diff__word' : '');
  }
}
