import { Dialog } from '@angular/cdk/dialog';
import { CdkContextMenuTrigger, CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, DestroyRef, ElementRef, computed, effect, inject, signal, untracked } from '@angular/core';
import { ActivatedRoute, Router } from '@angular/router';

import { ChangesStore } from '../../core/state/changes-store';
import { HotspotStore } from '../../core/state/hotspot-store';
import { Latest } from '../../core/state/latest';
import { sameValue } from '../../core/state/same-value';
import { repositoryQueryParams } from '../../core/state/repository-query-params';
import { RepositoryStore } from '../../core/state/repository-store';
import { Resource } from '../../core/state/resource';
import { TerminalStore } from '../../core/state/terminal-store';
import { ToastStore } from '../../core/state/toast-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, BackendEvent, BrowseInfo, FileContent, ImageContent, RiskLevel, TreeItem, TreeListing } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { CodeViewer } from '../../shared/code-viewer/code-viewer';
import { isImagePath } from '../../shared/diff/diff-preferences';
import { linkTarget } from '../../shared/markdown/markdown-document';
import { ImageLoader, MarkdownView } from '../../shared/markdown/markdown-view';
import { formatSize, plural, shortHash, timeAgo } from '../../shared/format';
import { confirm } from '../../shared/ui/confirm-dialog';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { Icon } from '../../shared/ui/icon';
import { Splitter } from '../../shared/ui/splitter';
import { CopyText } from '../../shared/ui/copy-text';
import { showRepoTour } from '../history/repo-tour-dialog';
import { BrowseDossier, DossierItem } from './browse-dossier';
import { BrowseImage, ImageDimensions } from './browse-image';
import { BrowseTree } from './browse-tree';
import { Sort, SortKey, entryType, parentDir, sortEntries } from './entry-list';
import { FileDraft, FileDrafts } from './file-drafts';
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

/** Waar het contextmenu over gaat: een regel van de lijst of de boom. `path` is leeg bij de root van de repository. */
interface MenuTarget {
  path: string;
  kind: string;
}

/** Een plek in de commit: een map, of een bestand (dan is `path` gevuld). */
interface Place {
  dir: string;
  path: string;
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
  imports: [BrowseDossier, BrowseImage, BrowseTree, CdkContextMenuTrigger, CdkMenu, CdkMenuItem, CdkMenuTrigger, CodeViewer, ErrorBanner, Icon, MarkdownView, Splitter, InputText],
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
  private readonly drafts = inject(FileDrafts);
  private readonly changes = inject(ChangesStore);
  private readonly toasts = inject(ToastStore);
  private readonly terminals = inject(TerminalStore);

  private readonly params = repositoryQueryParams();

  /** De commit uit de URL; zonder die is het de commit waar HEAD op staat, zodat de tab Browse files meteen iets toont. */
  protected readonly rev = computed(() => this.params().get('rev') ?? this.repositories.repository()?.head.commit ?? '');
  protected readonly dir = computed(() => this.params().get('dir') ?? '');
  protected readonly path = computed(() => this.params().get('path') ?? '');

  protected readonly listing = signal<TreeListing | null>(null);
  protected readonly file = signal<FileContent | null>(null);
  protected readonly loading = signal(false);
  protected readonly error = signal<AppError | null>(null);
  /** Waar de commit staat ten opzichte van HEAD, voor de kop. */
  protected readonly info = signal<BrowseInfo | null>(null);
  /** Of de kop van de commit er is, of niet te halen was: pas dan is bekend of een afbeelding uit de werkmap komt. */
  private readonly infoSettled = signal(false);
  private readonly infoRequest = new Latest();
  /** Tekst om de map op te filteren, op naam. */
  protected readonly filter = signal('');
  /** Tekst om in het open bestand te vinden. */
  protected readonly find = signal('');

