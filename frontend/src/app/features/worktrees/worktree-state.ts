import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

import { WorktreeInfo } from '../../core/wails/backend';
import { worktreeState } from './worktree-text';

/**
 * Wat er in een worktree gebeurt, als gekleurde stip met een label: wat de agent meldde, of wat
 * git weet (een lock betekent dat Claude Code er een agent in laat werken). Niets voor een gewone
 * worktree.
 */
@Component({
  selector: 'app-worktree-state',
  template: `
    @if (state(); as s) {
      <span class="state" [class]="'state--' + s.tone" [title]="s.title">{{ s.label }}</span>
    }
  `,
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
export class WorktreeStateLabel {

  readonly worktree = input.required<WorktreeInfo>();

  protected readonly state = computed(() => worktreeState(this.worktree()));
}
