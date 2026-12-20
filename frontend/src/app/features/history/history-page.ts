import { Dialog } from '@angular/cdk/dialog';
import { CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, DestroyRef, ElementRef, afterNextRender, computed, effect, inject, signal, viewChild } from '@angular/core';
import { Router } from '@angular/router';

import { BisectStore } from '../../core/state/bisect-store';
import { IntegrateActions } from '../branches/integrate-actions';
import { BranchStore } from '../../core/state/branch-store';
import { ChangesStore } from '../../core/state/changes-store';
import { CiStore } from '../../core/state/ci-store';
import { SignatureStore } from '../../core/state/signature-store';
import { openAgentShare } from './agent-share-dialog';
import { askHistory } from './ask-dialog';
import { FileNavigation } from '../../core/state/file-navigation';
import { HistoryStore } from '../../core/state/history-store';
import { PreviewStore } from '../../core/state/preview-store';
import { describePreview } from './preview-text';
import { OperationOutcome, OperationStore } from '../../core/state/operation-store';
import { BisectVerdict, ChangeKind, HistoryQuery, PreviewKind, RefKind } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { DiffMenuAction, DiffPanel } from '../../shared/diff/diff-panel';
import { DiffToolActions, diffSide } from '../../shared/diff/diff-tool-actions';
import { DiffLines } from '../../shared/diff/diff-rows';
import { DiffSources, lineHistoryActions } from '../../shared/diff/line-history';
import { StructureScope } from '../../shared/diff/structure';
import { confirm } from '../../shared/ui/confirm-dialog';
import { Icon } from '../../shared/ui/icon';
import { prompt } from '../../shared/ui/prompt-dialog';
import { Splitter } from '../../shared/ui/splitter';
import { AskClaude } from '../assistant/ask-claude';
import { askBisectStart } from '../bisect/bisect-start';
import { PatchActions, commitPatch } from '../patches/patch-actions';
import { olderFirst, openCompare } from '../compare/compare-link';
import { FailedPickActions } from '../operation/failed-pick-actions';
import { StashRetry } from '../stash/stash-retry';
import { CommitDetailsView } from './commit-details';
import { GraphDropMenu } from './graph-drop-menu';
import { GraphDropActions } from './graph-drop-actions';
import { DropAction, GraphDrop } from './graph-drop';
import { CommitList } from './commit-list';
import { HotspotsTab } from './hotspots-tab';
import { confirmMergeDossier } from '../worktrees/merge-dossier-dialog';
import { AgentLanePreferences } from './agent-lane-preferences';
import { AgentLaneStore } from './agent-lane-store';
import { AgentLaneToggles } from './agent-lane-toggles';
import { GraphViewStore, branchRef } from './graph-view-store';
import { askBackport, backportRange } from './backport-dialog';
import { showRepoTour } from './repo-tour-dialog';
import { askCreateTag } from './create-tag-dialog';
import { MergeParentContext, askMergeParent } from './merge-parent-dialog';
import { askReset } from './reset-dialog';
import { ShallowNotice } from './shallow-notice';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { CopyText } from '../../shared/ui/copy-text';
import { InputText } from '../../shared/ui/field-events';
import { Dismiss } from '../../shared/ui/dismiss';
import { readStored, writeStored } from '../../shared/storage';
import { shortHash, formatSeconds, plural } from '../../shared/format';
import { ShortHashPipe } from '../../shared/ui/short-hash-pipe';
import { AssistantStore } from '../../core/state/assistant-store';

const LIST_HEIGHT_KEY = 'history-list-height';
const DETAILS_WIDTH_KEY = 'history-details-width';

const MIN_LIST_HEIGHT = 120;
/** Zoveel houden de details altijd, onderaan in beeld, hoe ver de lijst ook omlaag gaat. */
const MIN_DETAILS_HEIGHT = 240;
/** De rij van de splitter in history-page.scss. */
const SPLITTER_HEIGHT = 4;
/** Het maximum zolang er niets gemeten is, zoals in een test zonder layout. */
const UNMEASURED_MAX = 900;

/** Zo lang na de laatste toetsaanslag wordt er pas gezocht. */
const SEARCH_DELAY = 300;

/** De weergaven van Historie: de commits, of de hotspots (zie hotspots-tab.ts). */
type HistoryView = 'commits' | 'hotspots';

