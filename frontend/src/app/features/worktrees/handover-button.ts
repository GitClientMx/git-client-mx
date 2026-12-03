import { ChangeDetectionStrategy, Component, inject, input } from '@angular/core';

import { WorktreeStore } from '../../core/state/worktree-store';
import { WorktreeInfo } from '../../core/wails/backend';
import { Icon } from '../../shared/ui/icon';
import { AgentLaunchActions } from './agent-launch-actions';

/**
 * Hand over… bij een agent (ROADMAP 83): toont de overdrachtsnotitie, en start desgewenst een nieuwe
 * agent met die notitie als eerste opdracht, langs dezelfde route als New agent en de taakrij:
 * eerst de worktree (CreateAgents), dan Claude Code in het terminalpaneel.
 */
@Component({
  selector: 'app-handover-button',
  imports: [Icon],
  template: `
    <button
      type="button"
      class="button button--small"
      [disabled]="store.busy() || worktree().prunable"
      title="Put together what is known about this agent, to give to a new agent or to paste into a terminal"
      (click)="handOver()"
    >
      <app-icon name="send" [size]="14" />
      Hand over…
    </button>
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class HandoverButton {

  protected readonly store = inject(WorktreeStore);
  private readonly agentLaunch = inject(AgentLaunchActions);

  readonly worktree = input.required<WorktreeInfo>();

  protected handOver(): Promise<void> {

    return this.agentLaunch.handOver(this.worktree());
  }
}
