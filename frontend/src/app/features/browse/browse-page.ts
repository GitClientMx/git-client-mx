import { ChangeDetectionStrategy, Component, computed, effect, inject, signal, untracked } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute, Router } from '@angular/router';

import { EditorPreference } from '../../core/state/editor-preference';
import { FileNavigation } from '../../core/state/file-navigation';
import { RepositoryStore } from '../../core/state/repository-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, FileContent, TreeItem, TreeListing } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { formatSize } from '../../shared/format';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { Token, highlight } from '../../shared/syntax/highlight';
import { Icon } from '../../shared/ui/icon';

/** Een deel van het pad boven in beeld: de naam en de map waar een klik heen gaat. */
interface Crumb {
  name: string;
  dir: string;
}

/**
 * De weergave Browse (ROADMAP 53): de mappen en bestanden zoals ze op een commit stonden, zonder uit te checken. De URL
 * bepaalt wat er te zien is: `rev` (een volledige hash), `dir` (een map) of `path` (een bestand). Vanuit een bestand
 * kun je naar de geschiedenis ervan of naar Blame op deze commit.
 */
@Component({
  selector: 'app-browse-page',
  imports: [ErrorBanner, Icon],
  templateUrl: './browse-page.html',
  styleUrl: './browse-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class BrowsePage {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly editor = inject(EditorPreference);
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
