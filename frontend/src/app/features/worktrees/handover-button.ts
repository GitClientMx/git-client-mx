import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, inject, input } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { TerminalStore } from '../../core/state/terminal-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { WorktreeInfo } from '../../core/wails/backend';
import { Icon } from '../../shared/ui/icon';
import { askHandover } from './handover-dialog';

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
  private readonly repositories = inject(RepositoryStore);
  private readonly terminals = inject(TerminalStore);
  private readonly dialog = inject(Dialog);

  readonly worktree = input.required<WorktreeInfo>();

  protected async handOver(): Promise<void> {

    const worktree = this.worktree();
    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    const choice = await askHandover(this.dialog, { root, path: worktree.path, name: worktree.name, locked: worktree.locked });

    if (choice === null) {
      return;
    }

    let targets: WorktreeInfo[] = [worktree];

    if (choice.target === 'new') {
      // Op de branch van de oude agent: de nieuwe bouwt voort op wat die committe.
      const paths = await this.store.createAgents(choice.name, choice.note, 1, worktree.branch);

      if (paths === null) {
        return;
      }

      targets = paths
        .map((path) => this.store.worktrees().find((found) => found.path === path))
        .filter((found) => found !== undefined);
    }

    for (const terminal of await this.store.startAgents(targets, choice.note, true)) {
      this.terminals.add(terminal);
    }
  }
}
