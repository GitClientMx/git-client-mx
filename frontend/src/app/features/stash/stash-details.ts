import { Clipboard } from '@angular/cdk/clipboard';
import { Dialog } from '@angular/cdk/dialog';
import { CdkContextMenuTrigger, CdkMenu, CdkMenuItem } from '@angular/cdk/menu';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, input, signal } from '@angular/core';
import { Router } from '@angular/router';

import { FileNavigation } from '../../core/state/file-navigation';
import { StashStore, stashTitle } from '../../core/state/stash-store';
import { Stash, StashFile } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { FileBadge, fileBadge } from '../../shared/file-badge';
import { DiffPanel } from '../../shared/diff/diff-panel';
import { Icon } from '../../shared/ui/icon';
import { splitPath } from '../../shared/paths';
import { Splitter } from '../../shared/ui/splitter';
import { applyStash, dropStash } from './stash-actions';

/**
 * De gekozen stash: wanneer en waarop hij gemaakt is, toepassen en weggooien, de bestanden en de
 * diff van het gekozen bestand.
 */
@Component({
  selector: 'app-stash-details',
  imports: [CdkContextMenuTrigger, CdkMenu, CdkMenuItem, DatePipe, DiffPanel, Icon, Splitter],
  templateUrl: './stash-details.html',
  styleUrl: './stash-details.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class StashDetails {

  protected readonly store = inject(StashStore);
  private readonly dialog = inject(Dialog);
  private readonly router = inject(Router);
  protected readonly navigation = inject(FileNavigation);
  protected readonly clipboard = inject(Clipboard);

  readonly stash = input.required<Stash>();

  protected readonly filesWidth = signal(280);
  protected readonly title = computed(() => stashTitle(this.stash()));
  protected readonly filesErrorMessage = computed(() => {
    const error = this.store.filesError();

    return error === null ? null : describeError(error);
  });
  protected readonly diffLabel = computed(() => (this.store.selectedFile()?.untracked ? 'Untracked' : 'Stash'));

  protected badge(file: StashFile): FileBadge {

    return fileBadge(file.change, file.origPath);
  }

  protected name(file: StashFile): string {

    return splitPath(file.path).name;
  }

  protected dir(file: StashFile): string {

    return splitPath(file.path).dir;
  }

  protected apply(pop: boolean): Promise<void> {

    return applyStash(this.store, this.router, this.stash(), pop);
  }

  protected drop(): Promise<void> {

    return dropStash(this.dialog, this.store, this.stash(), this.store.files()?.length ?? null);
  }
}
