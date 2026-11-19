import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

import { BisectMark, BisectMarkKind } from '../../core/state/bisect-store';

const TITLES: Record<BisectMarkKind, string> = {
  current: 'Bisect: the commit to test now',
  good: 'Bisect: marked as without the problem',
  bad: 'Bisect: marked as with the problem',
  skip: 'Bisect: skipped, could not be tested',
  'first-bad': 'Bisect: the first commit with the problem',
  candidate: 'Bisect: only skipped commits are left; the first commit with the problem is one of these',
};

/** Het label van een commit in de lijst van Historie tijdens een bisect. */
@Component({
  selector: 'app-bisect-mark',
  template: `<span class="mark" [class]="'mark--' + mark().kind" [title]="title()">{{ mark().text }}</span>`,
  styles: `
    :host {
      display: contents;
    }

    .mark {
      flex: none;
      padding: 0 var(--space-1);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-sm);
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
      line-height: 16px;

      &--good {
        border-color: var(--color-success);
        color: var(--color-success);
      }

      &--bad,
      &--candidate {
        border-color: var(--color-danger);
        color: var(--color-danger);
      }

      &--current {
        border-color: var(--color-warning);
        color: var(--color-warning);
        font-weight: 600;
      }

      &--first-bad {
        border-color: var(--color-danger);
        background: var(--color-danger);
        color: var(--color-bg);
        font-weight: 600;
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class BisectMarkLabel {

  readonly mark = input.required<BisectMark>();

  protected readonly title = computed(() => TITLES[this.mark().kind]);
}
