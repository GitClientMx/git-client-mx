import { Dialog } from '@angular/cdk/dialog';
import { CdkContextMenuTrigger, CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, DestroyRef, ElementRef, computed, effect, inject, signal, untracked } from '@angular/core';
import { ActivatedRoute, Router } from '@angular/router';

import { HotspotStore } from '../../core/state/hotspot-store';
import { Latest } from '../../core/state/latest';
import { repositoryQueryParams } from '../../core/state/repository-query-params';
import { RepositoryStore } from '../../core/state/repository-store';
import { Resource } from '../../core/state/resource';
import { ToastStore } from '../../core/state/toast-store';
import { toAppError } from '../../core/wails/app-error';
import { Backend, BackendEvent, BrowseInfo, FileContent, RiskLevel, TreeItem, TreeListing } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { CodeViewer } from '../../shared/code-viewer/code-viewer';
import { isImagePath } from '../../shared/diff/diff-preferences';
import { linkTarget } from '../../shared/markdown/markdown-document';
import { MarkdownView } from '../../shared/markdown/markdown-view';
import { formatSize, plural, shortHash, timeAgo } from '../../shared/format';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { Icon } from '../../shared/ui/icon';
import { Splitter } from '../../shared/ui/splitter';
import { CopyText } from '../../shared/ui/copy-text';
import { showRepoTour } from '../history/repo-tour-dialog';
import { BrowseDossier, DossierItem } from './browse-dossier';
import { BrowseEditing } from './browse-editing';
import { BrowseImage } from './browse-image';
import { BrowseItemMenu, MenuTarget } from './browse-item-menu';
import { BrowsePicture } from './browse-picture';
import { hasText, isMarkdownPath, lineCount, linesContaining } from './browse-text';
import { BrowseTrail } from './browse-trail';
import { BrowseTree } from './browse-tree';
import { Sort, SortKey, ariaSort, entryType, parentDir, sortEntries, sortMark, toggledSort } from './entry-list';
import { Commands } from '../palette/commands';
import { InputText } from '../../shared/ui/field-events';
import { baseName } from '../../shared/paths';

/** Een deel van het pad boven in beeld: de naam en de map waar een klik heen gaat. */
interface Crumb {
  name: string;
  dir: string;
}

/** Een hotspot als chip in de lijst: Warm (medium) of Hot (hoog), met de redenen in de title. */
interface Heat {
  label: string;
  high: boolean;
  why: string;
}

/**
 * De weergave Browse (ROADMAP 53, canvas D14). Boven een zin over welke commit je bekijkt, met de keuze van de commit; dan
 * Terug, Vooruit, Omhoog, het pad en zoeken in de map of het bestand. Rechts het gekozen bestand of de map als dossier, met
 * alles wat je ermee kunt (`BrowseDossier`). Verder ingericht zoals Verkenner: de mappen en bestanden zoals ze op een commit stonden, zonder
 * uit te checken. Links de boom met mappen en bestanden, boven Terug, Vooruit, Omhoog en het pad, rechts de inhoud van de map als lijst
 * met kolommen die je sorteert, onderaan een statusbalk. Een klik kiest, dubbelklikken of Enter opent. De URL bepaalt wat er
 * te zien is: `rev` (een volledige hash), `dir` (een map) of `path` (een bestand). Vanuit een bestand kun je naar de
 * geschiedenis ervan of naar Blame op deze commit. Op de nieuwste commit staat het bestand uit de werkmap er meteen om te bewerken;
 * Wat je typt, wordt vanzelf opgeslagen (`FileDrafts`), en wat anderen aan het bestand veranderen komt vanzelf in beeld.
 * Een afbeelding staat als afbeelding in het midden (`BrowseImage`); een SVG is ook tekst, met een wissel naar de bron.
 * Een Markdown-bestand staat er gerenderd (`MarkdownView`), met dezelfde wissel naar de bron om te bewerken.
 */
