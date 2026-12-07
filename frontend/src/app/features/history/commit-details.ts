import { CdkContextMenuTrigger, CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, TemplateRef, computed, inject, input, output, signal } from '@angular/core';

import { tabKey } from '../../shared/ui/keys';
import { FileNavigation } from '../../core/state/file-navigation';
import { ChangeKind, CommitDetails, CommitFile } from '../../core/wails/backend';
import { fileBadge } from '../../shared/file-badge';
import { FileItem, Files } from '../../shared/files/files';
import { Icon } from '../../shared/ui/icon';
import { LinkedText } from '../../shared/ui/linked-text';
import { CommitTwins } from './commit-twins';
import { originLabel } from './origin-mark';
import { RefChips } from './ref-chips';
import { SignatureDetails } from './signature-details';
import { ShortHashPipe } from '../../shared/ui/short-hash-pipe';
import { CopyText } from '../../shared/ui/copy-text';
import { TranscriptExcerptView } from '../../shared/transcript-excerpt';
import { RepositoryStore } from '../../core/state/repository-store';

/** De tabbladen van de details: de gewijzigde bestanden (het eerste, dat open staat) en de gegevens van de commit. */
type DetailsTab = 'files' | 'details';

const TABS: { id: DetailsTab; label: string }[] = [
  { id: 'files', label: 'Files' },
  { id: 'details', label: 'Details' },
];

/**
 * De gekozen commit: bovenaan de titel, daaronder twee tabbladen: de gewijzigde bestanden, en de gegevens (bericht, auteur,
 * datum, hash, ouders, de vraag van de agent en de handtekening).
 *
 * De bestandenlijst werkt als die op de wijzigingenpagina: Aria navigeert (readonly), de selectie
 * volgt de focus.
 */
@Component({
  selector: 'app-commit-details',
  imports: [CdkContextMenuTrigger, CdkMenu, CdkMenuItem, CdkMenuTrigger, CommitTwins, DatePipe, Files, Icon, LinkedText, RefChips, SignatureDetails, ShortHashPipe, TranscriptExcerptView],
  templateUrl: './commit-details.html',
  styleUrl: './commit-details.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CommitDetailsView {

  private readonly repositories = inject(RepositoryStore);
  /** De map van de open repository, voor het uittreksel. */
  protected readonly repository = computed(() => this.repositories.repository()?.root);
  readonly details = input.required<CommitDetails>();
  readonly selectedFile = input<CommitFile | null>(null);
  /** De paden van de bestanden met een treffer voor de zoekopdracht in de wijzigingen; die staan bovenaan. */
  readonly matches = input<readonly string[]>([]);
  /** Het menu met acties op deze commit, of `null`. */
  readonly menu = input<TemplateRef<unknown> | null>(null);

  readonly selectFile = output<CommitFile>();
  /** Een ouder aangeklikt. */
  readonly selectCommit = output<string>();

  protected readonly copyText = inject(CopyText);
  protected readonly tabs = TABS;
  protected readonly originLabel = originLabel;
  /** Het open tabblad: de bestanden, tot de gebruiker de gegevens kiest; dat blijft zo bij een andere commit. */
  protected readonly tab = signal<DetailsTab>('files');
  protected readonly navigation = inject(FileNavigation);
  /** Van een verwijderd bestand is er op deze commit niets om blame op te doen. */
  protected readonly deleted = ChangeKind.ChangeDeleted;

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
  /** De bestanden voor de gedeelde lijst, met "match" bij een treffer voor de zoekopdracht. */
  protected readonly items = computed<FileItem<CommitFile>[]>(() =>
    this.files().map((file) => ({
      path: file.path,
      origPath: file.origPath,
      badge: fileBadge(file.change, file.origPath),
      tag: this.isMatch(file) ? 'match' : '',
      tagTitle: 'This file matches the search',
      lines: file.lines,
      source: file,
    })),
  );
  /** De committer alleen tonen als die verschilt van de auteur, zoals na een rebase of cherry-pick. */
  protected readonly showCommitter = computed(() => {
    const d = this.details();

    return d.committerEmail !== d.authorEmail || d.committerName !== d.authorName;
  });

  protected isMatch(file: CommitFile): boolean {

    return this.matches().includes(file.path);
  }

  /** Pijltjes, Home en End wisselen van tabblad, zoals bij Instellingen. */
  protected onTabKey(event: KeyboardEvent): void {

    const next = tabKey(event, TABS.map((item) => item.id), this.tab(), (id) => `commit-tab-${id}`);

    if (next !== null) {
      this.tab.set(next);
    }
  }

  protected choose(file: CommitFile): void {

    if (file.path !== this.selectedFile()?.path) {
      this.selectFile.emit(file);
    }
  }

  /** De gedeelde lijst geeft het pad van het gekozen bestand. */
  protected chooseByPath(path: string): void {

    const file = this.details().files.find((f) => f.path === path);

    if (file !== undefined) {
      this.choose(file);
    }
  }
}
