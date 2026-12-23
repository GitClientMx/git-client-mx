import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, effect, inject, signal, untracked, viewChild } from '@angular/core';
import { Router, RouterLink } from '@angular/router';

import { BranchStore } from '../../core/state/branch-store';
import { ChangesStore } from '../../core/state/changes-store';
import { CommitStore } from '../../core/state/commit-store';
import { ForgeStore } from '../../core/state/forge-store';
import { LandingStore } from '../../core/state/landing-store';
import { OperationStore } from '../../core/state/operation-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { Backend, ChangeKind, CompareMode, ConflictKind, MergeOutlook, MergeOutlookKind } from '../../core/wails/backend';
import { StashStore } from '../../core/state/stash-store';
import { SyncStore } from '../../core/state/sync-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { OperationKind } from '../../core/wails/backend';
import { DiffPanel } from '../../shared/diff/diff-panel';
import { DossierLayout } from '../../shared/dossier/dossier-layout';
import { EvidenceCard } from '../../shared/dossier/evidence-card';
import { plural } from '../../shared/format';
import { Icon } from '../../shared/ui/icon';
import { CommitPanel } from '../changes/commit-panel';
import { ChangeGroups } from '../changes/change-groups';
import { confirmMerge } from '../branches/merge-dialog';
import { openCompare } from '../compare/compare-link';
import { stashChanges } from '../stash/stash-dialog';
import { askPullRequest } from '../worktrees/pull-request-dialog';
import { requestText } from '../worktrees/pull-request-text';
import { notInBase, openRequest, requestLabel, StashOverlap, stashOverlap, unpushed, workCounts, workEvidence, workSteps } from './work-evidence';
import { proposeGroups, WorkGroup } from './work-groups';
import { showConflicts } from '../operation/show-conflicts';

/** Zoveel van de nieuwste stashes worden op overlap met de wijzigingen gecontroleerd. */
const MAX_STASHES = 5;

/**
 * Het Your work-dossier (docs/ONTWIKKELEN.md, Your work): het eigen werk in de werkmap van deze
 * tab. Links wat in de commit gaat en wat nog niet, met het commitbericht eronder; in het midden de
 * diff van het gekozen bestand; rechts het bewijs (een agent die dezelfde bestanden verandert, de
 * stand tegenover de remote, geparkeerd werk); onderaan Park everything…, Changes en de commit, of
 * Push (of Publish) als alles gecommit is, en op een eigen branch daarna Merge into <basis>….
 *
 * Gebouwd op Changes: dezelfde bestandenlijst (stagen en unstagen), hetzelfde commitpaneel (met
 * Suggest with Claude, de geheimwaarschuwing, amend en fixup), en de push van de sync-balk. Regels
 * los stagen kan in Changes; daar gaat Line by line in Changes heen.
 */