const VIEWS: readonly { id: HistoryView; label: string; title: string }[] = [
  { id: 'commits', label: 'Commits', title: 'The commit history' },
  { id: 'hotspots', label: 'Hotspots', title: 'Files that changed often, by many people or in many fixes' },
];

type SearchField = keyof Pick<HistoryQuery, 'text' | 'author' | 'path' | 'content'>;

/** Een filter met een chip onder de balk. */
type FilterKey = 'author' | 'path' | 'content' | 'agents' | 'chain';

interface FilterChip {
  key: FilterKey;
  label: string;
  value: string;
  mono: boolean;
}

/** Een commit waar het menu over gaat: uit de lijst of de details. */
interface MenuCommit {
  hash: string;
  parents: string[];
  subject: string;
}

/**
 * De weergave Historie: boven de commits met graph, onder de gekozen commit met zijn bestanden en
 * de diff van het gekozen bestand. Op een commit (rechtsklik, of Acties bij de details): een
 * branch of tag maken, cherry-pick, revert, checkout, reset, een interactieve rebase en een bisect.
 * Met Ctrl+klik op een tweede commit vergelijkt het menu de twee (Compare).
 */
@Component({
  selector: 'app-history-page',
  imports: [
    Dismiss,
    AgentLaneToggles,
    GraphDropMenu,
    ErrorBanner,
    ShallowNotice,
    HotspotsTab,
    CdkMenu,
    CdkMenuItem,
    CdkMenuTrigger,
    CommitList,
    CommitDetailsView,
    DiffPanel,
    Icon,
    Splitter,
    AskClaude,
    StashRetry,
    FailedPickActions,
    InputText,
    ShortHashPipe,
  ],
  templateUrl: './history-page.html',
  styleUrl: './history-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {
    '[style.--list-height.px]': 'shownListHeight()',
    '[style.--details-min-height.px]': 'minDetailsHeight',
    '[style.--details-width.px]': 'detailsWidth()',
  },
})
export class HistoryPage {

  /** Wie het zware werk doet, voor de naam op knoppen en in uitleg. */
  protected readonly ai = inject(AssistantStore);
  protected readonly store = inject(HistoryStore);
  protected readonly ci = inject(CiStore);
  protected readonly signatures = inject(SignatureStore);
  protected readonly branches = inject(BranchStore);
  protected readonly operations = inject(OperationStore);
  protected readonly bisect = inject(BisectStore);
  protected readonly agentLanes = inject(AgentLaneStore);
  protected readonly graphView = inject(GraphViewStore);
  private readonly lanePreferences = inject(AgentLanePreferences);
  protected readonly verdicts = BisectVerdict;
  private readonly changes = inject(ChangesStore);
  private readonly dialog = inject(Dialog);
  private readonly router = inject(Router);
  private readonly copier = inject(CopyText);
  protected readonly navigation = inject(FileNavigation);
  private readonly diffTool = inject(DiffToolActions);
  private readonly dropActions = inject(GraphDropActions);
  private readonly integrate = inject(IntegrateActions);
  protected readonly preview = inject(PreviewStore);
  protected readonly describePreview = describePreview;
  /** De voorvertoning die bij het aanwijzen van een menuregel hoort. */
  private hovered: number | null = null;

  /** De hoogte van de lijst die de gebruiker koos; past die niet, dan geldt shownListHeight. */
  protected readonly listHeight = signal(Number(readStored(LIST_HEIGHT_KEY)) || 360);
  protected readonly detailsWidth = signal(Number(readStored(DETAILS_WIDTH_KEY)) || 380);
  protected readonly minListHeight = MIN_LIST_HEIGHT;
  protected readonly minDetailsHeight = MIN_DETAILS_HEIGHT;

  private readonly destroyRef = inject(DestroyRef);
  private readonly list = viewChild.required<ElementRef<HTMLElement>>('list');
  private readonly details = viewChild.required<ElementRef<HTMLElement>>('details');
  /** De hoogte van lijst, splitter en details samen; 0 zolang er niets gemeten is. */
  private readonly available = signal(0);
  /** Hoe hoog de lijst mag worden: de details houden er altijd MIN_DETAILS_HEIGHT onder. */
  protected readonly maxListHeight = computed(() => {
    const available = this.available();

    return available > 0 ? Math.max(MIN_LIST_HEIGHT, available - SPLITTER_HEIGHT - MIN_DETAILS_HEIGHT) : UNMEASURED_MAX;
  });
  /**
   * De lijst zoals hij past. De splitter rekent hiermee, zodat terugslepen meteen werkt, ook als
   * de gekozen hoogte niet meer past; die blijft bewaard voor als het venster weer groter wordt.
   */
  protected readonly shownListHeight = computed(() => Math.min(this.listHeight(), this.maxListHeight()));

