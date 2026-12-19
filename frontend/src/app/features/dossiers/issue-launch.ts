import { Dialog } from '@angular/cdk/dialog';
import { afterNextRender, ChangeDetectionStrategy, Component, ElementRef, Injector, computed, inject, input, output, signal, viewChild } from '@angular/core';

import { AgentModelStore } from '../../core/state/agent-model-store';
import { AskFirstStore } from '../../core/state/ask-first-store';
import { IssueStore } from '../../core/state/issue-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { TaskQueueStore } from '../../core/state/task-queue-store';
import { ToastStore } from '../../core/state/toast-store';
import { Backend, IssueItem } from '../../core/wails/backend';
import { plural } from '../../shared/format';
import { CtrlEnter } from '../../shared/ui/ctrl-enter';
import { InputText } from '../../shared/ui/field-events';
import { Icon } from '../../shared/ui/icon';
import { AgentLaunchActions } from '../worktrees/agent-launch-actions';
import { agentFormState } from '../worktrees/agent-form-state';
import { MAX_ATTEMPTS } from '../worktrees/agent-rules';
import { askFirstTask, canAskFirst } from '../worktrees/ask-first';
import { issueAgentName, issueTask } from '../worktrees/issue-task';
import { AgentStart } from '../worktrees/new-agent-dialog';
import { assigneeText, detailsFromItem } from './dossier-issues-text';
import { askSpec } from './spec-dialog';

/**
 * Een agent starten op een issue, in de rij van die issue op Dossiers (canvas D48). De titel en de beschrijving worden de
 * opdracht, om te lezen en te veranderen: ze komen van een derde. Kan de forge de beschrijving niet geven (offline, geen
 * rechten), dan blijven de titel en het adres uit de lijst. Verder als het vak erboven: pogingen, waar hij draait, de naam.
 */
@Component({
  selector: 'app-issue-launch',
  imports: [CtrlEnter, Icon, InputText],
  templateUrl: './issue-launch.html',
  styleUrl: './issue-launch.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class IssueLaunch {

  private readonly issues = inject(IssueStore);
  private readonly launch = inject(AgentLaunchActions);
  private readonly tasks = inject(TaskQueueStore);
  private readonly toasts = inject(ToastStore);
  private readonly backend = inject(Backend);
  private readonly dialog = inject(Dialog);
  private readonly repositories = inject(RepositoryStore);
  private readonly injector = inject(Injector);
  protected readonly askFirst = inject(AskFirstStore);
  protected readonly model = inject(AgentModelStore);

  readonly issue = input.required<IssueItem>();
  /** De gebruiker van de forge, voor "you" bij wie de issue heeft. */
  readonly user = input('');
  /** Gestart, in de rij gezet of geannuleerd: de rij gaat weer dicht. */
  readonly closed = output<void>();

  private readonly taskField = viewChild<ElementRef<HTMLTextAreaElement>>('taskField');

  protected readonly counts = Array.from({ length: MAX_ATTEMPTS }, (_, index) => index + 1);
  protected readonly task = signal('');
  /** De beschrijving wordt nog gelezen. */
  protected readonly reading = signal(true);
  /** De forge gaf de beschrijving niet: de opdracht heeft alleen de titel en het adres. */
  protected readonly withoutBody = signal(false);
  protected readonly ownName = signal<string | null>(null);
  protected readonly attempts = signal(1);
  protected readonly start = signal<AgentStart>('app');
  protected readonly starting = signal(false);

  protected readonly name = computed(() => this.ownName() ?? issueAgentName(this.issue().number));
  private readonly form = agentFormState({ task: this.task, name: this.name, attempts: this.attempts });
  protected readonly taskError = this.form.taskError;
  protected readonly nameError = this.form.nameError;
  protected readonly canAsk = computed(() => canAskFirst(this.task(), this.start()));
  protected readonly asking = computed(() => this.askFirst.enabled() && this.canAsk());
  protected readonly canStart = computed(() => !this.reading() && this.task().trim() !== '' && this.form.complete() && !this.starting());

  /** De regel onder de titel rechts: wie hem opende, hoeveel reacties, en bij wie hij ligt. */
  protected readonly facts = computed(() => {
    const issue = this.issue();
    const who = assigneeText(issue, this.user());

    return [`opened by ${issue.author}`, plural(issue.comments, 'comment'), who === '' ? 'no one assigned' : `assigned to ${who}`].join(' · ');
  });

  constructor() {

    afterNextRender(() => void this.read(), { injector: this.injector });
  }

  /** Leest de beschrijving bij de forge (vers: wie een agent start, wil de tekst van nu) en zet de opdracht in het vak. */
  private async read(): Promise<void> {

    const issue = this.issue();
    const details = await this.issues.details(issue.number, true);

    this.withoutBody.set(details === null);
    // Zonder beschrijving geeft issueTask een paar lege regels tussen de titel en het adres.
    this.task.set(issueTask(details ?? detailsFromItem(issue)).replace(/\n{3,}/g, '\n\n'));
    this.reading.set(false);
    afterNextRender(() => this.taskField()?.nativeElement.focus(), { injector: this.injector });
  }

  protected setStart(event: Event): void {

    this.start.set((event.target as HTMLSelectElement).value as AgentStart);
  }

  protected setCli(event: Event): void {

    this.model.setCli((event.target as HTMLSelectElement).value);
  }

  protected setModel(event: Event): void {

    this.model.set((event.target as HTMLSelectElement).value);
  }

  protected async startAgent(event?: Event): Promise<void> {

    event?.preventDefault();

    if (!this.canStart()) {
      return;
    }

    this.starting.set(true);

    try {
      const ok = await this.launch.start({
        name: this.name(),
        task: this.task().trim(),
        attempts: this.attempts(),
        start: this.start(),
        askFirst: this.asking(),
        cli: this.model.cli(),
        model: this.model.model(),
      });

      if (ok) {
        this.closed.emit();
      }
    } finally {
      this.starting.set(false);
    }
  }

  /** Laat Claude eerst een spec schrijven uit de issue; die komt in het vak, er start niets. */
  protected async writeSpec(): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    const spec = await askSpec(this.dialog, { root, description: this.task().trim(), text: '' });

    if (spec !== null) {
      this.task.set(spec);
    }
  }

  protected async queue(): Promise<void> {

    if (this.task().trim() === '' || this.taskError() !== null) {
      return;
    }

    if (await this.tasks.add({ title: this.name(), task: askFirstTask(this.task().trim(), this.asking()), attempts: this.attempts(), startAt: '' })) {
      this.toasts.success('Queued for later. It waits in the task queue on Worktrees.');
      this.closed.emit();
    }
  }

  protected openOnForge(): void {

    void this.backend.openUrl(this.issue().url).catch(() => undefined);
  }
}
