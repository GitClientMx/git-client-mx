import { Dialog } from '@angular/cdk/dialog';
import { CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, DestroyRef, ElementRef, afterNextRender, computed, effect, inject, linkedSignal, signal, untracked, viewChild } from '@angular/core';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';

import { BranchStore } from '../../core/state/branch-store';
import { FileNavigation } from '../../core/state/file-navigation';
import { OperationStore } from '../../core/state/operation-store';
import { repositoryQueryParams } from '../../core/state/repository-query-params';
import { RepositoryStore } from '../../core/state/repository-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { ChangeKind, CommitFile, CompareMode, Comparison, MergeOutlookKind, PatchSource } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { DiffMenuAction, DiffPanel } from '../../shared/diff/diff-panel';
import { DiffToolActions, diffSide } from '../../shared/diff/diff-tool-actions';
import { DiffLines } from '../../shared/diff/diff-rows';
import { DiffSources, lineHistoryActions } from '../../shared/diff/line-history';
import { StructureScope } from '../../shared/diff/structure';
import { fileBadge } from '../../shared/file-badge';
import { FileItem, Files } from '../../shared/files/files';
import { plural, shortHash } from '../../shared/format';
import { confirm } from '../../shared/ui/confirm-dialog';
import { Icon } from '../../shared/ui/icon';
import { PluralPipe } from '../../shared/ui/plural-pipe';
import { Splitter } from '../../shared/ui/splitter';
import { confirmMerge } from '../branches/merge-dialog';
import { CommitList } from '../history/commit-list';
import { PatchActions, diffPatch } from '../patches/patch-actions';
import { ReadOrderList, ReadSource } from '../review/read-order';
import { ReviewComments } from '../review/review-comments';
import { ReviewComposer } from '../review/review-composer';
import { openCompare } from './compare-link';
import { CompareSideKey, CompareStore } from './compare-store';
import { ChangedText } from '../../shared/ui/field-events';
import { readStored, writeStored } from '../../shared/storage';
import { ShortHashPipe } from '../../shared/ui/short-hash-pipe';
import { CopyText } from '../../shared/ui/copy-text';

const COMMITS_HEIGHT_KEY = 'compare-commits-height';
const COMMITS_OPEN_KEY = 'compare-commits-open';
const FILES_WIDTH_KEY = 'compare-files-width';
const FILES_VIEW_KEY = 'compare-files-view';

/** De gewijzigde bestanden als lijst, als mappenboom of in leesvolgorde. */
type FilesView = 'list' | 'tree' | 'order';

/** De weergave die de gebruiker de vorige keer koos; onbekend is de lijst. */
function storedView(value: string | null): FilesView {

  return value === 'tree' || value === 'order' ? value : 'list';
}

/** Een naam in de keuzelijst van From en To, met wat het is. */
interface RefOption {
  name: string;
  kind: 'branch' | 'remote branch' | 'tag';
}

/** De zin bovenaan: wat de vergelijking zegt, met daaronder de details en waar de twee splitsten. */
interface Summary {
  title: string;
  detail: string;
  /** De merge-base, als link naar Historie; `null` als er geen is of hij niets toevoegt. */
  splitAt: string | null;
  tone: 'plain' | 'muted' | 'warning' | 'danger';
}

/** De beslissing onderaan: wat er met To kan, gezien wat de vergelijking zegt. */
interface Decision {
  text: string;
  /** Merge To into From…: als From een lokale branch is en To er iets aan toevoegt. */
  merge: boolean;
  /** Delete To…: als To een lokale branch is die helemaal in From zit en niet uitgecheckt is. */
  remove: boolean;
}

/**
 * De weergave Compare (ROADMAP 28; canvas D8): wat er verschilt tussen twee revisies, From (A) en
 * To (B), elk een branch, remote branch, tag of commit.
 *
 * Bovenaan From ⇄ To met één zin over hoe ze zich verhouden, de keuze van de diff (**What it adds**:
 * sinds de merge-base, `A...B`, zoals een pull request; **Every difference**: de bestanden van B
 * tegenover die van A, `A..B`), Patch ▾ en Refresh. Links de commits die maar aan één kant zitten
 * (inklapbaar) en de gewijzigde bestanden (de gedeelde bestandenlijst, of de leesvolgorde); rechts
 * de diff. Onderaan wat je ermee kunt: mergen, of een branch weggooien die al helemaal in From zit.
 *
 * Alles staat in de URL (`a`, `b`, en `diff=direct`), zodat Terug weer precies hier uitkomt. Een
 * klik op een commit opent hem in Historie.
 */