  /** Het aantal geladen commits; met meer op de server een plus, en dan is het altijd meervoud. */
  protected readonly countText = computed(() => {

    const count = this.store.entries().length;

    return this.store.hasMore() ? `${count}+ commits` : plural(count, 'commit');
  });

  protected readonly errorMessage = errorText(this.store.error);
  protected readonly detailsErrorMessage = errorText(this.store.detailsError);
  /** De structuurweergave hoort bij de gekozen commit, ten opzichte van zijn eerste ouder zoals de diff. */
  protected readonly structureScope = computed<StructureScope | null>(() => {
    const hash = this.store.selected();

    return hash === null ? null : { kind: 'commit', hash };
  });

  protected readonly diffLabel = computed(() => shortHash(this.store.selected() ?? ''));
  /** Voor het commit-menu: in een event-binding mag geen pipe. */
  protected readonly short = shortHash;

  /** Blame op deze commit kan niet voor een bestand dat de commit verwijderde. */
  protected readonly canBlameFile = computed(() => {
    const file = this.store.selectedFile();

    return file !== null && file.change !== ChangeKind.ChangeDeleted;
  });

  /** Het contextmenu van de diff: historie en blame van het gekozen bestand. */
  protected readonly diffMenu = computed<DiffMenuAction[][]>(() => {
    const file = this.store.selectedFile();
    const hash = this.store.selected() ?? '';
    const parent = this.store.details()?.parents[0] ?? '';

    if (file === null) {
      return [];
    }

    return [
      [
        { label: 'History', icon: 'history', run: () => void this.navigation.showHistory(file.path) },
        { label: 'Blame', icon: 'blame', disabled: !this.canBlameFile(), run: () => void this.navigation.showBlame(file.path, hash) },
      ],
      this.diffTool.action({ old: diffSide(parent, parent === '' ? '' : file.origPath || file.path), new: diffSide(hash, file.path) }),
    ];
  });

  /**
   * "History of these lines" in de diff: de nieuwe kant staat in deze commit, de oude kant in de
   * eerste ouder (de diff is ten opzichte daarvan), onder het oude pad bij een hernoeming.
   */
  protected readonly diffLineMenu = computed(() => {
    const file = this.store.selectedFile();
    const hash = this.store.selected() ?? '';
    const parent = this.store.details()?.parents[0] ?? '';

    if (file === null || hash === '') {
      return null;
    }

    const sources: DiffSources = {
      old: parent === '' ? null : { path: file.origPath || file.path, rev: parent },
      new: this.canBlameFile() ? { path: file.path, rev: hash } : null,
      fn: null,
    };

    sources.fn = sources.new ?? sources.old;

    return (lines: DiffLines): DiffMenuAction[] => lineHistoryActions(lines, sources, this.navigation);
  });

  /** De branch waarop is rechtsgeklikt: dan toont het menu die branch in plaats van de commit; anders `null`. */
  protected readonly menuRef = signal<{ name: string; kind: RefKind; current: boolean } | null>(null);
  /** Wat het menu van een branch met die branch doet. */
  protected readonly menuRefState = computed(() => {
    const ref = this.menuRef();
    const full = ref === null ? null : branchRef(ref.name, ref.kind);

    return ref === null || full === null ? null : { ...ref, full, pinned: this.graphView.isPinned(full) };
  });

  /** Een sleep die op een branch is losgelaten, in afwachting van een keuze in het menu; `null`: geen menu. */
  protected readonly dropped = signal<GraphDrop | null>(null);

