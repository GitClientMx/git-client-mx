import { Dialog } from '@angular/cdk/dialog';
import { CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';

import { FileNavigation } from '../../core/state/file-navigation';
import { MergeQueueStore } from '../../core/state/merge-queue-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { SemanticStore } from '../../core/state/semantic-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { Backend, CommitFile, MergeDossier, QueueState, WorktreeInfo } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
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
import { boundaryChange, mergedBoundaryFiles } from './boundaries';
import { CheckSteps } from './check-steps';
import { confirmMergeDossier, dossierSummary } from './merge-dossier-dialog';
import { PointAt } from './point-at';
import { PromptTimeline } from './prompt-timeline';
import { RunningErrors } from './running-errors';
import { SafetyNet } from './safety-net';
import { BuildStrip } from './build-strip';
import { semanticTitle } from './semantic-text';
import { Screenshots } from './screenshots';
import { WorktreeActions } from './worktree-actions';
import { rowLook } from './worktree-sections';
import { worktreeState } from './worktree-text';
import { CopyText } from '../../shared/ui/copy-text';
import { QueueSettingsActions } from './queue-settings-actions';
import { PullRequestActions } from './pull-request-actions';
import { AgentLaunchActions } from './agent-launch-actions';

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
 * links wat je vroeg, de tijdlijn van de prompts en de bestanden; in het midden de diff; rechts het
 * bewijs, wat tegenhoudt bovenaan; onderaan de beslissing met hoogstens drie knoppen: ⋯ voor de
 * rest, Continue in Claude Code ▾ en één hoofdactie die past bij de stand.
 *
 * Het bewijs en de stappen rekent het review-dossier uit (`review-evidence.ts`); dit dossier is
 * hetzelfde werk, maar dan binnen Worktrees, zonder de weg terug naar de werkbak.
 */
@Component({
  selector: 'app-worktree-details',
  imports: [
    BuildStrip, CdkMenu, CdkMenuItem, CdkMenuTrigger, CheckSteps, DiffPanel, DossierLayout, EvidenceCard, Files, Icon, PointAt, PromptTimeline,
    RequestStatus, RouterLink, RunningErrors, SafetyNet, Screenshots,
  ],
  templateUrl: './worktree-details.html',
  styleUrl: './worktree-details.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class WorktreeDetails {

  protected readonly store = inject(WorktreeStore);
  protected readonly actions = inject(WorktreeActions);
  protected readonly queueSettings = inject(QueueSettingsActions);
  protected readonly pullRequests = inject(PullRequestActions);
  protected readonly agentLaunch = inject(AgentLaunchActions);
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
  protected readonly filesErrorMessage = errorText(this.store.filesError);

  /** Het merge-dossier uit de backend: wat gevraagd werd, de omvang; `null` zolang het laadt. */
  protected readonly dossier = signal<MergeDossier | null>(null);
  /** De tijdlijn van de prompts staat dicht tot je hem opent. */
  protected readonly timelineOpen = signal(false);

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
      return 'No commits of its own yet';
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

  /** De bestanden voor de gedeelde lijst. */
  protected readonly items = computed<FileItem<CommitFile>[]>(() =>
    (this.store.files() ?? []).map((file) => ({ path: file.path, origPath: file.origPath, badge: fileBadge(file.change, file.origPath), lines: file.lines, source: file })),
  );

  protected readonly additions = computed(() => (this.store.files() ?? []).reduce((sum, file) => sum + (file.lines?.added ?? 0), 0));
  protected readonly deletions = computed(() => (this.store.files() ?? []).reduce((sum, file) => sum + (file.lines?.deleted ?? 0), 0));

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
  protected chooseByPath(path: string): void {

    const file = this.store.files()?.find((f) => f.path === path);

    if (file !== undefined) {
      this.store.selectFile(file);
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
