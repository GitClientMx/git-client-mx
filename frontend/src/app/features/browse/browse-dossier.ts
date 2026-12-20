import { Dialog } from '@angular/cdk/dialog';
import { CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, computed, effect, inject, input, output, signal, untracked } from '@angular/core';
import { Router } from '@angular/router';

import { EditorPreference } from '../../core/state/editor-preference';
import { FileNavigation } from '../../core/state/file-navigation';
import { HotspotStore } from '../../core/state/hotspot-store';
import { Latest } from '../../core/state/latest';
import { RepositoryStore } from '../../core/state/repository-store';
import { ToastStore } from '../../core/state/toast-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, BrowseInfo, Hotspot, PathCommit, RiskLevel } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { formatSize, plural, shortHash, timeAgo } from '../../shared/format';
import { confirm } from '../../shared/ui/confirm-dialog';
import { CopyText } from '../../shared/ui/copy-text';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { Icon } from '../../shared/ui/icon';
import { openAgentShare } from '../history/agent-share-dialog';
import { showStory } from '../history/story-dialog';
import { entryType } from './entry-list';
import { ShortHashPipe } from '../../shared/ui/short-hash-pipe';
import { ImageDimensions } from './browse-image';
import { AssistantStore } from '../../core/state/assistant-store';

/** Wat rechts in Browse files staat: een bestand, een map, of de hele repository (`path` is dan `''`). */
export interface DossierItem {
  name: string;
  path: string;
  kind: string;
  size: number;
}

/** Hoeveel bestanden "Hottest files in here" noemt. */
const HOTTEST = 3;

/**
 * Het gekozen bestand of de gekozen map in Browse files, als dossier (canvas D14): wat het is, alles wat je ermee kunt (de
 * knoppen en het menu ⋯), de laatste commits, wat er sindsdien veranderde, en of het een hotspot is.
 */