  /** De gekozen commit, voor het menu. */
  protected readonly menuCommit = computed<MenuCommit | null>(() => {
    const hash = this.store.selected();

    return this.store.entries().find((entry) => entry.hash === hash) ?? this.store.details() ?? null;
  });
  /** Een tweede commit, met Ctrl+klik gekozen naast de gekozen commit; om ze te vergelijken. */
  protected readonly second = signal<string | null>(null);
  /** De twee gekozen commits als A en B voor Compare: de oudste is A. */
  protected readonly comparePair = computed(() => {
    const selected = this.store.selected();
    const second = this.second();

    return selected === null || second === null || selected === second ? null : olderFirst(this.store.entries().map((e) => e.hash), selected, second);
  });
  /** Met twee gekozen commits: alle commits ertussen voor een backport (de oudste eerst, zonder merges); anders `null`. */
  protected readonly backportSelection = computed(() => {
    const pair = this.comparePair();

    return pair === null ? null : backportRange(this.store.entries(), pair.a, pair.b);
  });
  protected readonly head = computed(() => this.changes.status()?.head ?? null);
  /** De branch die een actie verandert: de huidige, of HEAD als die los staat. */
  protected readonly branchLabel = computed(() => this.head()?.branch || 'HEAD');
  protected readonly actionsBusy = computed(() => this.branches.busy() || this.operations.busy() || this.operations.operation() !== null);
  /** Tijdens een bisect kan elke commit een oordeel krijgen, behalve terwijl het testcommando loopt. */
  protected readonly bisectBusy = computed(() => this.bisect.busy() || this.bisect.running());
  /** De fout van de laatste actie uit het menu. */
  protected readonly actionError = computed(() => this.branches.actionError() ?? this.operations.error() ?? this.bisect.error());
  protected readonly actionErrorMessage = errorText(this.actionError);

  /** Wat het zoekveld voor de wijzigingen doet, als tooltip: tekst (-S) of regex (-G). */
  protected readonly contentTitle = computed(() =>
    this.store.query().contentRegex
      ? 'Commits that added or removed lines matching this regular expression (git log -G). Not case-sensitive.'
      : 'Commits where this text was added or removed (git log -S). Not case-sensitive.',
  );

  /** Nu, elke seconde bijgewerkt zolang er in de wijzigingen gezocht wordt. */
  private readonly now = signal(Date.now());
  /** Hoe lang het zoeken al duurt, zoals "8 s" of "2 min 5 s". */
  protected readonly elapsed = computed(() => {
    const since = this.store.loadingSince();

    return since === null ? '' : formatSeconds(Math.max(0, Math.floor((this.now() - since) / 1000)));
  });

  /** Hoe ver het zoeken is, zoals "1,500 of 20,000 commits checked"; leeg zolang dat niet bekend is. */
  protected readonly progress = computed(() => {
    const progress = this.store.progress();

    return progress === null ? '' : `${progress.checked.toLocaleString('en-US')} of ${progress.total.toLocaleString('en-US')} commits checked`;
  });

  private readonly timers = new Map<SearchField, ReturnType<typeof setTimeout>>();

  protected readonly views = VIEWS;

  /** Of het paneel Filters open staat. */
  protected readonly filtersOpen = signal(false);

  /** Wat er onder Filters aan staat, als chips onder de balk. */
  protected readonly chips = computed<FilterChip[]>(() => {
    const query = this.store.query();
    const chips: FilterChip[] = [];

    if (query.author) {
      chips.push({ key: 'author', label: 'Author', value: query.author, mono: false });
    }

    if (query.path) {
      chips.push({ key: 'path', label: 'In', value: query.path, mono: true });
    }

    if (query.content) {
      chips.push({ key: 'content', label: query.contentRegex ? 'Changed, regex' : 'Changed', value: query.content, mono: true });
    }

    if (this.agentLanes.available() && this.lanePreferences.only()) {
      chips.push({ key: 'agents', label: 'Only', value: 'agents', mono: false });
    }

    const chain = this.agentLanes.chain();

    if (chain !== null) {
      chips.push({ key: 'chain', label: 'Chain', value: chain.root, mono: false });
    }

    return chips;
  });

  protected readonly filterCount = computed(() => this.chips().length);
  protected readonly view = signal<HistoryView>('commits');

  /** De commits van een bestand uit de hotspots: terug naar de lijst, gefilterd op dat pad. */
  protected showFileHistory(path: string): void {

    this.view.set('commits');
    void this.navigation.showHistory(path);
  }

  constructor() {

    this.store.activate();
    this.preview.watch();

    effect(() => writeStored(LIST_HEIGHT_KEY, String(this.listHeight())));
    effect(() => writeStored(DETAILS_WIDTH_KEY, String(this.detailsWidth())));

    // De klok loopt alleen tijdens het zoeken.
    effect((onCleanup) => {
      if (this.store.searching()) {
        this.now.set(Date.now());

        const timer = setInterval(() => this.now.set(Date.now()), 1000);

        onCleanup(() => clearInterval(timer));
      }
    });

    this.destroyRef.onDestroy(() => this.timers.forEach((timer) => clearTimeout(timer)));
    afterNextRender(() => this.observeHeight());
  }

