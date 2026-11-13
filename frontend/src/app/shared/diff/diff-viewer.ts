import { ScrollingModule } from '@angular/cdk/scrolling';
import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

import { FileDiff, LineKind } from '../../core/wails/backend';
import { DiffRow, longestLine, splitRows, unifiedRows } from './diff-rows';

/** Onder elkaar of naast elkaar. */
export type DiffMode = 'unified' | 'split';

/** Hoogte van een rij in pixels; moet gelijk zijn aan --diff-row-height in de SCSS. */
const ROW_HEIGHT = 20;

/**
 * Toont een diff, met virtual scroll zodat ook duizenden regels vlot blijven. Alleen-lezen;
 * regels selecteren voor hunk-staging komt in M4.
 */
@Component({
  selector: 'app-diff-viewer',
  imports: [ScrollingModule],
  templateUrl: './diff-viewer.html',
  styleUrl: './diff-viewer.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '[style.--diff-columns]': 'columns()' },
})
export class DiffViewer {

  readonly diff = input.required<FileDiff>();
  readonly mode = input<DiffMode>('unified');

  protected readonly rowHeight = ROW_HEIGHT;
  protected readonly kinds = LineKind;

  protected readonly rows = computed<DiffRow[]>(() => (this.mode() === 'split' ? splitRows(this.diff()) : unifiedRows(this.diff())));
  protected readonly columns = computed(() => Math.max(longestLine(this.diff()), 20));

  protected trackRow(index: number): number {

    return index;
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
}
