import { afterNextRender, ChangeDetectionStrategy, Component, ElementRef, Injector, computed, inject, input, signal, viewChild } from '@angular/core';
import { Router } from '@angular/router';

import { HotspotStore } from '../../core/state/hotspot-store';
import { IssueStore } from '../../core/state/issue-store';
import { LessonStore } from '../../core/state/lesson-store';
import { PromptStore } from '../../core/state/prompt-store';
import { RepositoryActivityStore } from '../../core/state/repository-activity-store';
import { RoutineStore } from '../../core/state/routine-store';
import { TaskQueueStore } from '../../core/state/task-queue-store';
import { ToastStore } from '../../core/state/toast-store';
import { UndoStore } from '../../core/state/undo-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { plural } from '../../shared/format';
import { CtrlEnter } from '../../shared/ui/ctrl-enter';
import { InputText } from '../../shared/ui/field-events';
import { Icon } from '../../shared/ui/icon';
import { AgentLaunchActions } from '../worktrees/agent-launch-actions';
import { issueInitial } from '../worktrees/issue-task';
import { AgentStart, agentNameError, MAX_ATTEMPTS, taskError } from '../worktrees/new-agent-dialog';
import { labelOptions, normalizeLabel, promptFields, suggestionText } from '../worktrees/prompt-library-text';
import { TaskActions } from '../worktrees/task-actions';
import { WorktreeActions } from '../worktrees/worktree-actions';
import { buildIdeas, cleanTemplates, hotspotTask, Idea, nameFromTask, Template, todayItems } from './dossier-start-text';

/** Zoveel soorten staan er als chip; de rest kan via de promptbibliotheek. */
const SHOWN_KINDS = 6;

/** Wat er in het vak gezet wordt: uit een idee, een issue of een opdracht die werkte. */
export interface StartDraft {
  task: string;
  name?: string;
  label?: string;
}

/**
 * Nieuw werk beginnen vanaf Dossiers (canvas D33). Staat er niets op je te wachten, dan krijgt de lege ruimte het vak van New
 * agent (opdracht, soort, pogingen, waar hij draait, de naam uit de opdracht), ideeën uit deze repository, opdrachten die eerder
 * schoon landden, en wat er vandaag gebeurde. Wacht er wel iets, dan is het één regel onder je beurt die openklapt.
 *
 * Een idee start nooit zelf iets: de knop zet het in het vak, of opent waar het over gaat. De ideeën komen uit wat de stores al
 * weten; de forge wordt hier niet voor gevraagd (issues staan er alleen als Repository ze al ophaalde).
 */