  /**
   * Meet de ruimte voor lijst en details, en opnieuw als die verandert: een ander venster, of een
   * foutmelding erboven. Het grid verdeelt precies die ruimte, dus de som van beide is wat er is.
   */
  private observeHeight(): void {

    // Niet in elke omgeving (jsdom); daar blijft het maximum vast.
    if (typeof ResizeObserver === 'undefined') {
      return;
    }

    const list = this.list().nativeElement;
    const details = this.details().nativeElement;
    const observer = new ResizeObserver(() => this.available.set(list.offsetHeight + SPLITTER_HEIGHT + details.offsetHeight));

    observer.observe(list);
    observer.observe(details);
    this.destroyRef.onDestroy(() => observer.disconnect());
  }

  /** Kiest een regel van het menu na het loslaten: het menu sluit en de actie loopt via de bestaande bevestiging. */
  protected chooseDrop(drop: GraphDrop, action: DropAction): void {

    this.closeDrop();
    void this.dropActions.run(drop, action);
  }

  protected closeDrop(): void {

    this.endHover();
    this.dropped.set(null);
  }

  /** Aanwijzen van Cherry-pick in het menu van een commit: er is geen vraag vooraf, dus hier komt de voorvertoning. */
  protected hoverPick(commit: MenuCommit): void {

    if (!this.isMerge(commit) && !this.isHead(commit) && !this.actionsBusy()) {
      this.hover(`Cherry-pick ${shortHash(commit.hash)} onto ${this.branchLabel()}`, PreviewKind.PreviewCherryPick, commit.hash);
    }
  }

  /**
   * Aanwijzen van een keuze in het menu na een sleep. Alleen als de branch die verandert al uitgecheckt is: de
   * voorvertoning gaat uit van HEAD.
   */
  protected hoverDrop(drop: GraphDrop, action: DropAction | null): void {

    const { source, target } = drop;

    this.endHover();

    if (action === 'cherry-pick' && source.kind === 'commit' && target.current && !source.merge) {
      this.hover(`Cherry-pick ${shortHash(source.hash)} onto ${target.name}`, PreviewKind.PreviewCherryPick, source.hash);
    } else if (action === 'merge' && source.kind === 'branch' && target.current) {
      this.hover(`Merge ${source.name} into ${target.name}`, PreviewKind.PreviewMerge, source.name);
    } else if (action === 'rebase' && source.kind === 'branch' && source.current) {
      this.hover(`Rebase ${source.name} onto ${target.name}`, PreviewKind.PreviewRebase, target.name);
    }
  }

  protected endHover(): void {

    if (this.hovered !== null) {
      this.preview.clear(this.hovered);
      this.hovered = null;
    }
  }

  private hover(title: string, kind: PreviewKind, ref: string): void {

    this.endHover();
    this.hovered = this.preview.show(title, { kind, ref }, false);
  }

  /** Hide, Show only this en Pin to the left uit het menu van een branch. */
  protected hideBranch(full: string): void {

    this.graphView.hide(full);
  }

  protected showOnlyBranch(full: string): void {

    this.graphView.showOnly(full);
  }

  protected pinBranch(full: string): void {

    this.graphView.togglePin(full);
  }

  /** Alleen de huidige branch, of alle branches, remotes en tags. */
  protected setAll(all: boolean): void {

    if (all !== this.store.query().all) {
      this.store.setQuery({ all });
    }
  }

  /** Haalt één filter weg, vanaf zijn chip. */
  protected clearFilter(key: FilterKey): void {

    if (key === 'agents') {
      this.lanePreferences.toggleOnly();
    } else if (key === 'chain') {
      this.lanePreferences.setChain('');
    } else {
      clearTimeout(this.timers.get(key));
      this.store.setQuery({ [key]: '' });
    }
  }

  /** Clear all: alle filters weg; het zoekveld voor berichten blijft. */
  protected clearFilters(): void {

    // Ook wat nog getypt wordt en nog niet zocht: anders komt het na de pauze alsnog.
    for (const field of ['author', 'path', 'content'] as const) {
      clearTimeout(this.timers.get(field));
    }

    for (const chip of this.chips()) {
      this.clearFilter(chip.key);
    }
  }