@Component({
  selector: 'app-browse-dossier',
  imports: [CdkMenu, CdkMenuItem, CdkMenuTrigger, ErrorBanner, Icon, ShortHashPipe],
  templateUrl: './browse-dossier.html',
  styleUrl: './browse-dossier.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class BrowseDossier {

  /** Wie het zware werk doet, voor de naam op knoppen en in uitleg. */
  protected readonly ai = inject(AssistantStore);
  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly navigation = inject(FileNavigation);
  private readonly editor = inject(EditorPreference);
  private readonly dialog = inject(Dialog);
  private readonly copyText = inject(CopyText);
  private readonly router = inject(Router);
  private readonly hotspots = inject(HotspotStore);
  private readonly toasts = inject(ToastStore);

  /** De commit (volledige hash). */
  readonly rev = input.required<string>();
  readonly item = input.required<DossierItem>();
  /** Of het bestand in het midden open staat. */
  readonly opened = input(false);
  /** Hoeveel regels het geopende bestand heeft; null als het niet open is, geen tekst heeft of een afbeelding is. */
  readonly lines = input<number | null>(null);
  /** Of het geopende bestand geen tekst heeft: binair of te groot. */
  readonly textless = input(false);
  /** De afmetingen van de geopende afbeelding. */
  readonly dimensions = input<ImageDimensions | null>(null);
  /** Wat er in de open map staat, zoals "2 folders, 5 files"; leeg voor een map die niet open is. */
  readonly contents = input('');
  /** Openen: een map in de lijst, een bestand in het midden. */
  readonly open = output<DossierItem>();

  protected readonly info = signal<BrowseInfo | null>(null);
  /** Waarom het dossier niet laadde; een actie die mislukt, komt als toast. */
  protected readonly error = signal<AppError | null>(null);
  private readonly request = new Latest();

  protected readonly describe = describeError;
  protected readonly timeAgo = timeAgo;

  protected readonly isFolder = computed(() => ['directory', 'submodule', 'root'].includes(this.item().kind));
  protected readonly isFile = computed(() => this.item().kind === 'file' || this.item().kind === 'symlink');
  protected readonly short = computed(() => shortHash(this.rev()));

  /** De regel onder de naam: wat het is, hoe groot, en wat er sindsdien veranderde. */
  protected readonly sub = computed(() => {
    const item = this.item();
    const info = this.info();
    const parts: string[] = [];

    if (item.kind === 'root') {
      parts.push('The whole repository');
    } else if (this.isFolder()) {
      parts.push(item.kind === 'submodule' ? 'Submodule' : 'Folder');
    } else {
      parts.push(entryType(item), formatSize(item.size));
    }

    if (this.contents() !== '') {
      parts.push(this.contents());
    }

    const lines = this.lines();

    if (lines !== null) {
      parts.push(plural(lines, 'line'));
    }

    if (info !== null && info.since > 0) {
      parts.push(`changed ${plural(info.since, 'time')} since this commit`);
    }

    return parts.join(' · ');
  });

  /** De hoofdknop: na deze commit veranderd laat zien wat; anders openen, en een open bestand in de editor. */
  protected readonly primary = computed<'since' | 'open' | 'editor' | 'history'>(() => {
    if ((this.info()?.since ?? 0) > 0) {
      return 'since';
    }

    if (this.item().kind === 'root' || (this.isFolder() && this.contents() !== '')) {
      return 'history';
    }

    if (this.textless()) {
      return 'history';
    }

    return this.isFile() && this.opened() ? 'editor' : 'open';
  });

  protected readonly primaryLabel = computed(() => {
    switch (this.primary()) {
      case 'since':
        return 'Changes since then';
      case 'editor':
        return 'Open in editor';
      case 'history':
        return 'History';
      default:
        return 'Open';
    }
  });

  /** De hotspot van dit bestand, als die medium of hoog is. */
  protected readonly hotspot = computed<Hotspot | null>(() => {
    const path = this.item().path;

    return this.isFile() ? (this.hotspots.report()?.files.find((file) => file.path === path && file.risk !== RiskLevel.RiskLow) ?? null) : null;
  });

  /** De heetste bestanden in deze map (medium of hoog), hoogstens drie. */
  protected readonly hottest = computed<Hotspot[]>(() => {
    if (!this.isFolder()) {
      return [];
    }

    const prefix = this.item().path === '' ? '' : `${this.item().path}/`;

    return (this.hotspots.report()?.files ?? []).filter((file) => file.path.startsWith(prefix) && file.risk !== RiskLevel.RiskLow).slice(0, HOTTEST);
  });

  /** Waar de commit staat: "the latest on main" of "31 commits behind main". */
  protected readonly where = computed(() => {
    const info = this.info();

    if (info === null) {
      return '';
    }

    const branch = info.branch === '' ? 'HEAD' : info.branch;

    if (info.latest) {
      return `the latest on ${branch}`;
    }

    return info.behind > 0 ? `${plural(info.behind, 'commit')} behind ${branch}` : `not on ${branch}`;
  });

  constructor() {

    this.hotspots.load();

    effect(() => {
      const root = this.repositories.repository()?.root;
      const rev = this.rev();
      const path = this.item().path;

      untracked(() => void this.load(root, rev, path));
    });
  }

  protected riskLabel(file: Hotspot): string {

    return this.isHigh(file) ? 'High' : 'Medium';
  }

  protected isHigh(file: Hotspot): boolean {

    return file.risk === RiskLevel.RiskHigh;
  }

  protected async primaryAction(): Promise<void> {

    switch (this.primary()) {
      case 'since':
        await this.changesSince();
        break;
      case 'editor':
        await this.openInEditor();
        break;
      case 'history':
        await this.history();
        break;
      default:
        this.open.emit(this.item());
    }
  }

  protected openItem(): void {

    this.open.emit(this.item());
  }

  protected async openInEditor(): Promise<void> {

    await this.run(() => this.backend.openInEditor(this.root(), this.rev(), this.item().path, this.editor.command()));
  }

  protected async blame(): Promise<void> {

    await this.navigation.showBlame(this.item().path, this.rev());
  }

  protected async history(): Promise<void> {

    await this.navigation.showHistory(this.item().path);
  }

  protected async showCommit(commit: PathCommit): Promise<void> {

    await this.navigation.showCommit(commit.hash);
  }

  protected async openPath(path: string): Promise<void> {

    await this.navigation.showTree(this.rev(), { path });
  }

  /** Compare van deze commit tot de branch van HEAD: wat er sindsdien veranderde. */
  protected async changesSince(): Promise<void> {

    const branch = this.info()?.branch ?? '';

    await this.router.navigate(['/compare'], { queryParams: { a: this.rev(), b: branch === '' ? 'HEAD' : branch, diff: 'direct' } });
  }

  protected story(): void {

    void showStory(this.dialog, { title: this.item().path, path: this.item().path, rev: this.rev(), base: '' });
  }

  protected whoWrote(): void {

    void openAgentShare(this.dialog);
  }

  /** Zet deze versie terug in de werkmap, na een vraag; de huidige versie blijft bewaard voor Undo. */
  protected async restore(): Promise<void> {

    const path = this.item().path;
    const sure = await confirm(this.dialog, {
      title: 'Restore this version?',
      message: `${path} goes back to how it was in ${this.short()}. What is in your working tree now is kept, so you can undo it.`,
      confirm: 'Restore',
    });

    if (sure && (await this.run(() => this.backend.restoreFile(this.root(), this.rev(), path)))) {
      this.toasts.success(`Restored ${this.item().name} from ${this.short()}. Undo brings your version back.`);
    }
  }

  protected async saveCopy(): Promise<void> {

    const file = await this.backend.chooseSaveFile('Save a copy', this.item().name);

    if (file !== null && (await this.run(() => this.backend.saveFileCopy(this.root(), this.rev(), this.item().path, file)))) {
      this.toasts.success(`Saved a copy of ${this.item().name}.`);
    }
  }

  protected copyPath(): void {

    this.copyText.copy(this.item().path, 'the path');
  }

  protected async copyContents(): Promise<void> {

    await this.run(async () => {
      const file = await this.backend.browseFile(this.root(), this.rev(), this.item().path);

      if (file.binary || file.tooLarge) {
        this.toasts.error('This file has no text to copy.');

        return;
      }

      this.copyText.copy(file.text, 'the file', `Copied ${plural(file.text.split('\n').length, 'line')}.`);
    });
  }

  protected async copyLink(): Promise<void> {

    await this.run(async () => {
      const url = await this.backend.fileUrl(this.root(), this.rev(), this.item().path, this.isFolder());

      if (url === '') {
        this.toasts.error('The remote is not on a forge the app knows, so there is no link.');

        return;
      }

      this.copyText.copy(url, 'the link', 'Copied the link. It works once this commit is pushed.');
    });
  }

  private root(): string {

    return this.repositories.repository()?.root ?? '';
  }

  /** Voert een actie uit; een fout komt als toast. Geeft of het lukte. */
  private async run(action: () => Promise<void>): Promise<boolean> {

    try {
      await action();

      return true;
    } catch (error) {
      this.toasts.failure(error);

      return false;
    }
  }

  private async load(root: string | undefined, rev: string, path: string): Promise<void> {

    const isCurrent = this.request.next();

    this.info.set(null);
    this.error.set(null);

    if (root === undefined || rev === '') {
      return;
    }

    try {
      const info = await this.backend.browseInfo(root, rev, path);

      if (isCurrent()) {
        this.info.set(info);
      }
    } catch (error) {
      if (isCurrent()) {
        this.error.set(toAppError(error));
      }
    }
  }
}
