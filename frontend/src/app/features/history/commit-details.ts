import { Listbox, Option } from '@angular/aria/listbox';
import { Clipboard } from '@angular/cdk/clipboard';
import { CdkContextMenuTrigger, CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, TemplateRef, computed, inject, input, output, signal } from '@angular/core';

import { FileNavigation } from '../../core/state/file-navigation';
import { ChangeKind, CommitDetails, CommitFile } from '../../core/wails/backend';
import { fileBadge } from '../../shared/file-badge';
import { Icon } from '../../shared/ui/icon';
import { LinkedText } from '../../shared/ui/linked-text';
import { splitPath } from '../../shared/paths';
import { RefChips } from './ref-chips';
import { PluralPipe } from '../../shared/ui/plural-pipe';
import { SignatureDetails } from './signature-details';

/**
 * De gekozen commit: bericht, auteur, datum, hash, ouders, de handtekening en de gewijzigde bestanden.
 *
 * De bestandenlijst werkt als die op de wijzigingenpagina: Aria navigeert (readonly), de selectie
 * volgt de focus.
 */
@Component({
  selector: 'app-commit-details',
  imports: [PluralPipe, CdkContextMenuTrigger, CdkMenu, CdkMenuItem, CdkMenuTrigger, DatePipe, Icon, LinkedText, Listbox, Option, RefChips, SignatureDetails],
  templateUrl: './commit-details.html',
  styleUrl: './commit-details.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '(focusin)': 'onFocusIn($event)' },
})
export class CommitDetailsView {

  readonly details = input.required<CommitDetails>();
  readonly selectedFile = input<CommitFile | null>(null);
  /** De paden van de bestanden met een treffer voor de zoekopdracht in de wijzigingen; die staan bovenaan. */
  readonly matches = input<readonly string[]>([]);
  /** Het menu met acties op deze commit, of `null`. */
  readonly menu = input<TemplateRef<unknown> | null>(null);

  readonly selectFile = output<CommitFile>();
  /** Een ouder aangeklikt. */
  readonly selectCommit = output<string>();

  protected readonly clipboard = inject(Clipboard);
  protected readonly navigation = inject(FileNavigation);
  /** Van een verwijderd bestand is er op deze commit niets om blame op te doen. */
  protected readonly deleted = ChangeKind.ChangeDeleted;

  protected readonly copied = signal(false);
  /** De bestanden, die met een treffer eerst; verder in de volgorde van git. */
  protected readonly files = computed(() => {
    const matches = new Set(this.matches());
    const files = this.details().files;

    return matches.size === 0 ? files : [...files.filter((f) => matches.has(f.path)), ...files.filter((f) => !matches.has(f.path))];
  });
  protected readonly matchCount = computed(() => {
    const matches = new Set(this.matches());

    return this.details().files.filter((f) => matches.has(f.path)).length;
  });
  protected readonly value = computed(() => {
    const file = this.selectedFile();

    return file === null ? [] : [file.path];
  });
  /** De committer alleen tonen als die verschilt van de auteur, zoals na een rebase of cherry-pick. */
  protected readonly showCommitter = computed(() => {
    const d = this.details();

    return d.committerEmail !== d.authorEmail || d.committerName !== d.authorName;
  });

  protected isMatch(file: CommitFile): boolean {

    return this.matches().includes(file.path);
  }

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

  protected choose(file: CommitFile): void {

    if (file.path !== this.selectedFile()?.path) {
      this.selectFile.emit(file);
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
