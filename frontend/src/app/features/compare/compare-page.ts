import { Listbox, Option } from '@angular/aria/listbox';
import { Clipboard } from '@angular/cdk/clipboard';
import { CdkContextMenuTrigger, CdkMenu, CdkMenuItem } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, ElementRef, afterNextRender, computed, effect, inject, linkedSignal, signal, untracked, viewChild } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { ActivatedRoute, Router } from '@angular/router';

import { BranchStore } from '../../core/state/branch-store';
import { FileNavigation } from '../../core/state/file-navigation';
import { RepositoryStore } from '../../core/state/repository-store';
import { ChangeKind, CommitFile, CompareMode } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { fileBadge } from '../../shared/file-badge';
import { splitPath } from '../../shared/paths';
import { DiffMenuAction, DiffPanel } from '../../shared/diff/diff-panel';
import { DiffLines } from '../../shared/diff/diff-rows';
import { DiffSources, lineHistoryActions } from '../../shared/diff/line-history';
import { Icon } from '../../shared/ui/icon';
import { PluralPipe } from '../../shared/ui/plural-pipe';
import { Splitter } from '../../shared/ui/splitter';
import { CommitList } from '../history/commit-list';
import { openCompare } from './compare-link';
import { CompareSideKey, CompareStore } from './compare-store';

const COMMITS_HEIGHT_KEY = 'compare-commits-height';
const FILES_WIDTH_KEY = 'compare-files-width';

/** Een naam in de keuzelijst van A en B, met wat het is. */
interface RefOption {
  name: string;
  kind: 'branch' | 'remote branch' | 'tag';
}

/**
 * De weergave Compare (ROADMAP 28): wat er verschilt tussen twee revisies A en B, elk een branch,
 * remote branch, tag of commit. Bovenaan A en B (met een lijst van branches en tags) en een knop om
 * ze om te wisselen; daaronder de commits die alleen in B zitten (A..B) of alleen in A (B..A), en
 * de gewijzigde bestanden met de diff van het gekozen bestand.
 *
 * De diff is standaard die sinds de merge-base (`A...B`), zoals een pull request op een forge: wat
 * B binnenbrengt. **Direct** toont de bestanden van B tegenover die van A (`A..B`). Hebben A en B
 * geen gemeenschappelijke geschiedenis, dan is er alleen de directe diff.
 *
 * Alles staat in de URL (`a`, `b`, en `diff=direct`), zodat Terug weer precies hier uitkomt. Een
 * klik op een commit opent hem in Historie.
 */
@Component({
  selector: 'app-compare-page',
  imports: [CdkContextMenuTrigger, CdkMenu, CdkMenuItem, CommitList, DiffPanel, Icon, Listbox, Option, PluralPipe, Splitter],
  providers: [CompareStore],
  templateUrl: './compare-page.html',
  styleUrl: './compare-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {
    '[style.--commits-height.px]': 'commitsHeight()',
    '[style.--files-width.px]': 'filesWidth()',
  },
})
export class ComparePage {