@Component({
  selector: 'app-dossier-start',
  imports: [CtrlEnter, Icon, InputText],
  templateUrl: './dossier-start.html',
  styleUrl: './dossier-start.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DossierStart {

  /** Er wacht iets op de gebruiker: dan staat het vak ingeklapt tot één regel. */
  readonly compact = input(false);

  private readonly worktrees = inject(WorktreeStore);
  private readonly worktreeActions = inject(WorktreeActions);
  private readonly launch = inject(AgentLaunchActions);
  private readonly tasks = inject(TaskQueueStore);
  private readonly taskActions = inject(TaskActions);
  private readonly toasts = inject(ToastStore);
  private readonly activity = inject(RepositoryActivityStore);
  private readonly routines = inject(RoutineStore);
  private readonly lessons = inject(LessonStore);
  private readonly hotspots = inject(HotspotStore);
  private readonly issues = inject(IssueStore);
  private readonly undo = inject(UndoStore);
  private readonly router = inject(Router);
  private readonly injector = inject(Injector);
  protected readonly prompts = inject(PromptStore);

  private readonly taskField = viewChild<ElementRef<HTMLTextAreaElement>>('taskField');

  protected readonly counts = Array.from({ length: MAX_ATTEMPTS }, (_, index) => index + 1);
  protected readonly plural = plural;
  /** Het vak staat open (alleen van belang als hij ingeklapt kan zijn). */
  protected readonly open = signal(false);
  protected readonly task = signal('');
  /** De naam die de gebruiker zelf typte; `null` zolang hij uit de opdracht volgt. */
  protected readonly ownName = signal<string | null>(null);
  protected readonly label = signal('');
  protected readonly attempts = signal(1);
  protected readonly start = signal<AgentStart>('app');
  protected readonly starting = signal(false);

  protected readonly base = this.worktreeActions.base;
  protected readonly expanded = computed(() => !this.compact() || this.open());
  protected readonly name = computed(() => this.ownName() ?? nameFromTask(this.task(), this.worktrees.worktrees().map((worktree) => worktree.name)));
  protected readonly kinds = computed(() => {
    const options = labelOptions(this.prompts.labels()).slice(0, SHOWN_KINDS);
    const chosen = normalizeLabel(this.label());

    return chosen === '' || options.includes(chosen) ? options : [...options, chosen];
  });
  protected readonly suggestion = computed(() => {
    const found = this.prompts.suggestions().find((item) => item.label === normalizeLabel(this.label()));

    return found === undefined ? null : suggestionText(found);
  });
  protected readonly fields = computed(() => promptFields(this.task()));
  protected readonly taskError = computed(() => taskError(this.task()));
  protected readonly nameError = computed(() => agentNameError(this.name(), this.attempts()));
  protected readonly canStart = computed(
    () => this.task().trim() !== '' && this.taskError() === null && this.name() !== '' && this.nameError() === null && this.fields().length === 0 && !this.starting(),
  );

  protected readonly ideas = computed(() =>
    buildIdeas({
      issues: this.activity.issues(),
      worktrees: this.worktrees.worktrees(),
      routines: this.routines.list()?.routines ?? [],
      lessons: this.lessons.candidates(),
      hotspots: this.hotspots.report()?.files ?? [],
    }),
  );
  protected readonly templates = computed(() => cleanTemplates(this.prompts.records()));
  protected readonly today = computed(() => todayItems(this.undo.items(), new Date()));

  constructor() {

    // De hotspots tellen de app per HEAD; zonder rapport vraagt hij er één, in de achtergrond.
    this.hotspots.load();
  }

  /** Zet een opdracht in het vak, klapt het open en zet de cursor erin. */
  fill(draft: StartDraft): void {

    this.task.set(draft.task);
    this.ownName.set(draft.name ?? null);
    this.label.set(draft.label ?? '');
    this.open.set(true);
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

    try {
      const name = this.name();
      const ok = await this.launch.start({ name, task: this.task().trim(), attempts: this.attempts(), start: this.start(), label: normalizeLabel(this.label()) });

      // De cockpit meldt zelf dat de worktree er is; het vak wordt weer leeg.
      if (ok) {
        this.reset();
      }
    } finally {
      this.starting.set(false);
    }
  }

  /** Zet de opdracht in de taakrij, om later te starten. */
  protected async queue(): Promise<void> {

    if (this.task().trim() === '' || this.taskError() !== null) {
      return;
    }

    if (await this.tasks.add({ title: this.name() || 'task', task: this.task().trim(), attempts: this.attempts() })) {
      this.toasts.success('Queued for later. It waits in the task queue on Worktrees.');
      this.reset();
    }
  }

  /** Wat de knop van een idee doet: in het vak zetten, of openen waar het over gaat. */
  protected async useIdea(idea: Idea): Promise<void> {

    switch (idea.source) {
      case 'issue': {
        const details = await this.issues.details(Number(idea.ref));

        if (details === null) {
          this.toasts.error(`Issue #${idea.ref} could not be read from the forge.`);

          return;
        }

        const initial = issueInitial(details);

        this.fill({ task: initial.task, name: initial.name, label: initial.label });

        return;
      }
      case 'routine': {
        const routine = this.routines.list()?.routines.find((item) => item.id === idea.ref);

        if (routine !== undefined) {
          await this.taskActions.runRoutine(routine);
        }

        return;
      }
      case 'lessons':
        await this.router.navigate(['/worktrees'], { queryParams: { show: 'lessons' } });

        return;
      case 'hotspot': {
        const file = this.hotspots.report()?.files.find((item) => item.path === idea.ref);

        if (file !== undefined) {
          this.fill({ task: hotspotTask(file), label: 'refactor' });
        }
      }
    }
  }

  protected useTemplate(template: Template): void {

    this.fill({ task: template.task, label: template.label });
  }

  protected openLibrary(): Promise<boolean> {

    return this.router.navigate(['/worktrees'], { queryParams: { show: 'library' } });
  }

  private reset(): void {

    this.task.set('');
    this.ownName.set(null);
    this.label.set('');
    this.attempts.set(1);
    this.open.set(false);
  }
}
