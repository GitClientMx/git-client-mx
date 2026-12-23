import { ChangeDetectionStrategy, Component, computed, inject, input, signal } from '@angular/core';

import { ActionState } from '../../core/state/action-state';
import { AgentModelStore } from '../../core/state/agent-model-store';
import { MergeQueueStore } from '../../core/state/merge-queue-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { Backend, RoundDiffResult, WorktreeGroup, WorktreeInfo } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { plural, timeAgo } from '../../shared/format';
import { Icon } from '../../shared/ui/icon';
import { RoundOutput } from '../review/round-diff';
import { AttemptSource, compareRows, decisionAdvice, decisionSteps, isReady } from './attempt-compare';
import { attemptDuration, firstLine } from './attempt-text';
import { AttemptActions } from './attempt-actions';
import { WorktreeActions } from './worktree-actions';
import { WorktreeStateLabel } from './worktree-state';
import { ChangedText } from '../../shared/ui/field-events';
import { CopyText } from '../../shared/ui/copy-text';

/**
 * De pogingen van één opdracht (Best-of-N), gebouwd rond de keuze die je maakt. Bovenaan wat er
 * van je gevraagd wordt: de stappen van de opdracht en een advies in een zin. Daaronder één tabel
 * met een kolom per poging: commits en diffstat, hoe lang hij liep, zijn staat in de
 * merge-wachtrij met de tests, de testrondes, de review en de agent-smells; wat goed is kleurt
 * groen. Onder elke kolom **Pick this one**, met waarom het (nog) niet kan. **Test all in the merge
 * queue** test ze allemaal zonder te mergen. De opdracht en **Compare** (`git range-diff`: welke
 * commits gelijk zijn en wat er veranderde) staan ingeklapt onder de tabel.
 */
@Component({
  selector: 'app-attempt-group',
  imports: [Icon, RoundOutput, WorktreeStateLabel, ChangedText],
  templateUrl: './attempt-group.html',
  styleUrl: './attempt-group.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AttemptGroup {

  protected readonly store = inject(WorktreeStore);
  protected readonly queue = inject(MergeQueueStore);
  protected readonly actions = inject(WorktreeActions);
  protected readonly attemptActions = inject(AttemptActions);
  protected readonly copyText = inject(CopyText);
  private readonly backend = inject(Backend);
  private readonly agentModels = inject(AgentModelStore);
  private readonly repositories = inject(RepositoryStore);

  readonly group = input.required<WorktreeGroup>();

  protected readonly attempts = computed(() => this.store.attemptsOf(this.group()));
  /** Hoeveel pogingen er niet meer zijn, omdat iemand ze weghaalde. */
  protected readonly missing = computed(() => this.group().attempts - this.attempts().length);

  protected readonly plural = plural;

  /** Elke poging met zijn plek in de wachtrij en hoe lang hij liep: de bron van de tabel en het advies. */
  protected readonly sources = computed<AttemptSource[]>(() => this.attempts().map((worktree) => ({
    worktree,
    item: this.queue.itemOf(worktree),
    ran: attemptDuration(this.group().created, worktree, this.store.loadedAt()),
    agent: this.agentOf(worktree),
  })));
  protected readonly rows = computed(() => compareRows(this.sources(), this.actions.base()));
  protected readonly steps = computed(() => decisionSteps(this.sources(), this.actions.base()));
  protected readonly advice = computed(() => decisionAdvice(this.sources()));
  /** Per kolom of de wachtrij die poging goedkeurde; die kolom krijgt een groene ondergrond. */
  protected readonly ready = computed(() => this.sources().map(({ item }) => isReady(item)));
  /** De kop: de eerste regel van de opdracht, of de naam als er geen opdracht is. */
  protected readonly headline = computed(() => (this.group().task ? firstLine(this.group().task) : this.group().name));

  /** De twee pogingen die vergeleken worden (het pad van hun worktree), en de uitkomst. */
  protected readonly left = signal('');
  protected readonly right = signal('');
  protected readonly comparison = signal<RoundDiffResult | null>(null);
  private readonly compareAction = new ActionState();
  protected readonly comparing = this.compareAction.busy;
  /** De namen van de poging links en rechts zoals ze vergeleken zijn; de keuze kan daarna al veranderd zijn. */
  protected readonly compared = signal<[string, string]>(['', '']);
  protected readonly compareError = errorText(this.compareAction.error);
  protected readonly canCompare = computed(() => {
    const [one, two] = [this.pick(this.left()), this.pick(this.right())];

    return one !== null && two !== null && one.path !== two.path && one.head !== '' && two.head !== '' && !this.comparing();
  });

  /** Vergelijkt de twee gekozen pogingen met `git range-diff`. */
  protected async compare(): Promise<void> {

    const root = this.repositories.repository()?.root;
    const [one, two] = [this.pick(this.left()), this.pick(this.right())];

    if (root === undefined || one === null || two === null) {
      return;
    }

    const result = await this.compareAction.run(() => this.backend.compareTips(root, one.head, two.head));

    this.comparison.set(result.ok ? result.value : null);

    if (result.ok) {
      this.compared.set([one.name, two.name]);
    }
  }

  /** Wat de vergelijking tegenover stond, in een zin. */
  protected compareNote(): string {

    const [one, two] = this.compared();

    return `${one} against ${two}.`;
  }

  /** "Codex" of "Claude Code · Opus": de agent van een poging, met zijn model als dat gekozen is. */
  private agentOf(worktree: WorktreeInfo): string {

    const name = this.agentModels.nameOf(worktree.cli);

    if (worktree.agentModel === '') {
      return name;
    }

    const model = this.agentModels.modelsOf(worktree.cli || 'claude').find((option) => option.value === worktree.agentModel);

    return `${name} · ${model?.title ?? worktree.agentModel}`;
  }

  private pick(path: string): WorktreeInfo | null {

    return this.attempts().find((attempt) => attempt.path === path) ?? null;
  }

  protected ago(date: Date): string {

    return timeAgo(date, this.store.loadedAt());
  }
}