  protected readonly describe = describeError;
  protected readonly formatSize = formatSize;
  protected readonly entryType = entryType;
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
  /**
   * Haalt een afbeelding uit het open Markdown-bestand, op dezelfde manier als een afbeelding die je opent: uit de werkmap op
   * de nieuwste commit, anders uit de commit. Van buiten de repository komt niets: de CSP laat dat ook niet toe, en een
   * README laadt zo geen pixels die je volgen.
   */
  protected readonly markdownImages = computed<ImageLoader | null>(() => {
    const file = this.file();

    if (file === null || !this.isMarkdown()) {
      return null;
    }

    const root = this.repositoryRoot();
    const latest = this.info()?.latest === true && file.hash === this.rev();

    return async (src) => {
      const target = linkTarget(src, file.path);

      if (target.kind !== 'repository' || target.directory || !isImagePath(target.path)) {
        return null;
      }

      const committed = (): Promise<ImageContent> => this.backend.browseImage(root, file.hash, target.path);
      const image = latest ? await this.backend.workingImage(root, target.path).catch(committed) : await committed();

      return image.dataUrl === '' ? null : image.dataUrl;
    };
  });
  /**
   * Waar de afbeelding van het open bestand vandaan komt, of `waiting` zolang de kop van de commit onderweg is. Een nieuw
   * object met dezelfde inhoud laadt niet opnieuw; zonder kop te laden haalde de afbeelding eerst die van de commit en meteen
   * daarna die uit de werkmap.
   */
  private readonly imageSource = computed(
    () => {
      const file = this.file();

      if (file === null || !isImagePath(file.path)) {
        return null;
      }

      if (!this.infoSettled()) {
        return 'waiting';
      }

      return { root: this.repositoryRoot(), key: imageKey(file), latest: this.info()?.latest === true && file.hash === this.rev() };
    },
    { equal: sameValue },
  );
  private readonly picture = new Resource<{ key: string; content: ImageContent } | null>(null, { clearOnError: true });
  /** De afbeelding van het open bestand; null zolang die er niet is. */
  protected readonly image = computed(() => {
    const file = this.file();
    const loaded = this.picture.value();

    return file !== null && loaded?.key === imageKey(file) ? loaded.content : null;
  });
  protected readonly imageError = this.picture.error;
  private readonly measurement = signal<{ key: string; size: ImageDimensions } | null>(null);
  protected readonly dimensions = computed(() => {
    const file = this.file();
    const measurement = this.measurement();

    return file !== null && this.image()?.dataUrl && measurement?.key === imageKey(file) ? measurement.size : null;
  });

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
      return { name: baseName(file.path), path: file.path, kind: 'file', size: this.image()?.size ?? file.size };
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

  /** De bewerking van het open bestand; alleen op de nieuwste commit, want opslaan gaat naar de werkmap. */
  protected readonly draft = computed<FileDraft | null>(() => {
    const path = this.file()?.path;

    return path === undefined || this.info()?.latest !== true ? null : this.drafts.get(this.repositoryRoot(), path);
  });
  protected readonly dirty = computed(() => {
    const draft = this.draft();

    return draft !== null && draft.text !== draft.saved;
  });
  /** Het pad om op schijf te volgen: een tekstbestand of afbeelding op de nieuwste commit; anders leeg. */
  private readonly watched = computed(() => {
    const file = this.file();

    return file !== null && (this.isImage() || this.textual()) && this.info()?.latest === true ? file.path : '';
  });
  /** Waarom een bestand op de nieuwste commit toch niet te bewerken is. */
  private readonly refusal = signal<{ path: string; why: string } | null>(null);
  protected readonly readOnlyReason = computed(() => {
    const refusal = this.refusal();

    return refusal !== null && refusal.path === this.file()?.path && this.info()?.latest === true ? refusal.why : '';
  });

  /** Hoeveel regels het open bestand heeft; null zonder tekst en bij een afbeelding. */
  protected readonly fileLines = computed(() => {
    const file = this.file();

    if (file === null || !this.textual() || this.isImage()) {
      return null;
    }

    // Het regeleinde achter de laatste regel begint geen nieuwe regel.
    return file.text === '' ? 0 : file.text.replace(/\n$/, '').split('\n').length;
  });

  /** De regels van het open bestand waarin de zoektekst staat. */
  protected readonly found = computed<ReadonlySet<number>>(() => {
    const needle = this.find().trim().toLowerCase();
    const text = this.draft()?.text ?? this.file()?.text ?? '';

    if (needle === '' || text === '') {
      return new Set();
    }

    const hits = new Set<number>();

    text.split('\n').forEach((line, index) => {
      if (line.toLowerCase().includes(needle)) {
        hits.add(index);
      }
    });

    return hits;
  });