  protected readonly store = inject(CompareStore);
  protected readonly branches = inject(BranchStore);
  protected readonly navigation = inject(FileNavigation);
  protected readonly clipboard = inject(Clipboard);
  private readonly repositories = inject(RepositoryStore);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);

  private readonly params = toSignal(this.route.queryParamMap);
  private readonly inputA = viewChild.required<ElementRef<HTMLInputElement>>('inputA');
  private readonly inputB = viewChild.required<ElementRef<HTMLInputElement>>('inputB');

  protected readonly a = computed(() => this.params()?.get('a')?.trim() ?? '');
  protected readonly b = computed(() => this.params()?.get('b')?.trim() ?? '');
  protected readonly mode = computed(() => (this.params()?.get('diff') === 'direct' ? CompareMode.CompareDirect : CompareMode.CompareMergeBase));
  protected readonly modes = CompareMode;
  /** Of er twee kanten gekozen zijn; anders vraagt de weergave erom. */
  protected readonly ready = computed(() => this.a() !== '' && this.b() !== '');

  protected readonly commitsHeight = signal(Number(read(COMMITS_HEIGHT_KEY)) || 260);
  protected readonly filesWidth = signal(Number(read(FILES_WIDTH_KEY)) || 320);

  /** De branches, remote branches en tags voor de keuzelijst van A en B. */
  protected readonly refOptions = computed<RefOption[]>(() => [
    ...this.branches.local().map((b): RefOption => ({ name: b.name, kind: 'branch' })),
    ...this.branches.remote().map((b): RefOption => ({ name: b.name, kind: 'remote branch' })),
    ...this.branches.tags().map((t): RefOption => ({ name: t.name, kind: 'tag' })),
  ]);

  /**
   * De vergelijking die bij de URL hoort. Een nieuwe A of B maakt de vorige meteen leeg (zie
   * CompareStore.load); bij Refresh blijft de oude staan tot de nieuwe er is.
   */
  protected readonly comparison = computed(() => (this.ready() ? this.store.comparison() : null));
  /** A en B zoals de teksten ze noemen: een volledige hash (zoals vanuit Historie) als korte hash. */
  protected readonly names = computed(() => {
    const comparison = this.comparison();

    return { a: shortRev(comparison?.a.rev ?? this.a()), b: shortRev(comparison?.b.rev ?? this.b()) };
  });
  /** Welke richting de lijst toont: wat alleen in B zit, of alleen in A als B niets eigens heeft. */
  protected readonly side = linkedSignal<CompareSideKey>(() => {
    const comparison = this.store.comparison();

    return comparison !== null && comparison.onlyB === 0 && comparison.onlyA > 0 ? 'onlyA' : 'onlyB';
  });
  protected readonly commits = computed(() => (this.side() === 'onlyB' ? this.store.onlyB() : this.store.onlyA()));
  /** De commit met de focus in de lijst; een klik opent hem in Historie. */
  protected readonly selectedCommit = signal<string | null>(null);

  /** De melding bij een fout; een naam die niet bestaat, krijgt die naam erin. */
  protected readonly errorMessage = computed(() => {
    const error = this.store.error();

    if (error === null) {
      return null;
    }

    if (error.code === 'unknown_revision' && error.detail !== '') {
      return `There is no branch, tag or commit named "${error.detail}". Choose another one above.`;
    }

    return describeError(error);
  });

  /** Waar de diff over gaat, zoals git hem schrijft: `A...B` sinds de merge-base, `A..B` direct. */
  protected readonly diffLabel = computed(() => {
    const comparison = this.comparison();
    const { a, b } = this.names();

    if (comparison === null) {
      return '';
    }

    return comparison.mode === CompareMode.CompareDirect ? `${a}..${b}` : `${a}...${b}`;
  });

  protected readonly canBlameFile = computed(() => {
    const file = this.store.selectedFile();

    return file !== null && file.change !== ChangeKind.ChangeDeleted;
  });

  /** Het contextmenu van de diff: historie van het bestand, en blame zoals het in B is. */
  protected readonly diffMenu = computed<DiffMenuAction[][]>(() => {
    const file = this.store.selectedFile();
    const comparison = this.comparison();

    if (file === null || comparison === null) {
      return [];
    }

    return [
      [
        { label: 'History', icon: 'history', run: () => void this.navigation.showHistory(file.path) },
        { label: 'Blame', icon: 'blame', disabled: !this.canBlameFile(), run: () => void this.navigation.showBlame(file.path, comparison.b.hash) },
      ],
    ];
  });

  /** "History of these lines": de oude kant staat in `from`, de nieuwe in B. */
  protected readonly diffLineMenu = computed(() => {
    const file = this.store.selectedFile();
    const comparison = this.comparison();

    if (file === null || comparison === null) {
      return null;
    }

    const sources: DiffSources = {
      old: file.change === ChangeKind.ChangeAdded ? null : { path: file.origPath || file.path, rev: comparison.from },
      new: this.canBlameFile() ? { path: file.path, rev: comparison.b.hash } : null,
      fn: null,
    };

    sources.fn = sources.new ?? sources.old;

    return (lines: DiffLines): DiffMenuAction[] => lineHistoryActions(lines, sources, this.navigation);
  });

  protected readonly selectedFiles = computed(() => {
    const file = this.store.selectedFile();

    return file === null ? [] : [file.path];
  });

  private readonly root = computed(() => this.repositories.repository()?.root ?? null);

  /**
   * De commit waar elke branch, remote branch en tag nu op staat, volgens de lijst van Branches. Een naam
   * die twee keer voorkomt met een andere commit (een branch en een tag met dezelfde naam) staat er met
   * `null` in: dan is niet te zeggen welke git bedoelt, en volgt de vergelijking hem niet.
   */
  private readonly tips = computed(() => {
    const tips = new Map<string, string | null>();

    for (const ref of [...this.branches.local(), ...this.branches.remote(), ...this.branches.tags()]) {
      tips.set(ref.name, tips.has(ref.name) && tips.get(ref.name) !== ref.commit ? null : ref.commit);
    }

    return tips;
  });

  constructor() {

    this.branches.activate();

    effect(() => write(COMMITS_HEIGHT_KEY, String(this.commitsHeight())));
    effect(() => write(FILES_WIDTH_KEY, String(this.filesWidth())));

    // Een andere URL of repository: opnieuw vergelijken.
    effect(() => {
      const root = this.root();
      const request = { a: this.a(), b: this.b(), mode: this.mode() };

      if (root !== null && request.a !== '' && request.b !== '') {
        untracked(() => void this.store.load({ root, ...request }));
      }
    });

    // Een branch of tag die intussen verschoof (een fetch, een commit): de vergelijking vanzelf opnieuw.
    effect(() => {
      const tips = this.tips();

      this.store.comparison();

      untracked(() => this.store.refreshIfMoved((rev) => tips.get(rev) ?? null));
    });

    // Een kant die nog leeg is, krijgt de focus.
    afterNextRender(() => {
      if (this.a() === '') {
        this.inputA().nativeElement.focus();
      } else if (this.b() === '') {
        this.inputB().nativeElement.focus();
      }
    });
  }

  /** Een andere A of B, getypt of uit de lijst gekozen. */
  protected setSide(key: 'a' | 'b', event: Event): void {

    const value = (event.target as HTMLInputElement).value.trim();

    if (value !== (key === 'a' ? this.a() : this.b())) {
      void this.navigate(key === 'a' ? value : this.a(), key === 'b' ? value : this.b(), this.mode());
    }
  }

  /** Wisselt A en B om: dan staat de andere richting bovenaan. */
  protected swap(): void {

    void this.navigate(this.b(), this.a(), this.mode());
  }

  protected setMode(mode: CompareMode): void {

    void this.navigate(this.a(), this.b(), mode);
  }

  protected refresh(): void {

    const root = this.root();

    if (root !== null && this.ready()) {
      void this.store.load({ root, a: this.a(), b: this.b(), mode: this.mode() }, true);
    }
  }

  protected loadMore(): void {

    void this.store.loadMore(this.side());
  }

  /** Een klik op een commit opent hem in Historie; de pijltjes kiezen alleen. */
  protected onCommitClick(event: MouseEvent): void {

    const row = event.target instanceof Element ? event.target.closest<HTMLElement>('[data-hash]') : null;
    const hash = row?.dataset['hash'];

    if (hash !== undefined) {
      void this.navigation.showCommit(hash);
    }
  }

  protected openSelected(): void {

    const hash = this.selectedCommit();

    if (hash !== null) {
      void this.navigation.showCommit(hash);
    }
  }

  /** De bestandenlijst volgt de focus, zoals bij de details in Historie. */
  protected onFilesFocus(event: FocusEvent): void {

    const item = event.target instanceof Element ? event.target.closest<HTMLElement>('[data-path]') : null;
    const file = this.comparison()?.files.find((f) => f.path === item?.dataset['path']);

    if (file !== undefined && file.path !== this.store.selectedFile()?.path) {
      this.store.selectFile(file);
    }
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

  private navigate(a: string, b: string, mode: CompareMode): Promise<boolean> {

    return openCompare(this.router, a, b, mode === CompareMode.CompareDirect);
  }
}

/** Een volledige hash wordt een korte; een naam blijft zoals hij is. */
function shortRev(rev: string): string {

  return /^[0-9a-f]{40}([0-9a-f]{24})?$/.test(rev) ? rev.slice(0, 7) : rev;
}

function read(key: string): string | null {

  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}

function write(key: string, value: string): void {

  try {
    localStorage.setItem(key, value);
  } catch {
    // Zonder opslag geldt de keuze alleen deze sessie.
  }
}
