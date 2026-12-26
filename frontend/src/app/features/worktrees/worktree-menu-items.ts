import { CdkMenuItem } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, inject, input } from '@angular/core';

import { WorktreeStore } from '../../core/state/worktree-store';
import { WorktreeInfo } from '../../core/wails/backend';
import { CopyText } from '../../shared/ui/copy-text';
import { Icon } from '../../shared/ui/icon';
import { AgentLaunchActions } from './agent-launch-actions';
import { PullRequestActions } from './pull-request-actions';
import { AttemptActions } from './attempt-actions';
import { WorktreeActions } from './worktree-actions';

/** Welk deel van het menu: alles, alleen een agent starten, of alles behalve dat. */
export type WorktreeMenuPart = 'all' | 'agent' | 'rest';

/**
 * De acties op een worktree, als items in een `cdkMenu`: het rechtsklikmenu van een kaart in Worktrees en de menu's
 * in het dossier van een worktree tonen dezelfde items, met dezelfde namen en uitleg.
 *
 * ```html
 * <div class="menu" cdkMenu><app-worktree-menu-items [worktree]="w" /></div>
 * ```
 */
@Component({
  selector: 'app-worktree-menu-items',
  imports: [CdkMenuItem, Icon],
  template: `
    @let w = worktree();
    @if (part() !== 'rest') {
      <button type="button" class="menu__item" cdkMenuItem [disabled]="!actions.canStart(w)" (cdkMenuItemTriggered)="actions.start(w)">
        <app-icon name="terminal" [size]="14" />
        <span>Start {{ actions.agentName(w) }}</span>
        <span class="menu__hint">In a terminal of its own</span>
      </button>
      <button type="button" class="menu__item" cdkMenuItem [disabled]="!actions.canStart(w)" (cdkMenuItemTriggered)="actions.startInApp(w)">
        <app-icon name="terminal" [size]="14" />
        <span>Start in app</span>
        <span class="menu__hint">In the terminal panel; it stops when the app closes</span>
      </button>
      <button type="button" class="menu__item" cdkMenuItem [disabled]="!actions.canStart(w)" (cdkMenuItemTriggered)="actions.openInDesktop(w)">
        <app-icon name="sparkles" [size]="14" />
        <span>Open in Claude Desktop</span>
        <span class="menu__hint">The app does not lock the worktree while it runs</span>
      </button>
    }
    @if (part() !== 'agent') {
      @if (part() === 'all') {
        <div class="menu__separator" role="separator"></div>
      }
      @if (!withoutMerge() && !w.contained) {
        <button type="button" class="menu__item" cdkMenuItem [disabled]="!actions.canMerge(w)" (cdkMenuItemTriggered)="actions.merge(w)">
          <app-icon name="merge" [size]="14" />
          <span>Merge into {{ actions.base() }}…</span>
        </button>
      }
      <button type="button" class="menu__item" cdkMenuItem [disabled]="!actions.canQueue(w)" (cdkMenuItemTriggered)="actions.queueMerge(w)">
        <app-icon name="list" [size]="14" />
        <span>Add to merge queue</span>
      </button>
      @if (pullRequests.canPullRequest(w)) {
        <button type="button" class="menu__item" cdkMenuItem (cdkMenuItemTriggered)="pullRequests.createPullRequest(w)">
          <app-icon name="merge" [size]="14" />
          <span>Create {{ pullRequests.requestName() }}…</span>
          <span class="menu__hint">Push the branch and ask the forge for review</span>
        </button>
      }
      @if (pullRequests.canStack(w)) {
        <button type="button" class="menu__item" cdkMenuItem (cdkMenuItemTriggered)="pullRequests.openStack(w)">
          <app-icon name="merge" [size]="14" />
          <span>Open stacked {{ pullRequests.requestName() }}s…</span>
          <span class="menu__hint">One per branch of the chain, each on top of its parent</span>
        </button>
      }
      @if (w.group) {
        <button type="button" class="menu__item" cdkMenuItem [disabled]="!attempts.canPick(w)" (cdkMenuItemTriggered)="attempts.pick(w)">
          <app-icon name="check" [size]="14" />
          <span>Pick this attempt…</span>
          @if (attempts.pickHint(w); as hint) {
            <span class="menu__hint">{{ hint }}</span>
          }
        </button>
      }
      @if (actions.canFixCi(w)) {
        <button type="button" class="menu__item" cdkMenuItem (cdkMenuItemTriggered)="actions.fixCi(w)">
          <app-icon name="sparkles" [size]="14" />
          <span>Fix CI failure</span>
          <span class="menu__hint">Give the agent the log of the failed job</span>
        </button>
      }
      <div class="menu__separator" role="separator"></div>
      <button type="button" class="menu__item" cdkMenuItem [disabled]="store.busy() || w.prunable" (cdkMenuItemTriggered)="actions.runCommand(w, 'try')">
        <app-icon name="terminal" [size]="14" />
        <span>Try this branch</span>
        <span class="menu__hint">Run it from this worktree, in the terminal panel</span>
      </button>
      <button type="button" class="menu__item" cdkMenuItem [disabled]="store.busy() || w.prunable" (cdkMenuItemTriggered)="actions.runCommand(w, 'prepare')">
        <app-icon name="terminal" [size]="14" />
        <span>Set up worktree</span>
        <span class="menu__hint">Copy the files and run the setup command</span>
      </button>
      <button type="button" class="menu__item" cdkMenuItem [disabled]="store.busy()" (cdkMenuItemTriggered)="actions.editSetup()">
        <app-icon name="list" [size]="14" />
        <span>Setup and run commands…</span>
      </button>
      <div class="menu__separator" role="separator"></div>
      @if (w.agent && w.branch) {
        <button type="button" class="menu__item" cdkMenuItem [disabled]="store.busy()" (cdkMenuItemTriggered)="agentLaunch.newAgent(w)">
          <app-icon name="hat" [size]="14" />
          <span>New agent on top…</span>
          <span class="menu__hint">Builds on this branch before it is merged</span>
        </button>
      }
      @if (w.agent) {
        <button type="button" class="menu__item" cdkMenuItem [disabled]="store.busy()" (cdkMenuItemTriggered)="agentLaunch.handOver(w)">
          <app-icon name="send" [size]="14" />
          <span>Hand over…</span>
          <span class="menu__hint">What is known, for a new agent or a terminal</span>
        </button>
      }
      <button type="button" class="menu__item" cdkMenuItem [disabled]="!actions.canOpen(w)" (cdkMenuItemTriggered)="actions.openTab(w)">
        <app-icon name="repository" [size]="14" />
        <span>Open as tab</span>
      </button>
      <button type="button" class="menu__item" cdkMenuItem (cdkMenuItemTriggered)="copyText.copy(w.path, 'the path')">
        <app-icon name="copy" [size]="14" />
        <span>Copy path</span>
      </button>
      <div class="menu__separator" role="separator"></div>
      <button type="button" class="menu__item" cdkMenuItem [disabled]="!actions.canRemove(w) || w.prunable" (cdkMenuItemTriggered)="actions.move(w)">
        <app-icon name="worktree" [size]="14" />
        <span>Move…</span>
      </button>
      <button type="button" class="menu__item menu__item--danger" cdkMenuItem [disabled]="!actions.canRemove(w)" (cdkMenuItemTriggered)="actions.remove(w)">
        <app-icon name="trash" [size]="14" />
        <span>Remove…</span>
        @if (actions.removeHint(w); as hint) {
          <span class="menu__hint">{{ hint }}</span>
        }
      </button>
      @if (w.locked && !w.main) {
        <button type="button" class="menu__item menu__item--danger" cdkMenuItem [disabled]="!actions.canForceRemove(w)" (cdkMenuItemTriggered)="actions.remove(w, true)">
          <app-icon name="trash" [size]="14" />
          <span>Force remove…</span>
          <span class="menu__hint">Stop the agent, unlock the worktree and remove it</span>
        </button>
      }
    }
  `,
  styles: `
    :host {
      display: contents;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class WorktreeMenuItems {

  readonly worktree = input.required<WorktreeInfo>();
  readonly part = input<WorktreeMenuPart>('all');
  /** Zonder "Merge into …", als die er al als knop naast staat. */
  readonly withoutMerge = input(false);

  protected readonly actions = inject(WorktreeActions);
  protected readonly attempts = inject(AttemptActions);
  protected readonly pullRequests = inject(PullRequestActions);
  protected readonly agentLaunch = inject(AgentLaunchActions);
  protected readonly copyText = inject(CopyText);
  protected readonly store = inject(WorktreeStore);
}
