import { ScrollingModule } from '@angular/cdk/scrolling';
import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';

import { FileDiff, LineKind } from '../../core/wails/backend';
import { ViewportSize } from '../ui/viewport-size';
import { DiffRow, lineKey, longestLine, splitRows, unifiedRows } from './diff-rows';
import { Segment, lineSegments } from './word-diff';

/** Onder elkaar of naast elkaar. */
export type DiffMode = 'unified' | 'split';

/** Een knop in de kop van elke hunk, zoals "Hunk stagen". */
export interface HunkAction {
  id: string;
  label: string;
}

/** Een klik op een regel om hem te (de)selecteren. */
export interface LineToggle {
  key: string;
  /** Shift was ingedrukt: alles vanaf de vorige klik. */
  extend: boolean;
}

/** Hoogte van een rij in pixels; moet gelijk zijn aan --diff-row-height in de SCSS. */
const ROW_HEIGHT = 20;

/**
 * Toont een diff, met virtual scroll zodat ook duizenden regels vlot blijven.
 *
 * Met `selectable` zijn gewijzigde regels te kiezen door op hun regelnummers te klikken (Shift
 * voor een reeks); dat is alleen met de muis. De knoppen in de kop van elke hunk werken ook met
 * het toetsenbord.
 */
@Component({
  selector: 'app-diff-viewer',
  imports: [ScrollingModule, ViewportSize],
  templateUrl: './diff-viewer.html',
  styleUrl: './diff-viewer.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {
    '[style.--diff-columns]': 'columns()',
    // Eén handler voor alle regels; de rijen zelf komen en gaan met virtual scroll.
    '(click)': 'onClick($event)',
  },
})
export class DiffViewer {

  readonly diff = input.required<FileDiff>();
  readonly mode = input<DiffMode>('unified');
  readonly selectable = input(false);
  /** Gekozen regels als "hunk:regel". */
  readonly selected = input<ReadonlySet<string>>(new Set());
  readonly hunkActions = input<HunkAction[]>([]);

  readonly toggleLine = output<LineToggle>();
  readonly hunkAction = output<{ hunk: number; action: string }>();

  protected readonly rowHeight = ROW_HEIGHT;
  protected readonly kinds = LineKind;

  protected readonly rows = computed<DiffRow[]>(() => (this.mode() === 'split' ? splitRows(this.diff()) : unifiedRows(this.diff())));
  protected readonly columns = computed(() => Math.max(longestLine(this.diff()), 20));
  /** Wat er binnen gekoppelde regels veranderde, per regel. */
  private readonly segments = computed(() => lineSegments(this.diff()));

  protected trackRow(index: number): number {

    return index;
  }

  protected isSelected(hunk: number, line: number): boolean {

    return this.selected().has(lineKey(hunk, line));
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

    if (!this.selectable() || !(event.target instanceof Element)) {
      return;
    }

    const gutter = event.target.closest<HTMLElement>('[data-line-key]');
    const key = gutter?.dataset['lineKey'];

    if (key !== undefined) {
      event.preventDefault();
      this.toggleLine.emit({ key, extend: event.shiftKey });
    }
  }
  /** De stukken van een regel voor de markering per woord, of `null`. */
  protected wordsOf(hunk: number, line: number): Segment[] | null {

    return this.segments().get(lineKey(hunk, line)) ?? null;
  }
}
