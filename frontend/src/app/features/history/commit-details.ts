import { Listbox, Option } from '@angular/aria/listbox';
import { Clipboard } from '@angular/cdk/clipboard';
import { CdkMenuTrigger } from '@angular/cdk/menu';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, TemplateRef, computed, inject, input, output, signal } from '@angular/core';

import { CommitDetails, CommitFile } from '../../core/wails/backend';
import { fileBadge } from '../../shared/file-badge';
import { Icon } from '../../shared/ui/icon';
import { splitPath } from '../../shared/paths';
import { RefChips } from './ref-chips';

/**
 * De gekozen commit: bericht, auteur, datum, hash, ouders en de gewijzigde bestanden.
 *
 * De bestandenlijst werkt als die op de wijzigingenpagina: Aria navigeert (readonly), de selectie
 * volgt de focus.
 */
@Component({
  selector: 'app-commit-details',
  imports: [CdkMenuTrigger, DatePipe, Icon, Listbox, Option, RefChips],
  templateUrl: './commit-details.html',
  styleUrl: './commit-details.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '(focusin)': 'onFocusIn($event)' },
})
export class CommitDetailsView {

  readonly details = input.required<CommitDetails>();
  readonly selectedFile = input<CommitFile | null>(null);
  /** Het menu met acties op deze commit, of `null`. */
  readonly menu = input<TemplateRef<unknown> | null>(null);

  readonly selectFile = output<CommitFile>();
  /** Een ouder aangeklikt. */
  readonly selectCommit = output<string>();

  private readonly clipboard = inject(Clipboard);

  protected readonly copied = signal(false);
  protected readonly value = computed(() => {
    const file = this.selectedFile();

    return file === null ? [] : [file.path];
  });
  /** De committer alleen tonen als die verschilt van de auteur, zoals na een rebase of cherry-pick. */
  protected readonly showCommitter = computed(() => {
    const d = this.details();

    return d.committerEmail !== d.authorEmail || d.committerName !== d.authorName;
  });

  protected badge(file: CommitFile): ReturnType<typeof fileBadge> {

    return fileBadge(file.change, file.origPath);
  }

  protected name(file: CommitFile): string {

    return splitPath(file.path).name;
  }

  protected dir(file: CommitFile): string {

    return splitPath(file.path).dir;
  }

  protected copyHash(): void {

    if (this.clipboard.copy(this.details().hash)) {
      this.copied.set(true);
      setTimeout(() => this.copied.set(false), 1500);
    }
  }

  protected onFocusIn(event: FocusEvent): void {

    const item = event.target instanceof Element ? event.target.closest<HTMLElement>('[data-path]') : null;
    const path = item?.dataset['path'];
    const file = this.details().files.find((f) => f.path === path);

    if (file !== undefined && file.path !== this.selectedFile()?.path) {
      this.selectFile.emit(file);
    }
  }
}