@Component({
  selector: 'app-browse-page',
  imports: [BrowseDossier, BrowseImage, BrowseItemMenu, BrowseTree, CdkContextMenuTrigger, CdkMenu, CdkMenuItem, CdkMenuTrigger, CodeViewer, ErrorBanner, Icon, MarkdownView, Splitter, InputText],
  templateUrl: './browse-page.html',
  styleUrl: './browse-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '(keydown)': 'key($event)' },
})
export class BrowsePage {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly dialog = inject(Dialog);
  private readonly copier = inject(CopyText);
  private readonly hotspots = inject(HotspotStore);
  private readonly toasts = inject(ToastStore);

  private readonly params = repositoryQueryParams();

  /** De commit uit de URL; zonder die is het de commit waar HEAD op staat, zodat de tab Browse files meteen iets toont. */
  protected readonly rev = computed(() => this.params().get('rev') ?? this.repositories.repository()?.head.commit ?? '');
  protected readonly dir = computed(() => this.params().get('dir') ?? '');
  protected readonly path = computed(() => this.params().get('path') ?? '');

  /** De map of het bestand in beeld; alleen het antwoord op de laatste keuze telt. */
  private readonly shown = new Resource<Shown>(NOTHING_SHOWN, { clearOnError: true });
  protected readonly listing = computed(() => this.shown.value().listing);
  protected readonly file = computed(() => this.shown.value().file);
  protected readonly loading = this.shown.loading;
  protected readonly error = this.shown.error;
  /** Waar de commit staat ten opzichte van HEAD, voor de kop. */
  protected readonly info = signal<BrowseInfo | null>(null);
  /** Of de kop van de commit er is, of niet te halen was: pas dan is bekend of een afbeelding uit de werkmap komt. */
  private readonly infoSettled = signal(false);
  private readonly infoRequest = new Latest();
  /** Of de commit de nieuwste is: dan staat ze op schijf, en is het open bestand te bewerken. */
  protected readonly latest = computed(() => this.info()?.latest === true);
  /** Tekst om de map op te filteren, op naam. */
  protected readonly filter = signal('');
  /** Tekst om in het open bestand te vinden. */
  protected readonly find = signal('');

  protected readonly describe = describeError;
  protected readonly formatSize = formatSize;
  protected readonly entryType = entryType;
  protected readonly sortMark = sortMark;
  protected readonly ariaSort = ariaSort;
  protected readonly timeAgo = timeAgo;
  protected readonly repositoryRoot = computed(() => this.repositories.repository()?.root ?? '');
  protected readonly repositoryName = computed(() => this.repositories.repository()?.name ?? '/');

  /** Hoe breed de boom links is, in pixels; te slepen aan de lijn ernaast. */
  protected readonly treeWidth = signal(240);
  protected readonly sort = signal<Sort>({ key: 'name', descending: false });
  /** Het pad van de regel die gekozen is in de lijst; leeg is niets. */
  protected readonly selected = signal('');

  /** Het open bestand is een afbeelding. */
  protected readonly isImage = computed(() => isImagePath(this.file()?.path ?? ''));
  /** Of het open bestand tekst heeft om te lezen of te bewerken: bij afbeeldingen alleen een SVG. */
  protected readonly textual = computed(() => {
    const file = this.file();

    return file !== null && hasText(file);
  });
  /** Het open bestand is Markdown. */
  protected readonly isMarkdown = computed(() => isMarkdownPath(this.file()?.path ?? ''));
  /** Wat een SVG of een Markdown-bestand laat zien: de afbeelding of de gerenderde tekst, of de bron. */
  protected readonly view = signal<'preview' | 'source'>('preview');
  protected readonly showsImage = computed(() => this.isImage() && (!this.textual() || this.view() === 'preview'));
  protected readonly showsMarkdown = computed(() => this.isMarkdown() && this.textual() && this.view() === 'preview');

  /** De afbeelding van het open bestand, en die in een Markdown-bestand. */
  protected readonly picture: BrowsePicture;
  /** Het bewerken van het open bestand op de nieuwste commit. */
  protected readonly editing: BrowseEditing;

