import { Dialog } from '@angular/cdk/dialog';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { ChangesStore } from '../../core/state/changes-store';
import { StashStore, stashTitle } from '../../core/state/stash-store';
import { describeError } from '../../core/wails/error-messages';
import { Icon } from '../../shared/ui/icon';
import { Splitter } from '../../shared/ui/splitter';
import { stashChanges } from './stash-dialog';
import { StashDetails } from './stash-details';

/**
 * De weergave Stashes: links de lijst, rechts de gekozen stash met bestanden en diff, en
 * toepassen of weggooien. Bovenaan de lokale wijzigingen opbergen.
 */
@Component({
  selector: 'app-stashes-page',
  imports: [DatePipe, Icon, Splitter, StashDetails],
  templateUrl: './stashes-page.html',
  styleUrl: './stashes-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class StashesPage {

  protected readonly store = inject(StashStore);
  private readonly changes = inject(ChangesStore);
  private readonly dialog = inject(Dialog);

  protected readonly title = stashTitle;
  protected readonly listWidth = signal(320);
  protected readonly canStash = computed(() => (this.changes.status()?.files.length ?? 0) > 0 && !this.store.busy());
  protected readonly errorMessage = computed(() => {
    const error = this.store.error();

    return error === null ? null : describeError(error);
  });

  protected stashChanges(): void {

    void stashChanges(this.dialog, this.store, this.changes);
  }
}
