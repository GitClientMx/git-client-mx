import { Dialog } from '@angular/cdk/dialog';
import { CdkMenu, CdkMenuItem } from '@angular/cdk/menu';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, input, signal } from '@angular/core';
import { Router } from '@angular/router';

import { FileNavigation } from '../../core/state/file-navigation';
import { StashStore, stashTitle } from '../../core/state/stash-store';
import { Stash, StashFile } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { fileBadge } from '../../shared/file-badge';
import { FileItem, Files } from '../../shared/files/files';
import { DiffPanel } from '../../shared/diff/diff-panel';
import { Icon } from '../../shared/ui/icon';
import { Splitter } from '../../shared/ui/splitter';
import { applyStash, dropStash } from './stash-actions';
import { PluralPipe } from '../../shared/ui/plural-pipe';
import { ShortHashPipe } from '../../shared/ui/short-hash-pipe';
import { CopyText } from '../../shared/ui/copy-text';

/**
 * De gekozen stash: wanneer en waarop hij gemaakt is, toepassen en weggooien, de bestanden en de
 * diff van het gekozen bestand.
 */
@Component({
  selector: 'app-stash-details',
  imports: [PluralPipe, Files, CdkMenu, CdkMenuItem, DatePipe, DiffPanel, Icon, Splitter, ShortHashPipe],
  templateUrl: './stash-details.html',
  styleUrl: './stash-details.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class StashDetails {

  protected readonly store = inject(StashStore);
  private readonly dialog = inject(Dialog);
  private readonly router = inject(Router);
  protected readonly navigation = inject(FileNavigation);
  protected readonly copyText = inject(CopyText);

  readonly stash = input.required<Stash>();

  protected readonly filesWidth = signal(280);
  protected readonly title = computed(() => stashTitle(this.stash()));
  protected readonly filesErrorMessage = errorText(this.store.filesError);
  protected readonly diffLabel = computed(() => (this.store.selectedFile()?.untracked ? 'Untracked' : 'Stash'));

  /** De bestanden voor de gedeelde lijst. */
  protected readonly items = computed<FileItem<StashFile>[]>(() =>
    (this.store.files() ?? []).map((file) => ({ path: file.path, origPath: file.origPath, badge: fileBadge(file.change, file.origPath), lines: file.lines, source: file })),
  );

  /** De gedeelde lijst geeft het pad van het gekozen bestand. */
  protected chooseByPath(path: string): void {

    const file = this.store.files()?.find((f) => f.path === path);

    if (file !== undefined) {
      this.store.selectFile(file);
    }
  }

  protected apply(pop: boolean): Promise<void> {

    return applyStash(this.store, this.router, this.stash(), pop);
  }

  protected drop(): Promise<void> {

    return dropStash(this.dialog, this.store, this.stash(), this.store.files()?.length ?? null);
  }
}
