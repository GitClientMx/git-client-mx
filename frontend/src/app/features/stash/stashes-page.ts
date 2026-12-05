import { Dialog } from '@angular/cdk/dialog';
import { CdkContextMenuTrigger, CdkMenu, CdkMenuItem } from '@angular/cdk/menu';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { Router } from '@angular/router';

import { ChangesStore } from '../../core/state/changes-store';
import { StashStore, stashTitle } from '../../core/state/stash-store';
import { Stash } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { Icon } from '../../shared/ui/icon';
import { Splitter } from '../../shared/ui/splitter';
import { applyStash, branchFromStash, dropStash } from './stash-actions';
import { stashChanges } from './stash-dialog';
import { StashDetails } from './stash-details';
import { PluralPipe } from '../../shared/ui/plural-pipe';

/**
 * De weergave Stashes: links de lijst, rechts de gekozen stash met bestanden en diff, en
 * toepassen of weggooien. Bovenaan de lokale wijzigingen opbergen. Een rechtsklik op een stash
 * opent een menu om hem toe te passen of weg te gooien.
 */
@Component({
  selector: 'app-stashes-page',
  imports: [PluralPipe, CdkContextMenuTrigger, CdkMenu, CdkMenuItem, DatePipe, Icon, Splitter, StashDetails],
  templateUrl: './stashes-page.html',
  styleUrl: './stashes-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class StashesPage {

  protected readonly store = inject(StashStore);
  private readonly changes = inject(ChangesStore);
  private readonly dialog = inject(Dialog);
  private readonly router = inject(Router);

  protected readonly title = stashTitle;
  protected readonly listWidth = signal(320);
  protected readonly canStash = computed(() => (this.changes.status()?.files.length ?? 0) > 0 && !this.store.busy());
  protected readonly errorMessage = errorText(this.store.error);

  protected stashChanges(): void {

    void stashChanges(this.dialog, this.store, this.changes);
  }

  /** Kiest een stash, maar niet opnieuw: dat zou zijn bestanden opnieuw laden. */
  protected choose(stash: Stash): void {

    if (stash.hash !== this.store.selected()?.hash) {
      this.store.select(stash.hash);
    }
  }

  protected apply(stash: Stash, pop: boolean): void {

    void applyStash(this.store, this.router, stash, pop);
  }

  protected branch(stash: Stash): void {

    void branchFromStash(this.dialog, this.store, this.router, stash);
  }

  protected drop(stash: Stash): void {

    const files = stash.hash === this.store.selected()?.hash ? (this.store.files()?.length ?? null) : null;

    void dropStash(this.dialog, this.store, stash, files);
  }
}