  /** De regels van de map, in de volgorde van de kolomkop waarop gesorteerd is. */
  protected readonly entries = computed(() => {
    const filter = this.filter().trim().toLowerCase();
    const items = this.listing()?.entries ?? [];

    return sortEntries(filter === '' ? items : items.filter((item) => item.name.toLowerCase().includes(filter)), this.sort());
  });
  protected readonly selectedItem = computed(() => this.entries().find((item) => item.path === this.selected()) ?? null);

  /** Wat er in de open map staat, voor het dossier: "2 folders, 5 files". */
  protected readonly contents = computed(() => {
    const items = this.listing()?.entries ?? [];
    const folders = items.filter((item) => item.kind === 'directory' || item.kind === 'submodule').length;
    const parts = [folders > 0 ? plural(folders, 'folder') : '', items.length - folders > 0 ? plural(items.length - folders, 'file') : ''];

    return parts.filter((part) => part !== '').join(', ');
  });

  /** Wat rechts staat: het open bestand, anders de gekozen regel, anders de map zelf. */
  protected readonly dossierItem = computed<DossierItem>(() => {
    const file = this.file();

    if (file !== null) {
      // Bij een groot bestand kent File de grootte niet; de afbeelding wel.
      return { name: baseName(file.path), path: file.path, kind: 'file', size: this.picture.image()?.size ?? file.size };
    }

    const chosen = this.selectedItem();

    if (chosen !== null) {
      return { name: chosen.name, path: chosen.path, kind: chosen.kind, size: chosen.size };
    }

    const dir = this.dir();

    return dir === '' ? { name: this.repositoryName(), path: '', kind: 'root', size: 0 } : { name: baseName(dir), path: dir, kind: 'directory', size: 0 };
  });

  /** Wat er in de open map staat, alleen als het dossier over die map gaat. */
  protected readonly dossierContents = computed(() => (this.file() === null && this.selectedItem() === null ? this.contents() : ''));

  /** Hoeveel regels het open bestand heeft; null zonder tekst en bij een afbeelding. */
  protected readonly fileLines = computed(() => {
    const file = this.file();

    if (file === null || !this.textual() || this.isImage()) {
      return null;
    }

    return lineCount(file.text);
  });

  /** De regels van het open bestand waarin de zoektekst staat. */
  protected readonly found = computed(() => linesContaining(this.editing.draft()?.text ?? this.file()?.text ?? '', this.find()));

  protected readonly matchCount = computed(() => (this.found().size === 1 ? '1 line' : `${this.found().size} lines`));

  /** De hotspots op pad, voor de chips in de lijst. */
  private readonly heatByPath = computed(() => new Map((this.hotspots.report()?.files ?? []).map((file) => [file.path, file])));

  /** Waar Terug en Vooruit heen gaan. */
  protected readonly trail = new BrowseTrail();
  protected readonly canGoUp = computed(() => this.dir() !== '' || this.path() !== '');

  /** De kop: "abc1234", of een bestand erin. */
  protected readonly shortRev = computed(() => shortHash(this.rev()));

  /** De map van het bestand dat open is, of de map die open is: het pad boven in beeld loopt hier tot. */
  protected readonly shownDir = computed(() => {
    const path = this.path();

    return path === '' ? this.dir() : path.split('/').slice(0, -1).join('/');
  });

  protected readonly crumbs = computed<Crumb[]>(() => {
    const parts = (this.path() === '' ? this.dir() : this.path()).split('/').filter((part) => part !== '');

    return parts.map((name, index) => ({ name, dir: parts.slice(0, index + 1).join('/') }));
  });