  /** Klik op het label van een agent-branch in de graph: zijn dossier, om te lezen. */
  protected openAgentDossier(path: string): void {

    const context = this.agentLanes.dossierOf(path);

    if (context !== null) {
      void confirmMergeDossier(this.dialog, context);
    }
  }

  /** Browse files op deze commit: de mappen en bestanden zoals ze toen waren. */
  protected browse(hash: string): void {

    void this.navigation.showTree(hash);
  }

  protected tour(): void {

    void showRepoTour(this.dialog);
  }

  protected agentShare(): void {

    void openAgentShare(this.dialog);
  }

  /** Zoekt pas als er even niet getypt wordt, anders draait git bij elke letter. */
  protected ask(): void {

    void askHistory(this.dialog);
  }

  protected onSearch(field: SearchField, raw: string): void {

    const value = raw.trim();

    clearTimeout(this.timers.get(field));
    this.timers.set(
      field,
      setTimeout(() => this.store.setQuery({ [field]: value }), SEARCH_DELAY),
    );
  }

  /** Tekst (-S) of regex (-G); met een zoekterm meteen opnieuw zoeken. */
  protected setContentRegex(regex: boolean): void {

    if (regex !== this.store.query().contentRegex) {
      this.store.setQuery({ contentRegex: regex });
    }
  }

  /** Een gewone keuze (klik, pijltjes) laat een tweede commit los; een rechtsklik op een van beide kiest niets (zie CommitList). */
  protected select(hash: string): void {

    this.second.set(null);
    void this.store.select(hash);
  }

  /** Ctrl+klik: een tweede commit kiezen naast de gekozen, of hem weer loslaten. */
  protected selectSecond(hash: string): void {

    const selected = this.store.selected();

    if (selected === null) {
      this.select(hash);
    } else if (hash !== selected) {
      this.second.set(hash === this.second() ? null : hash);
    }
  }

  /** Compare met de twee gekozen commits, of met deze commit en de huidige branch. */
  protected async compare(commit: MenuCommit): Promise<void> {

    const pair = this.comparePair();

    await (pair === null ? openCompare(this.router, commit.hash, this.branchLabel()) : openCompare(this.router, pair.a, pair.b));
  }

  protected loadMore(): void {

    void this.store.loadMore();
  }

  protected isMerge(commit: MenuCommit): boolean {

    return commit.parents.length > 1;
  }

  protected isHead(commit: MenuCommit): boolean {

    return commit.hash === this.head()?.commit;
  }

  protected dismissActionError(): void {

    this.branches.dismissActionError();
    this.operations.dismissError();
    this.bisect.dismissError();
  }

  protected async createBranch(commit: MenuCommit): Promise<void> {

    const answer = await prompt(this.dialog, {
      title: `Create branch at ${shortHash(commit.hash)}`,
      label: 'Name',
      confirm: 'Create',
      checkbox: { label: 'Switch to the new branch', value: true },
    });

    if (answer !== null) {
      await this.branches.create(answer.value.trim(), commit.hash, answer.checked);
    }
  }

  protected async createTag(commit: MenuCommit): Promise<void> {

    const answer = await askCreateTag(this.dialog, { commit: shortHash(commit.hash) });

    if (answer !== null) {
      await this.branches.createTag({ name: answer.name, hash: commit.hash, message: answer.message, sign: answer.sign });
    }
  }

  protected async cherryPick(commit: MenuCommit): Promise<void> {

    if (!this.isMerge(commit)) {
      await this.integrate.cherryPick(commit.hash);

      return;
    }

    const mainline = await this.chooseParent(commit, {
      title: `Cherry-pick merge ${shortHash(commit.hash)}?`,
      message: `A merge has more than one side. The new commit on ${this.branchLabel()} holds what the merge changed compared with the parent you choose.`,
      confirm: 'Cherry-pick',
    });

    if (mainline !== null) {
      await this.afterPick(await this.operations.cherryPickMerge(commit.hash, mainline));
    }
  }

  protected async backport(commit: MenuCommit): Promise<void> {

    await askBackport(this.dialog, this.backportSelection() ?? { commits: [{ hash: commit.hash, subject: commit.subject }] });
  }

