import { Clipboard } from '@angular/cdk/clipboard';
import { CdkContextMenuTrigger, CdkMenu, CdkMenuItem } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, signal } from '@angular/core';

import { OperationStore } from '../../core/state/operation-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { WorktreeInfo } from '../../core/wails/backend';
import { describeError, errorText } from '../../core/wails/error-messages';
import { Icon } from '../../shared/ui/icon';
import { Splitter } from '../../shared/ui/splitter';
import { WorktreeActions } from './worktree-actions';
import { WorktreeDetails } from './worktree-details';
import { WorktreeStateLabel } from './worktree-state';
import { divergenceText, editingText, timeAgo } from './worktree-text';
import { plural } from '../../shared/format';
import { ErrorBanner } from '../../shared/ui/error-banner';

/**
 * De agent-cockpit: alle worktrees van de repository, met wat de agent erin doet, hoe ver hij
 * voor of achter loopt op de branch van deze tab, en of hij met die branch of met een andere
 * agent zou conflicteren. Rechts de gekozen worktree met wat zijn branch veranderde.
 *
 * Bovenaan een nieuwe agent-worktree maken; per worktree (menu of rechtsklik) openen als tab,
 * Claude Code erin starten, mergen in de basis en weghalen.
 *
 * Zolang de weergave open is, kijkt de store elke paar seconden opnieuw: wijzigingen die een
 * agent nog niet committe, meldt de watcher niet.
 */
@Component({
  selector: 'app-worktrees-page',
  imports: [ErrorBanner, CdkContextMenuTrigger, CdkMenu, CdkMenuItem, Icon, Splitter, WorktreeDetails, WorktreeStateLabel],
  templateUrl: './worktrees-page.html',
  styleUrl: './worktrees-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class WorktreesPage {

  protected readonly store = inject(WorktreeStore);
  protected readonly actions = inject(WorktreeActions);
  protected readonly operations = inject(OperationStore);
  protected readonly clipboard = inject(Clipboard);

  protected readonly divergence = divergenceText;
  protected readonly editing = editingText;
  protected readonly plural = plural;
  protected readonly describe = describeError;
  protected readonly listWidth = signal(360);
  protected readonly errorMessage = errorText(this.store.error);
  protected readonly summary = computed(() => `${plural(this.store.worktrees().length, 'worktree')}, compared with ${this.actions.base()}`);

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
}