  protected readonly matchCount = computed(() => (this.found().size === 1 ? '1 line' : `${this.found().size} lines`));

  /** De hotspots op pad, voor de chips in de lijst. */
  private readonly heatByPath = computed(() => new Map((this.hotspots.report()?.files ?? []).map((file) => [file.path, file])));

  /** Waar Terug en Vooruit heen gaan: de plekken die je bezocht in deze commit, en waar je nu bent. */
  private readonly trail = signal<{ places: Place[]; index: number }>({ places: [], index: -1 });
  /** Van welke repository en commit het spoor is. */
  private trailKey = '';
  protected readonly canGoBack = computed(() => this.trail().index > 0);
  protected readonly canGoForward = computed(() => this.trail().index < this.trail().places.length - 1);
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

      untracked(() => this.visit(place, key));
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

    // Op de nieuwste commit is het bestand meteen te bewerken. Een nieuwe status (focus, opslaan elders, Ongedaan maken) leest
    // het opnieuw van schijf, zolang er niets getypt is.
    effect(() => {
      const root = this.repositoryRoot();
      const file = this.file();
      const latest = this.info()?.latest === true;

      this.changes.refreshed();

      if (latest && file !== null && hasText(file)) {
        untracked(() => void this.openDraft(root, file.path));
      }
    });

    // Een afbeelding komt apart binnen: opnieuw bij een andere commit, en op de nieuwste commit bij een nieuwe status. Uit een
    // oudere commit verandert ze niet, dus daar telt de status niet.
    effect(() => {
      const source = this.imageSource();

      if (source === 'waiting') {
        return;
      }

      if (source?.latest === true) {
        this.changes.refreshed();
      }

      untracked(() => void this.loadImage());
    });

    // Terwijl het open staat, meldt de backend wat anderen eraan veranderen. Wie wegklikt, slaat meteen op.
    effect((onCleanup) => {
      const root = this.repositoryRoot();
      const path = this.watched();

      if (path === '') {
        return;
      }

      // Zonder watch blijft het bestand bijgewerkt worden bij een nieuwe status, zoals na focus.
      untracked(() => void this.backend.watchFile(root, path).catch((error: unknown) => console.warn('The file is not watched', error)));
      onCleanup(() => {
        void this.drafts.save(root, path);
        void this.backend.unwatchFile(root, path);
      });
    });

