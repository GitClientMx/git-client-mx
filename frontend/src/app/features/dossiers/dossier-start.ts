import { Dialog } from '@angular/cdk/dialog';
import { afterNextRender, ChangeDetectionStrategy, Component, ElementRef, Injector, computed, inject, signal, viewChild } from '@angular/core';

import { AskFirstStore } from '../../core/state/ask-first-store';
import { PromptStore } from '../../core/state/prompt-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { StartDraftFields, StartDraftStore } from '../../core/state/start-draft-store';
import { TaskQueueStore } from '../../core/state/task-queue-store';
import { ToastStore } from '../../core/state/toast-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { CtrlEnter } from '../../shared/ui/ctrl-enter';
import { InputText } from '../../shared/ui/field-events';
import { Icon } from '../../shared/ui/icon';
import { AgentLaunchActions } from '../worktrees/agent-launch-actions';
import { agentFormState } from '../worktrees/agent-form-state';
import { MAX_ATTEMPTS } from '../worktrees/agent-rules';
import { askFirstTask, canAskFirst, tooLongToAsk } from '../worktrees/ask-first';
import { AgentStart } from '../worktrees/new-agent-dialog';
import { labelOptions, normalizeLabel } from '../worktrees/prompt-library-text';
import { TaskDraft } from '../worktrees/task-draft';
import { WorktreeActions } from '../worktrees/worktree-actions';
import { ContributionGraph } from './contribution-graph';
import { agentName } from './dossier-start-text';
import { askSpec } from './spec-dialog';
import { isSpec, specProblem } from './spec-text';
import { TaskPlanner } from './task-planner';
import { TaskWaves } from './task-waves';
import { confirm } from '../../shared/ui/confirm-dialog';

/** Zoveel soorten staan er als chip; de rest kan via de promptbibliotheek. */
const SHOWN_KINDS = 6;

/** Wat er in het vak gezet wordt. */
export interface StartDraft {
  task: string;
  name?: string;
  label?: string;
}

/**
 * Nieuw werk beginnen vanaf Dossiers (canvas D33). De ruimte onder je beurt krijgt het vak van New
 * agent (opdracht, soort, pogingen, waar hij draait, een naam uit de soort en de datum) en ernaast je activiteit van het laatste jaar als
 * raster. Ze staan er altijd, ook als er iets op je wacht: dan staan ze onder je beurt.
 */
