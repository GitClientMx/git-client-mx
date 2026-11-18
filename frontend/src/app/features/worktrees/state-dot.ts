import { ChangeDetectionStrategy, Component, input } from '@angular/core';

import { WorktreeState } from './worktree-text';

/** Een status als gekleurde stip met een label, zoals "● Running" of "● Ready to merge". */
@Component({
  selector: 'app-state-dot',
  template: `<span class="state" [class]="'state--' + state().tone" [title]="state().title">{{ state().label }}</span>`,
  styles: `
    .state {
      font-size: var(--font-size-sm);
      white-space: nowrap;

      &::before {
        content: '● ';
      }

      &--accent {
        color: var(--color-accent);
      }

      &--success {
        color: var(--color-success);
      }

      &--warning {
        color: var(--color-warning);
      }

      &--danger {
        color: var(--color-danger);
      }

      &--muted {
        color: var(--color-text-muted);
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class StateDot {

  readonly state = input.required<WorktreeState>();
}