  constructor() {

    effect(() => {
      const root = this.repositories.repository()?.root;
      const rev = this.rev();
      const dir = this.dir();
      const path = this.path();

      untracked(() => void this.load(root, rev, dir, path));
    });

    // Elke nieuwe plek komt achter de vorige in het spoor, tenzij Terug of Vooruit er net heen ging; dan staat ze er al.
    effect(() => {
      const place = { dir: this.dir(), path: this.path() };
      // Twee werkmappen van dezelfde repository staan vaak op dezelfde commit: de map hoort er ook bij.
      const key = `${this.repositoryRoot()}\n${this.rev()}`;

      untracked(() => this.trail.visit(place, key));
    });

    // Een andere repository, map of commit: er is niets meer gekozen, en het filter en de zoektekst vervallen.
    effect(() => {
      this.repositoryRoot();
      this.rev();
      this.dir();
      this.path();

      untracked(() => {
        this.selected.set('');
        this.filter.set('');
        this.find.set('');
        this.view.set('preview');
      });
    });

    effect(() => {
      const root = this.repositories.repository()?.root;
      const rev = this.rev();

      untracked(() => void this.loadInfo(root, rev));
    });

    // Na de effecten hierboven: bij een andere commit moet `loadInfo` de kop al leeg hebben gemaakt voor de afbeelding kijkt,
    // anders haalt die nog de afbeelding bij de oude kop.
    this.picture = new BrowsePicture({ root: this.repositoryRoot, rev: this.rev, file: this.file, latest: this.latest, settled: this.infoSettled });
    this.editing = new BrowseEditing({ root: this.repositoryRoot, file: this.file, latest: this.latest });

    const stopListening = this.backend.on(BackendEvent.BrowseFileChanged, ({ root, path }) => {
      if (root === this.repositoryRoot() && path === this.editing.watched()) {
        void this.picture.load();

        if (this.textual()) {
          void this.editing.open(root, path);
        }
      }
    });

    inject(DestroyRef).onDestroy(stopListening);

    this.hotspots.load();
    this.listenInViewer();
  }

  /** De chip van een bestand dat een hotspot is (medium of hoog); null voor de rest. */
  protected heat(item: TreeItem): Heat | null {

    const hot = this.heatByPath().get(item.path);

    if (hot === undefined || hot.risk === RiskLevel.RiskLow) {
      return null;
    }

    const high = hot.risk === RiskLevel.RiskHigh;

    return { label: high ? 'Hot' : 'Warm', high, why: hot.reasons.join(', ') };
  }

  /** Terug naar de afbeelding van een SVG: eerst opslaan, zodat die laat zien wat er getypt is. */
  protected async showImage(): Promise<void> {

    this.view.set('preview');
    await this.editing.save();
    await this.picture.load();
  }

  /**
   * Een link in een Markdown-bestand: een bestand of map in de repository opent hier, in dezelfde commit; een webadres gaat
   * naar de browser. Een kopje in dit bestand regelt `MarkdownView` zelf.
   */
  protected async followLink(href: string): Promise<void> {

    const file = this.file();

    if (file === null) {
      return;
    }

    const target = linkTarget(href, file.path);

    if (target.kind === 'web') {
      await this.backend.openUrl(target.url).catch((error: unknown) => this.toasts.error(describeError(toAppError(error))));
    } else if (target.kind === 'repository') {
      await this.openInRepository(target.path, target.directory);
    } else if (target.kind === 'anchor') {
      this.toasts.error(`There is no heading “${target.anchor}” in this file.`);
    } else {
      this.toasts.error(`This link does not open here: ${href}`);
    }
  }

  /** Opent een pad uit een link: een map als map, een bestand als bestand; wat er in deze commit niet is, meldt het. */
  private async openInRepository(path: string, directory: boolean): Promise<void> {

    if (path === this.path()) {
      return;
    }

    if (directory || path === '') {
      await this.goTo(path);

      return;
    }

    try {
      const listing = await this.backend.browseTree(this.repositoryRoot(), this.rev(), parentDir(path));
      const entry = listing.entries.find((item) => item.path === path);

      if (entry === undefined) {
        this.toasts.error(`${path} is not in this commit.`);
      } else {
        await this.open(entry);
      }
    } catch (error) {
      this.toasts.error(describeError(toAppError(error)));
    }
  }

  protected onFilter(value: string): void {

    this.filter.set(value);
  }

  protected onFind(value: string): void {

    this.find.set(value);
  }