    const stopListening = this.backend.on(BackendEvent.BrowseFileChanged, ({ root, path }) => {
      if (root === this.repositoryRoot() && path === this.watched()) {
        void this.loadImage();

        if (this.textual()) {
          void this.openDraft(root, path);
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

  protected onMeasured(size: ImageDimensions): void {

    const file = this.file();

    if (file !== null) {
      this.measurement.set({ key: imageKey(file), size });
    }
  }

  /** Terug naar de afbeelding van een SVG: eerst opslaan, zodat die laat zien wat er getypt is. */
  protected async showImage(): Promise<void> {

    this.view.set('preview');
    await this.save();
    await this.loadImage();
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

  protected changed(text: string): void {

    const path = this.file()?.path;

    if (path !== undefined && this.draft() !== null) {
      this.drafts.edit(this.repositoryRoot(), path, text);
    }
  }

  /** Slaat meteen op, zonder op de pauze na het typen te wachten (Ctrl+S). */
  protected async save(): Promise<void> {

    const path = this.file()?.path;

    if (path !== undefined && this.draft() !== null) {
      await this.drafts.save(this.repositoryRoot(), path);
    }
  }

  /** Gooit de getypte tekst weg en toont wat er nu op schijf staat. */
  protected async reload(): Promise<void> {

    const root = this.repositoryRoot();
    const path = this.file()?.path;

    if (path !== undefined) {
      this.drafts.remove(root, path);
      await this.openDraft(root, path);
    }
  }

  /**
   * Haalt de afbeelding van het open bestand: op de nieuwste commit uit de werkmap, anders uit de commit. Staat ze niet
   * (meer) in de werkmap of volgt git haar niet, dan komt die van de commit.
   */
  private async loadImage(): Promise<void> {

    const file = this.file();

    if (file === null || !isImagePath(file.path)) {
      this.picture.reset();

      return;
    }

    const root = this.repositoryRoot();
    const latest = this.info()?.latest === true && file.hash === this.rev();
    const committed = (): Promise<ImageContent> => this.backend.browseImage(root, file.hash, file.path);

    await this.picture.load(async () => ({
      key: imageKey(file),
      content: latest ? await this.backend.workingImage(root, file.path).catch(committed) : await committed(),
    }));
  }

  /** Zet het bestand zoals het nu in de werkmap staat klaar om te bewerken; niet-opgeslagen tekst blijft staan. */
  private async openDraft(root: string, path: string): Promise<void> {

    const before = this.drafts.get(root, path)?.version;
    // Intussen getypt of opgeslagen: wat er dan gelezen is, is niet meer van nu.
    const overtaken = (): boolean => {
      const draft = this.drafts.get(root, path);

      return draft?.version !== before || (draft !== null && draft.text !== draft.saved);
    };

    if (overtaken()) {
      return;
    }

    let why: string;

    try {
      const content = await this.backend.workingFile(root, path);

      if (overtaken()) {
        return;
      }

      if (content.binary) {
        why = 'This file is not UTF-8 text, so it cannot be edited here.';
      } else if (content.tooLarge) {
        why = 'This file is too large to edit here.';
      } else {
        if (before !== content.version) {
          this.drafts.set(root, path, { text: content.text, saved: content.text, version: content.version, problem: null });
        }

        this.refusal.set(null);

        return;
      }
    } catch (error) {
      if (overtaken()) {
        return;
      }

      why = describeError(toAppError(error));
    }

    this.drafts.remove(root, path);
    this.refusal.set({ path, why });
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

  /** Of het menu een regel kan verwijderen: alleen op de nieuwste commit, want alleen die staat op schijf; de root niet. */
  protected canDelete(target: MenuTarget): boolean {

    return this.info()?.latest === true && target.path !== '';
  }

  /** Waarom Delete niet kan, voor de title van de uitgeschakelde regel. */
  protected deleteHint(target: MenuTarget): string {

    return target.path === '' ? 'The repository itself cannot be deleted here' : 'Only the latest commit is on disk: go back to the latest to delete';
  }

  /** Opent een gewone shell in de map van de regel, in het terminalpaneel van de app. */
  protected openTerminal(target: MenuTarget): void {

    void this.terminals.openShellAt(this.repositoryRoot(), target.path);
  }

  /** Opent een terminalvenster buiten de app in de map van de regel. */
  protected async openTerminalWindow(target: MenuTarget): Promise<void> {

    await this.attempt(() => this.backend.openTerminalWindow(this.repositoryRoot(), target.path));
  }

  protected async showInExplorer(target: MenuTarget): Promise<void> {

    await this.attempt(() => this.backend.showInExplorer(this.repositoryRoot(), target.path));
  }

  /**
   * Zet de regel in de prullenbak, na een vraag. Git ziet het daarna als verwijderd bij Changes. Staat het open bestand (of de
   * open map) erin, dan gaat de pagina eerst naar de map erboven: anders schrijft het opslaan van wat getypt is het bestand terug.
   */
  protected async deleteItem(target: MenuTarget): Promise<void> {

    if (!this.canDelete(target)) {
      return;
    }

    const name = baseName(target.path);
    const folder = target.kind === 'directory' || target.kind === 'submodule';
    const agreed = await confirm(this.dialog, {
      title: folder ? 'Delete folder' : 'Delete file',
      message: `Move ${name} to the trash?${folder ? ' Everything in it goes too.' : ''}
Git shows it as deleted under Changes, where you decide what to do with it.`,
      confirm: 'Delete',
      danger: true,
    });

    if (!agreed) {
      return;
    }

    const root = this.repositoryRoot();
    const here = this.path() === '' ? this.dir() : this.path();

    if (here === target.path || here.startsWith(`${target.path}/`)) {
      await this.save();

      if (this.path() !== '') {
        this.drafts.remove(root, this.path());
      }

      await this.goTo(parentDir(target.path));
    }

    const trashed = await this.attempt(() => this.backend.deleteWorkingPath(root, target.path));

    if (trashed) {
      this.toasts.success(`Moved ${name} to the trash. It shows as deleted in Changes.`);
      void this.changes.refresh();
    }
  }

  /** Voert een handeling uit; bij een fout komt er een melding en is het antwoord `false`. */
  private async attempt(action: () => Promise<void>): Promise<boolean> {

    try {
      await action();

      return true;
    } catch (error) {
      this.toasts.failure(error);

      return false;
    }
  }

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

  /** Sorteert op een kolom; nogmaals dezelfde kolom draait de volgorde om, zoals in Verkenner. */
  protected sortBy(key: SortKey): void {

    this.sort.update((sort) => ({ key, descending: sort.key === key && !sort.descending }));
  }

  /** Het pijltje achter de kolomkop waarop gesorteerd is. */
  protected sortMark(key: SortKey): string {

    const sort = this.sort();

    if (sort.key !== key) {

      return '';
    }

    return sort.descending ? '▼' : '▲';
  }

  /** `aria-sort` van een kolomkop. */
  protected ariaSort(key: SortKey): 'ascending' | 'descending' | 'none' {

    const sort = this.sort();

    if (sort.key !== key) {

      return 'none';
    }

    return sort.descending ? 'descending' : 'ascending';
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

      const editing = this.draft() !== null;

      if (editing && (event.ctrlKey || event.metaKey) && !event.altKey && event.key.toLowerCase() === 's') {
        event.preventDefault();
        event.stopPropagation();
        void this.save();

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

  /** Zet een plek in het spoor, tenzij het de plek is waar het spoor al staat (na Terug of Vooruit); een andere repository of commit begint opnieuw. */
  private visit(place: Place, key: string): void {

    if (key !== this.trailKey) {
      this.trailKey = key;
      this.trail.set({ places: [place], index: 0 });

      return;
    }

    this.trail.update(({ places, index }) => {
      const here = places[index];

      if (here !== undefined && here.dir === place.dir && here.path === place.path) {

        return { places, index };
      }

      const kept = places.slice(0, index + 1);

      return { places: [...kept, place], index: kept.length };
    });
  }

  /** Stapt in het spoor en gaat er heen; de nieuwe plek staat er dan al in, dus `visit` voegt niets toe. */
  private async step(delta: number): Promise<void> {

    const { places, index } = this.trail();
    const target = places[index + delta];

    if (target === undefined) {

      return;
    }

    this.trail.set({ places, index: index + delta });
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

    this.error.set(null);

    if (root === undefined || rev === '') {
      this.listing.set(null);
      this.file.set(null);

      return;
    }

    this.loading.set(true);

    try {
      if (path === '') {
        const listing = await this.backend.browseTree(root, rev, dir);

        if (this.matches(rev, dir, path)) {
          this.listing.set(listing);
          this.file.set(null);
        }
      } else {
        const file = await this.backend.browseFile(root, rev, path);

        if (this.matches(rev, dir, path)) {
          this.file.set(file);
          this.listing.set(null);
        }
      }
    } catch (error) {
      this.error.set(toAppError(error));
      this.listing.set(null);
      this.file.set(null);
    } finally {
      this.loading.set(false);
    }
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

  /** Of de URL nog dezelfde is als toen het laden begon; anders is het antwoord te laat. */
  private matches(rev: string, dir: string, path: string): boolean {

    return rev === this.rev() && dir === this.dir() && path === this.path();
  }
}

/** Een binair of te groot bestand heeft geen tekst; van de afbeeldingen is alleen een SVG tekst. */
function hasText(file: FileContent): boolean {

  return !file.binary && !file.tooLarge && (!isImagePath(file.path) || file.path.toLowerCase().endsWith('.svg'));
}

/** Of een pad een Markdown-bestand is, dat gerenderd te zien is. */
function isMarkdownPath(path: string): boolean {

  return /\.(md|markdown|mdown|mkd)$/i.test(path);
}

function imageKey(file: FileContent): string {

  return `${file.hash}\n${file.path}`;
}