  protected async revert(commit: MenuCommit): Promise<void> {

    if (!this.isMerge(commit)) {
      await this.afterPick(await this.operations.revert(commit.hash));

      return;
    }

    const mainline = await this.chooseParent(commit, {
      title: `Revert merge ${shortHash(commit.hash)}?`,
      message:
        'The new commit takes out what the merge changed compared with the parent you choose. Git still counts the merged commits as merged: ' +
        'merging that branch again will not bring them back, revert this revert for that.',
      confirm: 'Revert',
    });

    if (mainline !== null) {
      await this.afterPick(await this.operations.revertMerge(commit.hash, mainline));
    }
  }

  /** Haalt de ouders van een merge-commit op en vraagt tegenover welke; `null` bij annuleren of een fout. */
  private async chooseParent(commit: MenuCommit, context: Omit<MergeParentContext, 'parents'>): Promise<number | null> {

    const parents = await this.operations.mergeParents(commit.hash);

    return parents === null ? null : askMergeParent(this.dialog, { ...context, parents });
  }

  /** Bij conflicten naar Wijzigingen, waar ze op te lossen zijn. */
  private async afterPick(outcome: OperationOutcome): Promise<void> {

    if (outcome === 'conflict') {
      await this.router.navigateByUrl('/changes');
    }
  }

  protected async checkout(commit: MenuCommit): Promise<void> {

    const ok = await confirm(this.dialog, {
      title: `Check out ${shortHash(commit.hash)}?`,
      message: 'HEAD will be detached, not on a branch. To keep working here, create a branch at this commit.',
      confirm: 'Check out',
    });

    if (ok) {
      await this.branches.checkoutCommit(commit.hash);
    }
  }

  protected async reset(commit: MenuCommit): Promise<void> {

    const shown = this.preview.show(`Reset ${this.branchLabel()} to ${shortHash(commit.hash)}`, { kind: PreviewKind.PreviewReset, ref: commit.hash });
    const options = { branch: this.branchLabel(), commit: `${shortHash(commit.hash)} "${commit.subject}"` };
    const mode = await askReset(this.dialog, options, this.preview.dialogPosition());

    this.preview.clear(shown);

    if (mode !== null) {
      await this.branches.resetTo(commit.hash, mode);
    }
  }

  /** Opent de editor met de commits van deze commit tot HEAD, en start daarna de rebase. */
  protected async interactiveRebase(commit: MenuCommit): Promise<void> {

    const plan = await this.operations.rebasePlan(commit.hash);

    if (plan === null) {
      return;
    }

    // Pas hier geladen: de editor (met slepen van de CDK) hoeft niet in de eerste bundel.
    const { askRebase } = await import('../rebase/rebase-editor');
    const request = await askRebase(this.dialog, plan);

    if (request !== null && (await this.operations.interactiveRebase(request)) === 'conflict') {
      await this.router.navigateByUrl('/changes');
    }
  }

  /**
   * Verdeelt de commits van deze commit tot HEAD opnieuw over nieuwe commits. De dialoog laadt pas
   * hier, net als de editor van de rebase.
   */
  protected async split(commit: MenuCommit): Promise<void> {

    const plan = await this.operations.splitPlan(commit.hash);

    if (plan === null) {
      return;
    }

    const { askSplit } = await import('./split-dialog');
    const request = await askSplit(this.dialog, plan);

    if (request !== null) {
      await this.operations.splitCommits(request);
    }
  }

  /** Begint een bisect met deze commit als fout of goed; de dialoog vraagt naar de andere kant. */
  protected async startBisect(commit: MenuCommit, verdict: BisectVerdict.BisectBad | BisectVerdict.BisectGood): Promise<void> {

    // Een goede commit begint meestal een zoektocht naar wat er sindsdien op de branch misging.
    const suggestion = verdict === BisectVerdict.BisectGood ? (this.head()?.branch ?? '') : '';
    const choice = await askBisectStart(this.dialog, verdict, commit, suggestion);

    if (choice !== null) {
      await this.bisect.start(verdict, commit.hash, choice.other);
    }
  }

  /** Zoekt met een script de eerste foute commit; deze commit is de goede kant. De dialoog laadt pas hier. */
  protected async findWithScript(commit: MenuCommit): Promise<void> {

    const { findWithScript } = await import('../bisect/repro-dialog');

    await findWithScript(this.dialog, commit.hash);
  }

  protected readonly patches = inject(PatchActions);
  protected readonly commitPatch = commitPatch;

  protected copyHash(commit: MenuCommit): void {

    this.copier.copy(commit.hash, 'the commit hash');
  }
}