  /** Openen vanuit het dossier: een map in de lijst, een bestand in het midden; de hele repository is er al. */
  protected async openFromDossier(item: DossierItem): Promise<void> {

    if (item.kind !== 'root') {
      await this.open({ name: item.name, path: item.path, kind: item.kind, size: item.size });
    }
  }

  /** Terug naar de commit van HEAD, op dezelfde plek. */
  protected async toLatest(): Promise<void> {

    await this.router.navigate([], { relativeTo: this.route, queryParams: { rev: null }, queryParamsHandling: 'merge' });
  }

  protected async pickInHistory(): Promise<void> {

    await this.router.navigateByUrl('/history');
  }

  protected copyHash(): void {

    this.copier.copy(this.rev(), 'the commit hash');
  }

  /** Voor het verwijderen: staat het open bestand (of de open map) erin, dan eerst naar de map erboven. */
  protected readonly leaveForDelete = async (target: MenuTarget): Promise<void> => {
    const here = this.path() === '' ? this.dir() : this.path();

    if (here === target.path || here.startsWith(`${target.path}/`)) {
      await this.editing.close();
      await this.goTo(parentDir(target.path));
    }
  };

  protected tour(): void {

    void showRepoTour(this.dialog);
  }

  /** Kiest een regel in de lijst. */
  protected select(item: TreeItem): void {

    this.selected.set(item.path);
  }

  /** Terug naar de vorige plek. */
  protected async back(): Promise<void> {

    await this.step(-1);
  }

  /** Vooruit, na Terug. */
  protected async forward(): Promise<void> {

    await this.step(1);
  }

  /** Omhoog: uit een bestand naar zijn map, uit een map naar de map erboven. */
  protected async up(): Promise<void> {

    if (this.canGoUp()) {
      await this.goTo(this.path() === '' ? parentDir(this.dir()) : this.shownDir());
    }
  }

  /** Sorteert op een kolom; nogmaals dezelfde kolom draait de volgorde om. */
  protected sortBy(key: SortKey): void {

    this.sort.update((sort) => toggledSort(sort, key));
  }

  /** Toetsen in de lijst: pijlen kiezen, Enter opent, Backspace gaat omhoog, Alt+links en Alt+rechts Terug en Vooruit. */
  protected async key(event: KeyboardEvent): Promise<void> {

    // Alleen toetsen uit de lijst: een knop in de boom die Enter krijgt, doet zijn eigen ding. Het bestand: listenInViewer.
    if (!(event.target as Element).closest('.list')) {

      return;
    }

    const entries = this.entries();
    const index = entries.findIndex((item) => item.path === this.selected());
    const chosen = (position: number): void => {

      if (entries.length > 0) {
        this.selected.set(entries[position].path);
      }
    };

    if (event.altKey && event.key === 'ArrowLeft') {
      event.preventDefault();
      await this.back();
    } else if (event.altKey && event.key === 'ArrowRight') {
      event.preventDefault();
      await this.forward();
    } else if (event.key === 'Backspace' || (event.altKey && event.key === 'ArrowUp')) {
      event.preventDefault();
      await this.up();
    } else if (event.key === 'ArrowDown') {
      event.preventDefault();
      chosen(Math.min(index + 1, entries.length - 1));
    } else if (event.key === 'ArrowUp') {
      event.preventDefault();
      chosen(Math.max(index - 1, 0));
    } else if (event.key === 'Home') {
      event.preventDefault();
      chosen(0);
    } else if (event.key === 'End') {
      event.preventDefault();
      chosen(entries.length - 1);
    } else if (event.key === 'Enter' && this.selectedItem() !== null) {
      event.preventDefault();
      await this.open(this.selectedItem() as TreeItem);
    }
  }

