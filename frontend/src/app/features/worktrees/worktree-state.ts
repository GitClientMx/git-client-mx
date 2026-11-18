import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

import { WorktreeInfo } from '../../core/wails/backend';
import { StateDot } from './state-dot';
import { worktreeState } from './worktree-text';

/**
 * Wat er in een worktree gebeurt, als gekleurde stip met een label: wat de agent meldde, of wat
 * git weet (een lock betekent dat Claude Code er een agent in laat werken). Niets voor een gewone
 * worktree.
 */
@Component({
  selector: 'app-worktree-state',
  imports: [StateDot],
  template: `
    @if (state(); as s) {
      <app-state-dot [state]="s" />
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class WorktreeStateLabel {

  readonly worktree = input.required<WorktreeInfo>();

  protected readonly state = computed(() => worktreeState(this.worktree()));
}