@Component({
  selector: 'app-work-dossier',
  imports: [ChangeGroups, CommitPanel, DiffPanel, DossierLayout, EvidenceCard, Icon, RouterLink],
  templateUrl: './work-dossier.html',
  styleUrl: './work-dossier.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class WorkDossier {

  protected readonly changes = inject(ChangesStore);
  protected readonly sync = inject(SyncStore);
  protected readonly stash = inject(StashStore);
  private readonly worktrees = inject(WorktreeStore);
  private readonly repositories = inject(RepositoryStore);
  private readonly dialog = inject(Dialog);
  private readonly router = inject(Router);
  private readonly branches = inject(BranchStore);
  private readonly operations = inject(OperationStore);
  private readonly landingStore = inject(LandingStore);
  protected readonly forge = inject(ForgeStore);
  private readonly commits = inject(CommitStore);
  private readonly backend = inject(Backend);

  /** Het commitpaneel zonder eigen knop: de commit staat in de beslissing. */
  protected readonly panel = viewChild(CommitPanel);

  /** Welke bestanden de gebruiker in deze repository bewust buiten zijn commits houdt (Kept out). */
  protected readonly keptOut = signal<string[]>([]);
  /** De stashes die dezelfde bestanden raken als de wijzigingen nu. */
  private readonly overlapping = signal<StashOverlap[]>([]);
  /** Of de bestanden als lijst staan, of als voorgestelde commits (Grouped). */
  protected readonly view = signal<'files' | 'grouped'>('files');
  protected readonly counts = computed(() => workCounts(this.changes.status(), this.keptOut()));
  /** De wijzigingen als voorgestelde commits, zonder wat buiten de commit blijft. */
  protected readonly groups = computed<WorkGroup[]>(() => {
    const files = (this.changes.status()?.files ?? []).filter((file) => file.conflict === ConflictKind.ConflictNone);

    return proposeGroups(files, this.keptOut());
  });
  /** De bestanden die nu gewijzigd zijn en buiten de commit blijven, voor de lijst Kept out. */
  protected readonly keptChanged = computed(() => {
    const kept = new Set(this.keptOut());

    return (this.changes.status()?.files ?? []).filter((file) => kept.has(file.path) && file.conflict === ConflictKind.ConflictNone).map((file) => file.path);
  });
  private readonly current = computed(() => this.worktrees.worktrees().find((worktree) => worktree.current) ?? null);
  private readonly landing = this.landingStore.landing;
  /** De hoofdbranch waar eigen werk in landt, zoals "main". */
  protected readonly base = computed(() => this.landing().base);
  /** Commits die nog op geen remote staan, ook op een branch zonder upstream. */
  protected readonly unpushed = computed(() => unpushed(this.changes.status(), this.landing()));
  /** Commits van deze branch die nog niet in de hoofdbranch zitten (0 als de request al gemerged is). */
  protected readonly notInBase = computed(() => notInBase(this.changes.status(), this.landing()));
  /** De open pull of merge request van deze branch, of `null`. */
  protected readonly request = computed(() => openRequest(this.landing()));
  protected readonly requestLabel = computed(() => {
    const request = this.request();

    return request === null ? '' : requestLabel(request);
  });
  protected readonly steps = computed(() => workSteps(this.changes.status(), this.landing(), this.keptOut()));
  protected readonly evidence = computed(() =>
    workEvidence({
      status: this.changes.status(),
      current: this.current(),
      stashes: this.stash.stashes(),
      landing: this.landing(),
      keptOut: this.keptOut(),
      overlapping: this.overlapping(),
    }),
  );
  protected readonly branch = computed(() => {
    const head = this.repositories.repository()?.head;

    return head === undefined || head.detached ? '' : head.branch;
  });
  protected readonly title = computed(() => (this.branch() === '' ? 'Your work' : `Your work on ${this.branch()}`));
  protected readonly subtitle = computed(() => {
    const status = this.changes.status();
    const { changed, staged } = this.counts();

    if (status === null) {
      return '';
    }

    const parts = [changed === 0 ? 'Nothing to commit' : `${plural(changed, 'changed file')}, ${staged} staged`];

    if (status.upstream !== '') {
      parts.push(status.upstream);
    }

    return parts.join(' · ');
  });
  /** Links in de beslissing: wat er nog openstaat. */
  protected readonly openText = computed(() => {
    const status = this.changes.status();
    const { changed, staged } = this.counts();

    if (status === null) {
      return 'Loading your changes…';
    }

    if (changed > 0) {
      return staged === 0 ? 'Tick the files that go in the commit' : `${plural(staged, 'file')} in the commit · ${changed - staged} not`;
    }

    if (this.unpushed() > 0) {
      return status.upstream === '' ? `${plural(this.unpushed(), 'commit')} not on a remote yet` : `${plural(this.unpushed(), 'commit')} to push`;
    }

    if (this.notInBase() > 0) {
      return this.request() === null
        ? `${plural(this.notInBase(), 'commit')} not in ${this.base()} yet`
        : `${this.requestLabel()} is open; merging happens on ${this.forge.support()?.host || 'the forge'}`;
    }

    return 'Everything is committed and pushed';
  });
  protected readonly hasChanges = computed(() => this.counts().changed > 0);
  /** Een merge, rebase, cherry-pick of revert loopt: dan rondt het conflict-dossier af, niet een commit hier. */
  protected readonly operationRunning = computed(() => {
    const kind = this.changes.status()?.operation.kind ?? OperationKind.OperationNone;

    return kind !== OperationKind.OperationNone && kind !== OperationKind.OperationBisect;
  });
  protected readonly canStash = computed(() => this.hasChanges() && this.changes.conflicted().length === 0 && !this.stash.busy());
  /** Push, of Publish als de branch nog geen upstream heeft. */
  protected readonly canPush = computed(() => this.unpushed() > 0 && !this.sync.busy());
  protected readonly pushLabel = computed(() => {
    const upstream = this.changes.status()?.upstream ?? '';

    return upstream === '' ? `Publish ${this.branch()}` : `Push to ${upstream}`;
  });
  /** Gepusht maar nog niet in de basis: dan Merge into <basis>…. */
  protected readonly canMerge = computed(() => this.notInBase() > 0 && !this.operations.busy() && !this.sync.busy() && !this.merging());
  /** Een request maken kan als de forge dat kent en er nog geen openstaat. */
  protected readonly canRequest = computed(() => this.forge.canRequest() && this.request() === null && !this.forge.busy());

  constructor() {

    inject(DestroyRef).onDestroy(this.worktrees.watch());
    void this.changes.refresh();
    void this.loadKeptOut();

    // Raakt een stash dezelfde bestanden, dan zegt het bewijs dat. Alleen opnieuw kijken als de stashes of de bestanden
    // veranderen: overlapKey is tekst, dus een status die bij een poll als nieuw object terugkomt telt niet.
    effect(() => {
      this.overlapKey();

      untracked(() => {
        const hashes = this.stash.stashes().slice(0, MAX_STASHES).map((item) => item.hash);
        const paths = (this.changes.status()?.files ?? []).map((file) => file.path).join('\n');

        void this.loadOverlap(hashes, paths);
      });
    });
  }

  /** Zet een bestand buiten de commit of weer erin. Een gestaged bestand gaat dan eerst uit de commit. */
  protected async keepOut(path: string, kept: boolean): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    try {
      await this.backend.setKeptOut(root, path, kept);
    } catch {
      return;
    }

    this.keptOut.update((paths) => (kept ? [...new Set([...paths, path])].sort() : paths.filter((item) => item !== path)));

    const staged = this.changes.status()?.files.some((file) => file.path === path && file.staged !== ChangeKind.ChangeNone) ?? false;

    if (kept && staged) {
      await this.changes.unstage([path]);
    }
  }

  /**
   * Alleen deze groep in de commit: de bestanden van de groep worden gestaged, al het andere dat gestaged was gaat eruit.
   * Wat de gebruiker daarna commit, is precies deze voorgestelde commit.
   */
  protected async commitOnly(group: WorkGroup): Promise<void> {

    const others = (this.changes.status()?.files ?? [])
      .filter((file) => file.staged !== ChangeKind.ChangeNone && !group.paths.includes(file.path))
      .map((file) => file.path);

    if (others.length > 0 && !(await this.changes.unstage(others))) {
      return;
    }

    await this.changes.stage(group.paths);
  }

  /** Toont de diff van een bestand uit de groepen of uit Kept out, in de lijst waar het nu in staat. */
  protected show(path: string): void {

    const file = this.changes.status()?.files.find((item) => item.path === path);

    if (file !== undefined) {
      this.changes.select({ path, area: file.unstaged !== ChangeKind.ChangeNone ? 'unstaged' : 'staged' });
    }
  }

  private async loadKeptOut(): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    try {
      this.keptOut.set(await this.backend.keptOut(root));
    } catch {
      this.keptOut.set([]);
    }
  }

  /** De stashes en de gewijzigde bestanden waar de overlap van afhangt, als tekst. */
  private readonly overlapKey = computed(() => {
    const hashes = this.stash.stashes().slice(0, MAX_STASHES).map((item) => item.hash).join('\n');
    const paths = (this.changes.status()?.files ?? []).map((file) => file.path).join('\n');

    return `${hashes}\u0000${paths}`;
  });

  /** Het nieuwste verzoek wint: een antwoord dat te laat komt, wordt weggegooid. */
  private overlapRun = 0;

  private async loadOverlap(hashes: string[], paths: string): Promise<void> {

    const root = this.repositories.repository()?.root;
    const run = ++this.overlapRun;

    if (root === undefined || hashes.length === 0 || paths === '') {
      this.overlapping.set([]);

      return;
    }

    try {
      const listed = this.stash.stashes().slice(0, MAX_STASHES);
      const files = await Promise.all(listed.map(async (item) => ({ stash: item, files: (await this.backend.stashFiles(root, item.hash)).map((file) => file.path) })));

      if (run === this.overlapRun) {
        this.overlapping.set(stashOverlap(this.changes.status(), files));
      }
    } catch {
      if (run === this.overlapRun) {
        this.overlapping.set([]);
      }
    }
  }

  /** Park everything…: alles in een stash, na de vraag van Changes. */
  protected park(): Promise<boolean> {

    return stashChanges(this.dialog, this.stash, this.changes);
  }

  /** De commit met het bericht uit het paneel. */
  protected commit(): Promise<void> {

    return this.panel()?.submit() ?? Promise.resolve();
  }

  /** Push of Publish: wat de sync-balk ook doet. */
  protected push(): Promise<boolean> {

    return this.sync.push();
  }

  /** Opent de pull of merge request op de forge. */
  protected openRequest(): void {

    const request = this.request();

    if (request !== null) {
      void this.backend.openUrl(request.url).catch(() => undefined);
    }
  }

  /**
   * Create pull request…: de dialoog van de cockpit, met de laatste commit als titel; de app pusht en
   * maakt de request, daarna opent de pagina op de forge.
   */
  protected async createRequest(): Promise<void> {

    const support = this.forge.support();
    const branch = this.branch();

    if (support === null || branch === '') {
      return;
    }

    const text = requestText(await this.commits.lastMessage(), branch);
    const choice = await askPullRequest(this.dialog, { name: support.name, host: support.host, branch, base: this.base(), title: text.title, body: text.body });

    if (choice === null) {
      return;
    }

    const result = await this.forge.createRequest({
      branch,
      base: choice.base,
      title: choice.title,
      body: choice.body,
      draft: choice.draft,
      labels: choice.labels,
      reviewers: choice.reviewers,
    });

    if (result !== null) {
      void this.backend.openUrl(result.url).catch(() => undefined);
      void this.changes.refresh();
    }
  }

  /** Compare: wat deze branch toevoegt aan de basis. */
  protected compare(): Promise<boolean> {

    return openCompare(this.router, this.base(), this.branch());
  }

  /** Of Merge into <basis>… bezig is: na Merge in de dialoog, tot de merge klaar is. */
  protected readonly merging = signal(false);
  /** Of de dialoog van Merge into <basis>… open is; een tweede klik doet dan niets. */
  private asking = false;

  /**
   * Merge into <basis>…: eerst de dialoog van Branches, op de eigen branch; pas na Merge naar de basis
   * en de merge. Wie annuleert, merkt niets: er is niet gewisseld. De vooruitblik (fast-forward of niet)
   * komt uit de vergelijking van Compare, zonder te wisselen.
   */
  protected async mergeIntoBase(): Promise<void> {

    const branch = this.branch();
    const base = this.base();
    const root = this.repositories.repository()?.root;

    if (branch === '' || root === undefined || this.asking || this.merging()) {
      return;
    }

    this.asking = true;

    let choice: Awaited<ReturnType<typeof confirmMerge>>;

    try {
      choice = await confirmMerge(this.dialog, branch, base, await this.outlook(root, base, branch));
    } finally {
      this.asking = false;
    }

    if (choice === null) {
      return;
    }

    this.merging.set(true);

    try {
      if (await this.branches.switchTo(base)) {
        await showConflicts(this.router, await this.operations.mergeAs(branch, choice));
      }
    } finally {
      this.merging.set(false);
    }
  }

  /** Fast-forward als de basis niets heeft wat de branch mist; anders geen vooruitblik (dan pas na het wisselen te weten). */
  private async outlook(root: string, base: string, branch: string): Promise<MergeOutlook | null> {

    try {
      const comparison = await this.backend.compare(root, branch, base, CompareMode.CompareMergeBase);

      return comparison.onlyB === 0 ? { kind: MergeOutlookKind.MergeFastForward, files: [] } : null;
    } catch {
      return null;
    }
  }
}