  /**
   * Terug, Vooruit, Omhoog en de sneltoetsen van de app vanuit het bestand. Monaco houdt toetsen die het zelf kent voor zich
   * (Backspace, en Ctrl+K als begin van een akkoord), dus de pagina pakt ze al op de weg erheen (capture). Wat geen
   * sneltoets van de app is, zoals de pijltjes en Ctrl+C, gaat door naar de editor.
   */
  private listenInViewer(): void {

    const host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
    const commands = inject(Commands);
    const onKeydown = (event: KeyboardEvent): void => {

      if (!(event.target as Element).closest('app-code-viewer')) {
        return;
      }

      const editing = this.editing.draft() !== null;

      if (editing && (event.ctrlKey || event.metaKey) && !event.altKey && event.key.toLowerCase() === 's') {
        event.preventDefault();
        event.stopPropagation();
        void this.editing.save();

        return;
      }

      if (event.ctrlKey || event.metaKey) {
        if (commands.handleKey(event)) {
          event.preventDefault();
          event.stopPropagation();
        }

        return;
      }

      // Bij bewerken zijn Backspace (typen) en Alt+omhoog (regel verplaatsen) van de editor.
      if (event.shiftKey || (editing && !(event.altKey && (event.key === 'ArrowLeft' || event.key === 'ArrowRight')))) {
        return;
      }

      let action: (() => Promise<void>) | null = null;

      if (event.altKey && event.key === 'ArrowLeft') {
        action = () => this.back();
      } else if (event.altKey && event.key === 'ArrowRight') {
        action = () => this.forward();
      } else if ((!event.altKey && event.key === 'Backspace') || (event.altKey && event.key === 'ArrowUp')) {
        action = () => this.up();
      }

      if (action !== null) {
        event.preventDefault();
        event.stopPropagation();
        void action();
      }
    };

    host.addEventListener('keydown', onKeydown, true);
    inject(DestroyRef).onDestroy(() => host.removeEventListener('keydown', onKeydown, true));
  }

  /** Stapt in het spoor en gaat er heen; de nieuwe plek staat er dan al in, dus `visit` voegt niets toe. */
  private async step(delta: number): Promise<void> {

    const target = this.trail.step(delta);

    if (target === null) {
      return;
    }

    await this.go({ dir: target.dir === '' ? null : target.dir, path: target.path === '' ? null : target.path });
  }

  /** Naar een map, of een bestand, in dezelfde commit. */
  protected async open(item: TreeItem): Promise<void> {

    if (item.kind === 'directory') {
      await this.go({ dir: item.path, path: null });
    } else if (item.kind === 'file' || item.kind === 'symlink') {
      await this.openFile(item.path);
    }
  }

  /** Een bestand in het midden, in dezelfde commit. */
  protected async openFile(path: string): Promise<void> {

    await this.go({ dir: null, path });
  }

  /** Naar een map in het pad boven in beeld; `''` is de root. */
  protected async goTo(dir: string): Promise<void> {

    await this.go({ dir: dir === '' ? null : dir, path: null });
  }

  private async go(params: { dir: string | null; path: string | null }): Promise<void> {

    await this.router.navigate([], { relativeTo: this.route, queryParams: params, queryParamsHandling: 'merge' });
  }

  private async load(root: string | undefined, rev: string, dir: string, path: string): Promise<void> {

    this.shown.clearError();

    if (root === undefined || rev === '') {
      this.shown.reset();

      return;
    }

    await this.shown.load(async () =>
      path === '' ? { listing: await this.backend.browseTree(root, rev, dir), file: null } : { listing: null, file: await this.backend.browseFile(root, rev, path) },
    );
  }

  private async loadInfo(root: string | undefined, rev: string): Promise<void> {

    const isCurrent = this.infoRequest.next();

    this.info.set(null);

    if (root === undefined || rev === '') {
      this.infoSettled.set(true);

      return;
    }

    this.infoSettled.set(false);

    try {
      const info = await this.backend.browseInfo(root, rev, '');

      if (isCurrent()) {
        this.info.set(info);
      }
    } catch {
      // Zonder de kop is de rest nog bruikbaar; de kop zegt dan alleen de hash.
    } finally {
      if (isCurrent()) {
        this.infoSettled.set(true);
      }
    }
  }
}

/** Wat de pagina toont: een map of een bestand, nooit allebei. */
interface Shown {
  listing: TreeListing | null;
  file: FileContent | null;
}

const NOTHING_SHOWN: Shown = { listing: null, file: null };