@Component({
  selector: 'app-dossier-start',
  imports: [ContributionGraph, CtrlEnter, Icon, InputText, TaskDraft, TaskWaves],
  templateUrl: './dossier-start.html',
  styleUrl: './dossier-start.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DossierStart {

  private readonly worktrees = inject(WorktreeStore);
  private readonly worktreeActions = inject(WorktreeActions);
  private readonly launch = inject(AgentLaunchActions);
  private readonly tasks = inject(TaskQueueStore);
  private readonly toasts = inject(ToastStore);
  private readonly dialog = inject(Dialog);
  private readonly repositories = inject(RepositoryStore);
  private readonly injector = inject(Injector);
  protected readonly prompts = inject(PromptStore);
  private readonly planner = inject(TaskPlanner);

  private readonly taskField = viewChild<ElementRef<HTMLTextAreaElement>>('taskField');

  protected readonly counts = Array.from({ length: MAX_ATTEMPTS }, (_, index) => index + 1);
  private readonly drafts = inject(StartDraftStore);
  protected readonly root = computed(() => this.repositories.repository()?.root ?? '');
  private readonly draft = computed(() => this.drafts.of(this.root()));
  protected readonly planning = computed(() => this.draft().planning());
  protected readonly starting = signal(false);

  protected readonly base = this.worktreeActions.base;

  /** De voorgestelde taak die het laatst in het vak gezet is. */
  private taken = '';

  // De velden van het vak horen bij de repository en overleven de component.
  protected get task() {

    return this.draft().task;
  }

  protected get ownName() {

    return this.draft().ownName;
  }

  protected get label() {

    return this.draft().label;
  }

  protected get attempts() {

    return this.draft().attempts;
  }

  protected get start() {

    return this.draft().start;
  }

  protected readonly askFirst = inject(AskFirstStore);
  protected readonly canAsk = computed(() => canAskFirst(this.task(), this.start()));
  protected readonly tooLong = computed(() => tooLongToAsk(this.task()));
  /** Aangevinkt én zinvol: een uitgeschakeld vinkje telt niet. */
  protected readonly asking = computed(() => this.askFirst.enabled() && this.canAsk());

  /** De naam die de gebruiker typte, anders de soort en de datum; nooit uit de tekst van de opdracht. */
  protected readonly name = computed(
    () => this.ownName() ?? agentName(normalizeLabel(this.label()), new Date(), this.worktrees.worktrees().map((worktree) => worktree.name)),
  );
  protected readonly kinds = computed(() => {
    const options = labelOptions(this.prompts.labels()).slice(0, SHOWN_KINDS);
    const chosen = normalizeLabel(this.label());

    return chosen === '' || options.includes(chosen) ? options : [...options, chosen];
  });
  private readonly form = agentFormState({
    task: computed(() => this.task()),
    name: this.name,
    label: computed(() => this.label()),
    attempts: computed(() => this.attempts()),
  });
  protected readonly suggestion = this.form.suggestion;
  protected readonly fields = this.form.fields;
  protected readonly taskError = this.form.taskError;
  protected readonly nameError = this.form.nameError;
  protected readonly canStart = computed(() => this.task().trim() !== '' && this.form.complete() && !this.starting());

  protected readonly isFullSpec = computed(() => specProblem(this.task()) === null);

  /** Zet een opdracht in het vak en zet de cursor erin. */
  fill(draft: StartDraft): void {

    this.task.set(draft.task);
    this.ownName.set(draft.name ?? null);
    this.label.set(draft.label ?? '');
    afterNextRender(() => {
      const field = this.taskField()?.nativeElement;

      // jsdom kent scrollIntoView niet.
      field?.scrollIntoView?.({ block: 'center' });
      field?.focus();
    }, { injector: this.injector });
  }

  /** Eén soort tegelijk: een klik op de gekozen chip zet hem uit. */
  protected toggleKind(kind: string): void {

    this.label.update((current) => (normalizeLabel(current) === kind ? '' : kind));
  }

  protected setStart(event: Event): void {

    this.start.set((event.target as HTMLSelectElement).value as AgentStart);
  }

  /** Maakt de agent(s) en start Claude Code, zoals New agent; daarna is het vak weer leeg. */
  protected async startAgent(event?: Event): Promise<void> {

    event?.preventDefault();

    if (!this.canStart()) {
      return;
    }

    this.starting.set(true);

    const draft = this.draft();

    try {
      const name = this.name();
      const ok = await this.launch.start({
        name,
        task: this.task().trim(),
        attempts: this.attempts(),
        start: this.start(),
        label: normalizeLabel(this.label()),
        askFirst: this.asking(),
      });

      // De cockpit meldt zelf dat de worktree er is; het vak wordt weer leeg.
      if (ok) {
        this.reset(draft);
      }
    } finally {
      this.starting.set(false);
    }
  }

  /** Laat Claude eerst een spec schrijven uit wat er in het vak staat (ROADMAP 101); die komt in het vak, er start niets. */
  protected async writeSpec(): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    const draft = this.draft();
    const current = draft.task().trim();
    const spec = await askSpec(this.dialog, isSpec(current) ? { root, description: '', text: current } : { root, description: current, text: '' });

    if (spec !== null) {
      draft.task.set(spec);
    }
  }

  /** Laat Claude de spec in het vak in taken splitsen (ROADMAP 101); er start niets. */
  protected async splitSpec(): Promise<void> {

    const root = this.root();
    const spec = this.task().trim();

    if (this.draft().proposal() !== null && !(await confirm(this.dialog, { title: 'Replace the tasks?', message: 'The tasks you have now are replaced by a new proposal.', confirm: 'Replace' }))) {
      return;
    }

    await this.planner.propose(root, spec);
  }

  /** Zet een voorgestelde taak in het vak. Eigen tekst die daar staat, gaat niet ongevraagd weg. */
  protected async takeTask({ number, task }: { number: number; task: string }): Promise<void> {

    const draft = this.draft();
    const current = draft.task().trim();
    const replaceable = current === '' || current === draft.proposal()?.spec || current === this.taken;

    if (!replaceable && !(await confirm(this.dialog, { title: 'Replace the task in the box?', message: 'What is in the box now is not kept.', confirm: 'Replace' }))) {
      return;
    }

    this.taken = task;
    draft.proposal.update((proposal) => proposal && { ...proposal, taken: [...new Set([...proposal.taken, number])] });
    this.fill({ task });
  }

  /** Zet de opdracht in de taakrij, om later te starten. */
  protected async queue(): Promise<void> {

    if (this.task().trim() === '' || this.taskError() !== null) {
      return;
    }

    const draft = this.draft();

    // De taakrij bewaart geen keuzes: de alinea gaat mee in de opdracht, anders raakt het vinkje kwijt.
    if (await this.tasks.add({ title: this.name() || 'task', task: askFirstTask(this.task().trim(), this.asking()), attempts: this.attempts(), startAt: '' })) {
      this.toasts.success('Queued for later. It waits in the task queue on Worktrees.');
      this.reset(draft);
    }
  }

  private reset(draft: StartDraftFields): void {

    draft.task.set('');
    draft.ownName.set(null);
    draft.label.set('');
    draft.attempts.set(1);
  }
}
