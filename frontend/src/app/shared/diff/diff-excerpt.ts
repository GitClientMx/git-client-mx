import { ChangeDetectionStrategy, Component, input } from '@angular/core';

import { LineKind } from '../../core/wails/backend';
import { lineKindClass, lineMarker } from './diff-rows';

/** Een rij in een kort stuk diff: een hunkkop of een regel; een regelnummer 0 is er niet aan die kant. */
export type ExcerptRow =
  | { type: 'hunk'; header: string }
  | { type: 'line'; kind: LineKind; oldNumber: number; newNumber: number; content: string };

/**
 * Een kort stuk diff midden in een lijst: hunkkoppen en regels in dezelfde kleuren als de diff-weergave, maar zonder
 * virtual scroll, selectie of syntaxkleuring, want het is kort. Rand, marge en lettergrootte kiest de plek zelf op
 * `app-diff-excerpt`.
 */
@Component({
  selector: 'app-diff-excerpt',
  template: `
    @for (row of rows(); track $index) {
      @if (row.type === 'hunk') {
        <div class="excerpt__hunk">{{ row.header }}</div>
      } @else {
        <div class="excerpt__line" [class]="kindClass(row.kind)">
          @if (numbers()) {
            <span class="excerpt__number">{{ row.oldNumber || '' }}</span>
            <span class="excerpt__number">{{ row.newNumber || '' }}</span>
          }
          <span class="excerpt__marker">{{ marker(row.kind) }}</span>
          <span class="excerpt__content">{{ row.content }}</span>
        </div>
      }
    }
    @if (more() > 0) {
      <div class="excerpt__hunk">… {{ more() }} more lines</div>
    }
  `,
  styles: `
    :host {
      display: block;
      overflow-x: auto;
      tab-size: 4;
    }

    .excerpt__hunk {
      padding: 0 var(--space-2);
      background: var(--color-diff-hunk-bg);
      color: var(--color-text-muted);
      white-space: pre;
    }

    .excerpt__line {
      display: flex;
      min-width: max-content;
      white-space: pre;

      &.is-added {
        background: var(--color-diff-added-bg);
      }

      &.is-deleted {
        background: var(--color-diff-deleted-bg);
      }
    }

    .excerpt__number {
      flex: none;
      width: 5ch;
      padding-right: 1ch;
      color: var(--color-text-muted);
      text-align: right;
      user-select: none;
    }

    .excerpt__marker {
      flex: none;
      width: 2ch;
      color: var(--color-text-muted);
      text-align: center;
      user-select: none;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DiffExcerpt {

  readonly rows = input.required<readonly ExcerptRow[]>();
  /** Met de oude en nieuwe regelnummers ervoor. */
  readonly numbers = input(true);
  /** Hoeveel regels er nog meer zijn dan getoond. */
  readonly more = input(0);

  protected readonly kindClass = lineKindClass;
  protected readonly marker = lineMarker;
}
