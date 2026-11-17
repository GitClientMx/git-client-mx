import { Clipboard } from '@angular/cdk/clipboard';
import { CdkContextMenuTrigger, CdkMenu, CdkMenuItem } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, signal } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { WorktreeInfo } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { Icon } from '../../shared/ui/icon';
import { Splitter } from '../../shared/ui/splitter';
import { WorktreeDetails } from './worktree-details';
import { WorktreeStateLabel } from './worktree-state';
import { divergenceText, plural, timeAgo } from './worktree-text';

/**
 * De agent-cockpit: alle worktrees van de repository, met wat de agent erin doet, hoe ver hij
 * voor of achter loopt op de branch van deze tab, en of hij met die branch of met een andere
 * agent zou conflicteren. Rechts de gekozen worktree met wat zijn branch veranderde.
 *
 * Zolang de weergave open is, kijkt de store elke paar seconden opnieuw: wijzigingen die een
 * agent nog niet committe, meldt de watcher niet.
 */
@Component({
  selector: 'app-worktrees-page',
  imports: [CdkContextMenuTrigger, CdkMenu, CdkMenuItem, Icon, Splitter, WorktreeDetails, WorktreeStateLabel],
  templateUrl: './worktrees-page.html',
  styleUrl: './worktrees-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class WorktreesPage {

  protected readonly store = inject(WorktreeStore);
  protected readonly repositories = inject(RepositoryStore);
  protected readonly clipboard = inject(Clipboard);

  protected readonly divergence = divergenceText;
  protected readonly plural = plural;
  protected readonly listWidth = signal(360);
  protected readonly errorMessage = computed(() => {
    const error = this.store.error();

    return error === null ? null : describeError(error);
  });
  protected readonly summary = computed(() => {
    const base = this.store.base();

    return `${plural(this.store.worktrees().length, 'worktree')}, compared with ${base === '' ? 'HEAD' : base}`;
  });

  constructor() {

    inject(DestroyRef).onDestroy(this.store.watch());
  }

  /** Hoe lang geleden, gerekend vanaf het laatste laden van de lijst. */
  protected ago(date: Date): string {

    return timeAgo(date, this.store.loadedAt());
  }

  /** Kiest een worktree, maar niet opnieuw: dat zou zijn bestanden opnieuw laden. */
  protected choose(worktree: WorktreeInfo): void {

    if (worktree.path !== this.store.selected()?.path) {
      this.store.select(worktree.path);
    }
  }

  protected openTab(worktree: WorktreeInfo): void {

    void this.repositories.open(worktree.path);
  }
}
