import { Dialog } from '@angular/cdk/dialog';
import { CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, computed, effect, inject, input, linkedSignal, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';

import { FileNavigation } from '../../core/state/file-navigation';
import { MergeQueueStore } from '../../core/state/merge-queue-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { SemanticStore } from '../../core/state/semantic-store';
import { FileScope, WorktreeStore } from '../../core/state/worktree-store';
import { Backend, CommitFile, MergeDossier, QueueState, WorktreeInfo } from '../../core/wails/backend';
import { DiffPanel } from '../../shared/diff/diff-panel';
import { DossierLayout } from '../../shared/dossier/dossier-layout';
import { DossierTone } from '../../shared/dossier/dossier-kind';
import { EvidenceCard } from '../../shared/dossier/evidence-card';
import { fileBadge } from '../../shared/file-badge';
import { FileItem, Files } from '../../shared/files/files';
import { plural, shortHash } from '../../shared/format';
import { Icon } from '../../shared/ui/icon';
import { askedText, reviewEvidence, reviewSteps, ReviewSources } from '../dossiers/review-evidence';
import { RequestStatus } from '../requests/request-status';
import { AgentTimeline } from './agent-timeline';
import { boundaryChange, mergedBoundaryFiles } from './boundaries';
import { CheckSteps } from './check-steps';
import { confirmMergeDossier, dossierSummary } from './merge-dossier-dialog';
import { PointAt } from './point-at';
import { RunningErrors } from './running-errors';
import { SafetyNet } from './safety-net';
import { semanticTitle } from './semantic-text';
import { Screenshots } from './screenshots';
import { AttemptActions } from './attempt-actions';
import { QueueItemActions } from './queue-item-actions';
import { WorktreeActions } from './worktree-actions';
import { rowLook } from './worktree-sections';
import { worktreeState } from './worktree-text';
import { CopyText } from '../../shared/ui/copy-text';
import { QueueSettingsActions } from './queue-settings-actions';
import { AgentLaunchActions } from './agent-launch-actions';
import { WorktreeMenuItems } from './worktree-menu-items';

/** Wat de wachtrij doet, kort, voor de zin in de beslissing. */
const QUEUE_TEXT: Partial<Record<QueueState, string>> = {
  [QueueState.QueueWaiting]: 'Waiting in the merge queue',
  [QueueState.QueueTesting]: 'Testing in the merge queue',
  [QueueState.QueueReady]: 'Tested and ready to land',
  [QueueState.QueueConflict]: 'The trial merge has conflicts',
  [QueueState.QueueFailed]: 'The tests failed in the merge queue',
};

/**
 * De gekozen worktree als dossier (canvas D10): bovenaan wat het is met de stappen van een review;
 * in het midden de tijdlijn, van wat er nu ligt terug naar wat je vroeg, of na Open full diff de
 * bestanden met hun diff; rechts het bewijs, wat tegenhoudt bovenaan; onderaan de beslissing met
 * hoogstens drie knoppen: ⋯ voor de rest, Continue in Claude Code ▾ en één hoofdactie die past bij
 * de stand.
 *
 * Het bewijs en de stappen rekent het review-dossier uit (`review-evidence.ts`); dit dossier is
 * hetzelfde werk, maar dan binnen Worktrees, zonder de weg terug naar de werkbak.
 */
@Component({
  selector: 'app-worktree-details',
  imports: [
    AgentTimeline, CdkMenu, CdkMenuItem, CdkMenuTrigger, WorktreeMenuItems, CheckSteps, DiffPanel, DossierLayout, EvidenceCard, Files, Icon, PointAt,
    RequestStatus, RouterLink, RunningErrors, SafetyNet, Screenshots,
  ],
  templateUrl: './worktree-details.html',
  styleUrl: './worktree-details.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class WorktreeDetails {

  protected readonly store = inject(WorktreeStore);
  protected readonly actions = inject(WorktreeActions);
  protected readonly attempts = inject(AttemptActions);
  protected readonly queueItems = inject(QueueItemActions);
  protected readonly queueSettings = inject(QueueSettingsActions);
  private readonly agentLaunch = inject(AgentLaunchActions);
  protected readonly navigation = inject(FileNavigation);
  protected readonly copyText = inject(CopyText);
  protected readonly semantic = inject(SemanticStore);
  private readonly queue = inject(MergeQueueStore);
  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly dialog = inject(Dialog);

  readonly worktree = input.required<WorktreeInfo>();

  protected readonly plural = plural;
  protected readonly semanticTitle = semanticTitle;
  /** De basis bij naam, of HEAD als die detached is. */
  protected readonly base = this.actions.base;

  /** Het merge-dossier uit de backend: wat gevraagd werd, de omvang; `null` zolang het laadt. */
  protected readonly dossier = signal<MergeDossier | null>(null);
  /** De volledige diff in plaats van de tijdlijn; een andere worktree begint weer bij de tijdlijn. */
  protected readonly fullDiff = linkedSignal<string, boolean>({ source: () => this.worktree().path, computation: () => false });

  protected readonly item = computed(() => this.queue.itemOf(this.worktree()));
  protected readonly semanticWarnings = computed(() => this.semantic.warningsOf(this.worktree()));

  private readonly sources = computed<ReviewSources>(() => ({
    worktree: this.worktree(),
    dossier: this.dossier(),
    queue: this.item(),
    base: this.base(),
    own: this.store.worktrees().find((item) => item.current)?.path,
  }));

  protected readonly steps = computed(() => reviewSteps(this.sources()));
  /** Het bewijs van het review-dossier; de grenzen staan hier als eigen kaart, met elk bestand. */
  protected readonly evidence = computed(() => reviewEvidence(this.sources()).filter((card) => card.id !== 'boundaries'));

  protected readonly boundaryChange = boundaryChange;

  /** Het icoonvlak in de toon van de stand, zoals in de lijst. */
  protected readonly look = computed(() =>
    rowLook({ worktree: this.worktree(), queue: this.item(), semantic: this.semanticWarnings(), base: this.base() }),
  );

  protected readonly state = computed(() => worktreeState(this.worktree()));

  /** Wat je de agent vroeg: de eerste vraag in de notities, of de opdracht van zijn groep. */
  protected readonly asked = computed(() => {
    const asked = askedText(this.dossier());

    if (asked !== '') {
      return asked;
    }

    const group = this.store.groupOf(this.worktree());

    return group?.task ?? '';
  });

  protected readonly subtitle = computed(() => {
    const w = this.worktree();
    const dossier = this.dossier();
    const where = `${w.branch || 'detached HEAD'} → ${this.base()}`;
    const size = dossier === null ? (w.ahead > 0 ? plural(w.ahead, 'commit') : 'no commits of its own') : dossierSummary(dossier);
    const uncommitted = w.changed > 0 ? plural(w.changed, 'uncommitted file') : '';

    return [where, size, uncommitted].filter((part) => part !== '').join(' · ');
  });

  /** De zin in de beslissing: wat er nog openstaat. */
  protected readonly openText = computed(() => {
    const w = this.worktree();
    const item = this.item();

    if (item !== null) {
      return QUEUE_TEXT[item.state] ?? 'In the merge queue';
    }

    if (w.conflicts.length > 0) {
      return `Merging into ${this.base()} would conflict in ${plural(w.conflicts.length, 'file')}`;
    }

    if (w.ahead === 0) {
      return w.changed > 0 ? `Nothing to merge yet: ${plural(w.changed, 'changed file')} not committed` : 'No commits of its own yet';
    }

    if (w.contained) {
      return `Its content is already in ${this.base()}: there is nothing to merge`;
    }

    return `${plural(w.ahead, 'commit')} not in ${this.base()} yet · not tested in the merge queue`;
  });

  /** De hoofdactie past bij de stand: kiezen, landen, terugsturen of mergen. */
  protected readonly primary = computed<'pick' | 'land' | 'send' | 'remove' | 'merge'>(() => {
    const item = this.item();

    if (this.worktree().group !== '') {
      return 'pick';
    }

    if (item?.state === QueueState.QueueReady) {
      return 'land';
    }

    if (item?.state === QueueState.QueueFailed || item?.state === QueueState.QueueConflict) {
      return 'send';
    }

    return this.worktree().contained ? 'remove' : 'merge';
  });

  protected readonly tone = computed<DossierTone>(() => this.look().tone);

  protected readonly diffLabel = computed(() => `${this.base()}...${this.worktree().branch || shortHash(this.worktree().head)}`);

  /** De bestanden voor de gedeelde lijst naast de volledige diff, in de twee groepen van de tijdlijn. */
  protected readonly fileGroups = computed(() => [
    { scope: 'uncommitted' as const, label: 'Not committed', items: this.itemsOf(this.store.uncommitted()) },
    { scope: 'committed' as const, label: 'Committed', items: this.itemsOf(this.store.files()) },
  ]);

  /** Alle bestanden achter elkaar, voor Previous en Next file. */
  protected readonly sequence = computed(() => this.fileGroups().flatMap(({ scope, items }) => items.map((item) => ({ scope, file: item.source }))));

  /** Waar het gekozen bestand in die rij staat; -1 zonder gekozen bestand. */
  protected readonly place = computed(() => {
    const path = this.store.selectedFile()?.path;
    const scope = this.store.selectedScope();

    return this.sequence().findIndex((entry) => entry.scope === scope && entry.file.path === path);
  });

  /**
   * Per worktree, commit en basis één keer het merge-dossier laden: de lijst levert elke paar
   * seconden nieuwe objecten. De basis telt mee: na een merge in main blijft de commit van de agent
   * staan, maar heeft hij niets eigens meer.
   */
  private readonly key = computed(() => `${this.worktree().path}\n${this.worktree().head}\n${this.store.baseCommit()}`);

  constructor() {

    effect(() => {
      this.key();
      untracked(() => {
        this.dossier.set(null);
        void this.loadDossier(this.worktree());
      });
    });
  }

  /** De gedeelde lijst geeft het pad van het gekozen bestand. */
  protected chooseByPath(path: string, scope: FileScope): void {

    const file = (scope === 'uncommitted' ? this.store.uncommitted() : this.store.files())?.find((f) => f.path === path);

    if (file !== undefined) {
      this.store.selectFile(file, scope);
    }
  }

  /** De volledige diff, bij het bestand dat al openstond of anders het eerste. */
  protected showFullDiff(): void {

    this.fullDiff.set(true);

    if (this.place() === -1) {
      this.step(1);
    }
  }

  protected step(by: 1 | -1): void {

    const next = this.sequence().at(this.place() + by);

    if (next !== undefined) {
      this.store.selectFile(next.file, next.scope);
    }
  }

  /** Use as template: een nieuwe agent met dezelfde opdracht. */
  protected useAsTemplate(): void {

    void this.agentLaunch.newAgent(null, { name: '', task: this.asked() });
  }

  /** De zware controles en de commits van het merge-dossier, alleen om te lezen. */
  protected async moreChecks(): Promise<void> {

    const root = this.repositories.repository()?.root;
    const w = this.worktree();

    if (root === undefined) {
      return;
    }

    await confirmMergeDossier(this.dialog, {
      root,
      path: w.path,
      branch: w.branch,
      base: this.base(),
      lines: [],
      queued: this.item() !== null,
      boundaries: mergedBoundaryFiles(w),
      readOnly: true,
    });
  }

  private itemsOf(files: readonly CommitFile[] | null): FileItem<CommitFile>[] {

    return (files ?? []).map((file) => ({ path: file.path, origPath: file.origPath, badge: fileBadge(file.change, file.origPath), lines: file.lines, source: file }));
  }

  private async loadDossier(worktree: WorktreeInfo): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined || worktree.current || worktree.prunable || worktree.head === '') {
      return;
    }

    try {
      const dossier = await this.backend.mergeDossier(root, worktree.path);

      if (this.worktree().path === worktree.path) {
        this.dossier.set(dossier);
      }
    } catch {
      // Zonder dossier blijft het bewijs bij wat de lijst al weet.
    }
  }
}