@Component({
  selector: 'app-compare-page',
  imports: [CdkMenu, CdkMenuItem, CdkMenuTrigger, CommitList, DiffPanel, Files, Icon, PluralPipe, ReadOrderList, ReviewComposer, RouterLink, Splitter, ChangedText, ShortHashPipe],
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
  private readonly diffTool = inject(DiffToolActions);
  protected readonly copyText = inject(CopyText);
  protected readonly patches = inject(PatchActions);
  protected readonly reviews = inject(ReviewComments);
  private readonly worktrees = inject(WorktreeStore);
  private readonly operations = inject(OperationStore);
  private readonly dialog = inject(Dialog);
  private readonly repositories = inject(RepositoryStore);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);
  private readonly params = repositoryQueryParams();
  private readonly inputA = viewChild.required<ElementRef<HTMLInputElement>>('inputA');
  private readonly inputB = viewChild.required<ElementRef<HTMLInputElement>>('inputB');

  protected readonly a = computed(() => this.params().get('a')?.trim() ?? '');
  protected readonly b = computed(() => this.params().get('b')?.trim() ?? '');
  protected readonly mode = computed(() => (this.params().get('diff') === 'direct' ? CompareMode.CompareDirect : CompareMode.CompareMergeBase));
  /** Het bestand om eerst te tonen, zoals vanuit Outgoing; leeg is het eerste. */
  private readonly file = computed(() => this.params().get('file') ?? '');
  protected readonly modes = CompareMode;

  /** De diff die Compare toont (de oude kant tegenover B) als patch om te delen. */
  protected patchOf(comparison: { from: string; b: { hash: string } }): PatchSource {

    return diffPatch(comparison.from, comparison.b.hash);
  }

  /** Of er twee kanten gekozen zijn; anders vraagt de weergave erom. */
  protected readonly ready = computed(() => this.a() !== '' && this.b() !== '');

  protected readonly commitsHeight = signal(Number(readStored(COMMITS_HEIGHT_KEY)) || 220);
  /** Of de commits open staan; dicht krijgen de bestanden de hele hoogte. */
  protected readonly commitsOpen = signal(readStored(COMMITS_OPEN_KEY) !== 'false');
  protected readonly filesWidth = signal(Number(readStored(FILES_WIDTH_KEY)) || 340);
  protected readonly filesView = signal<FilesView>(storedView(readStored(FILES_VIEW_KEY)));

  /** De branches, remote branches en tags voor de keuzelijst van From en To. */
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

  /** De bestanden voor de gedeelde bestandenlijst. */
  protected readonly fileItems = computed<FileItem<CommitFile>[]>(() =>
    (this.comparison() === null ? [] : this.store.files()).map((file) => ({ path: file.path, origPath: file.origPath, badge: fileBadge(file.change, file.origPath), lines: file.lines, source: file })),
  );

  /**
   * De branch waarvan de leesvolgorde en de vinkjes bewaard worden: B als dat een lokale branch is, net als bij
   * het commentaar voor de agent. Anders is er geen weergave "Reading order".
   */
  protected readonly readBranch = computed(() => {
    const rev = this.comparison()?.b.rev;

    return rev !== undefined && this.isLocal(rev) ? rev : null;
  });

  /** De weergave van de bestanden die nu kan: zonder lokale branch geen leesvolgorde. */
  protected readonly shownView = computed<FilesView>(() =>
    this.filesView() === 'order' && (this.readBranch() === null || this.store.commit() !== null) ? 'list' : this.filesView(),
  );

  /** De bron van de leesvolgorde: dezelfde twee commits als de bestandenlijst. */
  protected readonly readSource = computed<ReadSource | null>(() => {
    const c = this.comparison();

    return c === null ? null : { kind: 'tree', from: c.from, to: c.b.hash };
  });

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
      return `There is no branch, tag or commit named "${error.detail}". Choose another one.`;
    }

    return describeError(error);
  });

  /** De zin bovenaan over hoe From en To zich verhouden. */
  protected readonly summary = computed<Summary>(() => {
    const comparison = this.comparison();
    const { a, b } = this.names();
    const message = this.errorMessage();

    if (!this.ready()) {
      return { title: 'Choose what to compare', detail: 'A branch, tag or commit on both sides.', splitAt: null, tone: 'muted' };
    }

    if (message !== null) {
      return { title: message, detail: '', splitAt: null, tone: 'danger' };
    }

    if (this.store.cancelled()) {
      return { title: 'Comparing was canceled', detail: 'Refresh to start again.', splitAt: null, tone: 'muted' };
    }

    if (comparison === null) {
      return { title: this.store.loading() ? 'Comparing…' : '', detail: '', splitAt: null, tone: 'muted' };
    }

    return describe(comparison, a, b);
  });

  /** Wat er onderaan te doen valt; `null` als er niets te beslissen is. */
  protected readonly decision = computed<Decision | null>(() => {
    const comparison = this.comparison();
    const { a, b } = this.names();

    if (comparison === null || this.store.loading() || comparison.a.hash === comparison.b.hash) {
      return null;
    }

    const toLocal = this.isLocal(comparison.b.rev) && comparison.b.rev !== comparison.a.rev;

    if (comparison.mergeBase === '') {
      return { text: `${a} and ${b} have no history in common`, merge: false, remove: false };
    }

    if (comparison.onlyB === 0) {
      return { text: `Nothing to merge: everything on ${b} is in ${a}`, merge: false, remove: toLocal && !this.isCurrent(comparison.b.rev) };
    }

    return { text: `${plural(comparison.onlyB, 'commit')} on ${b} ${comparison.onlyB === 1 ? "isn't" : "aren't"} in ${a} yet`, merge: this.isLocal(comparison.a.rev), remove: false };
  });

  protected readonly merging = signal(false);
  private asking = false;

  /** De structuurweergave kijkt naar dezelfde twee commits als de diff: from en B.hash van de vergelijking. */
  protected readonly structureScope = computed<StructureScope | null>(() => {
    const comparison = this.comparison();
    const commit = this.store.commit();

    if (commit !== null) {
      return { kind: 'commit', hash: commit.hash };
    }

    return comparison === null ? null : { kind: 'range', from: comparison.from, to: comparison.b.hash };
  });

  /** Waar de diff over gaat, zoals git hem schrijft: `A...B` sinds de merge-base, `A..B` direct; of de gekozen commit. */
  protected readonly diffLabel = computed(() => {
    const comparison = this.comparison();
    const commit = this.store.commit();
    const { a, b } = this.names();

    if (comparison === null) {
      return '';
    }

    if (commit !== null) {
      return shortHash(commit.hash);
    }

    return comparison.mode === CompareMode.CompareDirect ? `${a}..${b}` : `${a}...${b}`;
  });

  protected readonly canBlameFile = computed(() => {
    const file = this.store.selectedFile();

    return file !== null && file.change !== ChangeKind.ChangeDeleted;
  });

  /** De nieuwe kant van de diff: de gekozen commit, of B. */
  private readonly newRev = computed(() => this.store.commit()?.hash ?? this.comparison()?.b.hash ?? '');

  /** Onder ⋯ en in het contextmenu van de diff: historie van het bestand, en blame zoals het in B (of de commit) is. */
  protected readonly diffMenu = computed<DiffMenuAction[][]>(() => {
    const file = this.store.selectedFile();
    const comparison = this.comparison();
    const rev = this.newRev();
    const commit = this.store.commit();
    const oldRev = (commit === null ? comparison?.from : commit.parent) ?? '';

    if (file === null || comparison === null) {
      return [];
    }

    return [
      [
        { label: 'History', icon: 'history', run: () => void this.navigation.showHistory(file.path) },
        { label: 'Blame', icon: 'blame', disabled: !this.canBlameFile(), run: () => void this.navigation.showBlame(file.path, rev) },
      ],
      this.diffTool.action({ old: diffSide(oldRev, oldRev === '' ? '' : file.origPath || file.path), new: diffSide(rev, file.path) }),
    ];
  });

  /** "History of these lines": de oude kant staat in `from`, de nieuwe in B. */
  protected readonly diffLineMenu = computed(() => {
    const file = this.store.selectedFile();
    const comparison = this.comparison();

    if (file === null || comparison === null) {
      return null;
    }

    const commit = this.store.commit();
    const oldRev = commit === null ? comparison.from : commit.parent;
    const sources: DiffSources = {
      old: file.change === ChangeKind.ChangeAdded || oldRev === null ? null : { path: file.origPath || file.path, rev: oldRev },
      new: this.canBlameFile() ? { path: file.path, rev: this.newRev() } : null,
      fn: null,
    };

    sources.fn = sources.new ?? sources.old;

    const branch = this.commentBranch();
    const path = file.path;

    return (lines: DiffLines): DiffMenuAction[] => [
      ...lineHistoryActions(lines, sources, this.navigation),
      ...(branch === null ? [] : this.reviews.actions(branch, path, this.store.diff(), lines)),
    ];
  });

  /** Commentaar voor de agent kan als B een lokale branch is: dat is de branch van de agent. */
  protected readonly commentBranch = computed(() => {
    const rev = this.comparison()?.b.rev;

    return rev !== undefined && this.isLocal(rev) ? rev : null;
  });

  /** De + en de toets C in de diff: een commentaar in wording, in de composer onder de diff. */
  protected readonly diffComment = computed(() => {
    const branch = this.commentBranch();
    const path = this.store.selectedFile()?.path ?? null;
    const diff = this.store.diff();

    return branch === null || path === null ? null : (lines: DiffLines): void => this.reviews.start(branch, path, diff, lines);
  });

  /**
   * De worktree van een agent als To diens branch is, met eigen commits: dan is er een review-dossier met leesvolgorde,
   * commentaar en Send to agent, en wijst de onderbalk ernaar.
   */
  protected readonly reviewAgent = computed(() => {
    const rev = this.comparison()?.b.rev;

    return this.worktrees.worktrees().find((worktree) => !worktree.current && worktree.branch === rev && worktree.ahead > 0 && !worktree.contained) ?? null;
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

    // Ook na een wissel van repository: de store begint dan leeg, en de keuzelijsten horen bij de nieuwe.
    effect(() => {
      this.root();
      untracked(() => this.branches.activate());
    });

    // Weg uit Compare: een half geschreven commentaar hoort niet bij de volgende pagina.
    inject(DestroyRef).onDestroy(() => this.reviews.close());

    effect(() => writeStored(COMMITS_HEIGHT_KEY, String(this.commitsHeight())));
    effect(() => writeStored(COMMITS_OPEN_KEY, String(this.commitsOpen())));
    effect(() => writeStored(FILES_WIDTH_KEY, String(this.filesWidth())));
    effect(() => writeStored(FILES_VIEW_KEY, this.filesView()));

    // Een andere URL of repository: opnieuw vergelijken.
    effect(() => {
      const root = this.root();
      const file = this.file();
      const request = { a: this.a(), b: this.b(), mode: this.mode(), ...(file === '' ? {} : { file }) };

      if (root !== null && request.a !== '' && request.b !== '') {
        untracked(() => void this.store.load({ root, ...request }));
      }
    });

    // Een branch of tag die intussen verschoof (een fetch, een commit): de vergelijking vanzelf opnieuw.
    effect(() => {
      const tips = this.tips();

      // Zonder gekozen kanten staat er niets: de vorige vergelijking van de store blijft dan met rust.
      const ready = this.ready();

      this.store.comparison();

      if (ready) {
        untracked(() => this.store.refreshIfMoved((rev) => tips.get(rev) ?? null));
      }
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

  /** Een andere From of To, getypt of uit de lijst gekozen. */
  protected setSide(key: 'a' | 'b', raw: string): void {

    const value = raw.trim();

    if (value !== (key === 'a' ? this.a() : this.b())) {
      void this.navigate(key === 'a' ? value : this.a(), key === 'b' ? value : this.b(), this.mode());
    }
  }

  /** Wisselt From en To om: dan staat de andere richting bovenaan. */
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

  /**
   * Een klik op een commit toont hier alleen zijn bestanden en diff; nog een klik weer alles. De
   * pijltjes kiezen alleen, Enter toont de gekozen commit. Open in History staat in het menu.
   */
  protected onCommitClick(event: MouseEvent): void {

    const row = event.target instanceof Element ? event.target.closest<HTMLElement>('[data-hash]') : null;
    const hash = row?.dataset['hash'];

    if (hash !== undefined) {
      this.selectedCommit.set(hash);
      void this.store.showCommit(hash);
    }
  }

  protected openSelected(): void {

    const hash = this.selectedCommit();

    if (hash !== null) {
      void this.store.showCommit(hash);
    }
  }

  /** Een bestand in de lijst gekozen: zijn diff. */
  protected chooseFile(path: string): void {

    const file = this.store.files().find((f) => f.path === path);

    if (file !== undefined && file.path !== this.store.selectedFile()?.path) {
      this.store.selectFile(file);
    }
  }

  /**
   * Merge To into From…: de dialoog van Branches, met de vooruitblik uit de vergelijking (niets in
   * From wat To mist: een fast-forward). Pas na Merge naar From wisselen, als dat nog moet.
   */
  protected async merge(): Promise<void> {

    const comparison = this.comparison();

    if (comparison === null || this.asking || this.merging()) {
      return;
    }

    const into = comparison.a.rev;
    const from = comparison.b.rev;
    const outlook = comparison.onlyA === 0 ? { kind: MergeOutlookKind.MergeFastForward, files: [] } : null;

    this.asking = true;

    let choice: Awaited<ReturnType<typeof confirmMerge>>;

    try {
      choice = await confirmMerge(this.dialog, shortRev(from), into, outlook);
    } finally {
      this.asking = false;
    }

    if (choice === null) {
      return;
    }

    this.merging.set(true);

    try {
      if (this.isCurrent(into) || (await this.branches.switchTo(into))) {
        await this.operations.mergeAs(from, choice);
      }
    } finally {
      this.merging.set(false);
    }
  }

  /** Delete To…: alles erop zit al in From, dus er gaat niets verloren. */
  protected async deleteTo(): Promise<void> {

    const comparison = this.comparison();

    if (comparison === null) {
      return;
    }

    const name = comparison.b.rev;
    const branch = this.branches.local().find((b) => b.name === name);
    const remote = branch !== undefined && branch.upstream !== '' && !branch.upstreamGone ? ` ${branch.upstream} stays on the remote.` : '';
    const ok = await confirm(this.dialog, {
      title: `Delete ${name}?`,
      message: `Everything on ${name} is in ${comparison.a.rev}, so no commits are lost.${remote}`,
      confirm: 'Delete',
      danger: true,
    });

    // Geforceerd: git kijkt of de branch in de huidige branch zit, en dat hoeft From niet te zijn.
    if (ok && (await this.branches.delete(name, true)) === 'ok') {
      void this.navigate(comparison.a.rev, '', this.mode());
    }
  }

  private isLocal(name: string): boolean {

    return this.branches.local().some((b) => b.name === name);
  }

  private isCurrent(name: string): boolean {

    return this.branches.local().some((b) => b.name === name && b.current);
  }

  private navigate(a: string, b: string, mode: CompareMode): Promise<boolean> {

    return openCompare(this.router, a, b, mode === CompareMode.CompareDirect);
  }
}

/** De zin over een geladen vergelijking: wie wat heeft, en waar ze splitsten. */
function describe(comparison: Comparison, a: string, b: string): Summary {

  if (comparison.a.hash === comparison.b.hash) {
    return { title: `${a} and ${b} are the same commit`, detail: `Both point to ${shortHash(comparison.a.hash)}; there is nothing to compare.`, splitAt: null, tone: 'plain' };
  }

  if (comparison.mergeBase === '') {
    return { title: `${a} and ${b} share no history`, detail: 'There is no merge base, so the diff compares their files directly.', splitAt: null, tone: 'warning' };
  }

  const theirs = (count: number, who: string, other: string): string => `${who} has ${plural(count, 'commit')} ${other} doesn't`;

  if (comparison.onlyB === 0) {
    return { title: `${b} is already in ${a}`, detail: theirs(comparison.onlyA, a, b), splitAt: comparison.mergeBase, tone: 'plain' };
  }

  if (comparison.onlyA === 0) {
    return { title: `${b} is ${plural(comparison.onlyB, 'commit')} ahead of ${a}`, detail: 'A merge would fast-forward', splitAt: comparison.mergeBase, tone: 'plain' };
  }

  return { title: theirs(comparison.onlyB, b, a), detail: theirs(comparison.onlyA, a, b), splitAt: comparison.mergeBase, tone: 'plain' };
}

/** Een volledige hash wordt een korte; een naam blijft zoals hij is. */
function shortRev(rev: string): string {

  return /^[0-9a-f]{40}([0-9a-f]{24})?$/.test(rev) ? shortHash(rev) : rev;
}
