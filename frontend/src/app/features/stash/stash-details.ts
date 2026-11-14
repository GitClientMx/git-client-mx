import { Dialog } from '@angular/cdk/dialog';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, input, signal } from '@angular/core';
import { Router } from '@angular/router';

import { StashStore, stashTitle } from '../../core/state/stash-store';
import { Stash, StashFile } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { FileBadge, fileBadge } from '../../shared/file-badge';
import { DiffPanel } from '../../shared/diff/diff-panel';
import { splitPath } from '../../shared/paths';
import { confirm } from '../../shared/ui/confirm-dialog';
import { Splitter } from '../../shared/ui/splitter';

/**
 * De gekozen stash: wanneer en waarop hij gemaakt is, toepassen en weggooien, de bestanden en de
 * diff van het gekozen bestand.
 */
@Component({
  selector: 'app-stash-details',
  imports: [DatePipe, DiffPanel, Splitter],
  templateUrl: './stash-details.html',
  styleUrl: './stash-details.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class StashDetails {

  protected readonly store = inject(StashStore);
  private readonly dialog = inject(Dialog);
  private readonly router = inject(Router);

  readonly stash = input.required<Stash>();

  protected readonly filesWidth = signal(280);
  protected readonly title = computed(() => stashTitle(this.stash()));
  protected readonly filesErrorMessage = computed(() => {
    const error = this.store.filesError();

    return error === null ? null : describeError(error);
  });
  protected readonly diffLabel = computed(() => (this.store.selectedFile()?.untracked ? 'Niet gevolgd' : 'Stash'));

  protected badge(file: StashFile): FileBadge {

    return fileBadge(file.change, file.origPath);
  }

  protected name(file: StashFile): string {

    return splitPath(file.path).name;
  }

  protected dir(file: StashFile): string {

    return splitPath(file.path).dir;
  }

  protected async apply(pop: boolean): Promise<void> {

    if ((await this.store.apply(this.stash(), pop)) === 'conflict') {
      await this.router.navigateByUrl('/changes');
    }
  }

  protected async drop(): Promise<void> {

    const count = this.store.files()?.length ?? 0;
    const ok = await confirm(this.dialog, {
      title: 'Stash weggooien?',
      message: `"${this.title()}" gaat weg, met ${count === 1 ? 'het bestand' : `de ${count} bestanden`} erin. Dat is niet ongedaan te maken.`,
      confirm: 'Weggooien',
      danger: true,
    });

    if (ok) {
      await this.store.drop(this.stash());
    }
  }
}
