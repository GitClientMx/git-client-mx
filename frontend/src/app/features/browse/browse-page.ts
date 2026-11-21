import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, effect, inject, signal, untracked } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute, Router } from '@angular/router';

import { EditorPreference } from '../../core/state/editor-preference';
import { FileNavigation } from '../../core/state/file-navigation';
import { RepositoryStore } from '../../core/state/repository-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, FileContent, TreeItem, TreeListing } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { formatSize, plural } from '../../shared/format';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { Token, highlight } from '../../shared/syntax/highlight';
import { Icon } from '../../shared/ui/icon';
import { Splitter } from '../../shared/ui/splitter';
import { showStory } from '../history/story-dialog';
import { BrowseTree } from './browse-tree';
import { Sort, SortKey, entryType, parentDir, sortEntries } from './entry-list';

/** Een deel van het pad boven in beeld: de naam en de map waar een klik heen gaat. */
interface Crumb {
  name: string;
  dir: string;
}

/** Een plek in de commit: een map, of een bestand (dan is `path` gevuld). */
interface Place {
  dir: string;
  path: string;
}

/**
 * De weergave Browse (ROADMAP 53), ingericht zoals Verkenner: de mappen en bestanden zoals ze op een commit stonden, zonder
 * uit te checken. Links de boom met mappen, boven Terug, Vooruit, Omhoog en het pad, rechts de inhoud van de map als lijst
 * met kolommen die je sorteert, onderaan een statusbalk. Een klik kiest, dubbelklikken of Enter opent. De URL bepaalt wat er
 * te zien is: `rev` (een volledige hash), `dir` (een map) of `path` (een bestand). Vanuit een bestand kun je naar de
 * geschiedenis ervan of naar Blame op deze commit.
 */
@Component({
  selector: 'app-browse-page',
  imports: [BrowseTree, ErrorBanner, Icon, Splitter],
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
  private readonly editor = inject(EditorPreference);
  private readonly dialog = inject(Dialog);
  protected readonly navigation = inject(FileNavigation);

  private readonly params = toSignal(this.route.queryParamMap);

  /** De commit uit de URL; zonder die is het de commit waar HEAD op staat, zodat de tab Browse files meteen iets toont. */
  protected readonly rev = computed(() => this.params()?.get('rev') ?? this.repositories.repository()?.head.commit ?? '');
  protected readonly dir = computed(() => this.params()?.get('dir') ?? '');
  protected readonly path = computed(() => this.params()?.get('path') ?? '');

  protected readonly listing = signal<TreeListing | null>(null);
  protected readonly file = signal<FileContent | null>(null);
  protected readonly loading = signal(false);
  protected readonly error = signal<AppError | null>(null);
  /** Een fout van Open in editor: de rest van de pagina blijft staan. */
  protected readonly openError = signal<AppError | null>(null);

  protected readonly describe = describeError;
  protected readonly formatSize = formatSize;
  protected readonly entryType = entryType;
  protected readonly plural = plural;
  protected readonly repositoryRoot = computed(() => this.repositories.repository()?.root ?? '');

  /** Hoe breed de boom links is, in pixels; te slepen aan de lijn ernaast. */
  protected readonly treeWidth = signal(240);
  protected readonly sort = signal<Sort>({ key: 'name', descending: false });
  /** Het pad van de regel die gekozen is in de lijst; leeg is niets. */
  protected readonly selected = signal('');

  /** De regels van de map, in de volgorde van de kolomkop waarop gesorteerd is. */
  protected readonly entries = computed(() => sortEntries(this.listing()?.entries ?? [], this.sort()));
  protected readonly selectedItem = computed(() => this.entries().find((item) => item.path === this.selected()) ?? null);

  /** Wat de statusbalk zegt: hoeveel regels, en bij een gekozen bestand ook hoe groot. */
  protected readonly status = computed(() => {
    const items = plural(this.entries().length, 'item');
    const chosen = this.selectedItem();

    if (chosen === null) {

      return items;
    }

    const size = chosen.kind === 'directory' || chosen.kind === 'submodule' ? '' : `, ${formatSize(chosen.size)}`;

    return `${items}   |   1 item selected${size}`;
  });

  /** Waar Terug en Vooruit heen gaan: de plekken die je bezocht in deze commit, en waar je nu bent. */
  private readonly trail = signal<{ places: Place[]; index: number }>({ places: [], index: -1 });
  private trailRev = '';
  protected readonly canGoBack = computed(() => this.trail().index > 0);
  protected readonly canGoForward = computed(() => this.trail().index < this.trail().places.length - 1);
  protected readonly canGoUp = computed(() => this.dir() !== '' || this.path() !== '');

  /** De kop: "abc1234", of een bestand erin. */
  protected readonly shortRev = computed(() => this.rev().slice(0, 7));

  /** De map van het bestand dat open is, of de map die open is: het pad boven in beeld loopt hier tot. */
  protected readonly shownDir = computed(() => {
    const path = this.path();

    return path === '' ? this.dir() : path.split('/').slice(0, -1).join('/');
  });

  protected readonly crumbs = computed<Crumb[]>(() => {
    const parts = (this.path() === '' ? this.dir() : this.path()).split('/').filter((part) => part !== '');

    return parts.map((name, index) => ({ name, dir: parts.slice(0, index + 1).join('/') }));
  });

  /**
   * De regels van het geopende bestand, in stukken met een soort voor de kleur (commentaar, tekst, getal, sleutelwoord); een
   * bestand dat de kleurder niet kent, komt per regel als één stuk. Een lege tekst is nul regels.
   */
  protected readonly lines = computed<Token[][]>(() => {
    const file = this.file();

    return file === null ? [] : highlight(file.text, file.path);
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
      const rev = this.rev();

      untracked(() => this.visit(place, rev));
    });

    // Een andere map of commit: er is niets meer gekozen.
    effect(() => {
      this.rev();
      this.dir();
      this.path();

      untracked(() => this.selected.set(''));
    });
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

    // Alleen toetsen uit de lijst of het bestand: een knop in de boom die Enter krijgt, doet zijn eigen ding.
    if (!(event.target as Element).closest('.list, .code')) {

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

  /** Zet een plek in het spoor, tenzij het de plek is waar het spoor al staat (na Terug of Vooruit); een andere commit begint opnieuw. */
  private visit(place: Place, rev: string): void {

    if (rev !== this.trailRev) {
      this.trailRev = rev;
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
      await this.go({ dir: null, path: item.path });
    }
  }

  /** Het bestand dat open is, zoals het in deze commit stond, in de editor uit de instellingen. */
  protected async openInEditor(): Promise<void> {

    const root = this.repositories.repository()?.root;
    const file = this.file();

    if (root === undefined || file === null) {

      return;
    }

    this.openError.set(null);

    try {
      await this.backend.openInEditor(root, file.hash, file.path, this.editor.command());
    } catch (error) {
      this.openError.set(toAppError(error));
    }
  }

  /** Het verhaal van het bestand dat open is: hoe het werd wat het is (ROADMAP 78), met de commit van deze weergave als einde. */
  protected tellStory(): void {

    const file = this.file();

    if (file !== null) {
      void showStory(this.dialog, { title: file.path, path: file.path, rev: file.hash, base: '' });
    }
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
    this.openError.set(null);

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

  /** Of de URL nog dezelfde is als toen het laden begon; anders is het antwoord te laat. */
  private matches(rev: string, dir: string, path: string): boolean {

    return rev === this.rev() && dir === this.dir() && path === this.path();
  }
}
