import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, effect, inject, input, output, untracked } from '@angular/core';

import { StartDraftStore } from '../../core/state/start-draft-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { listText } from '../../shared/format';
import { confirm } from '../../shared/ui/confirm-dialog';
import { TaskPlanner } from './task-planner';
import { agentTask, placingNotes, waveGroups } from './task-waves-text';
import { AssistantStore } from '../../core/state/assistant-store';

/**
 * Het voorstel van taken uit een spec, in golven zonder overlap (ROADMAP 101). "Use as task" zet een
 * opdracht in het vak erboven; starten doe je daar zelf.
 */
@Component({
  selector: 'app-task-waves',
  template: `
    @if (planning() || proposal()) {
      <section class="waves" aria-labelledby="waves-title">
        <header class="waves__head">
          <h2 id="waves-title" class="waves__title">Tasks from the spec</h2>
          @if (planning()) {
            <span class="waves__hint" role="status">{{ ai.heavyLabel() }} is splitting the spec…</span>
            <button type="button" class="quiet" (click)="planner.stop(root())">Stop</button>
          } @else {
            <button type="button" class="quiet" (click)="discard()">Discard</button>
          }
        </header>

        @if (proposal(); as current) {
          <p class="waves__hint">
            The files are what the AI expects, not a guarantee. Tasks in one wave expect no file in common; start the next wave after the earlier work is merged.
            Nothing starts by itself.
          </p>

          @if (current.plan === null) {
            <p class="waves__hint">The tasks are not grouped yet. <button type="button" class="quiet" (click)="planner.group(root())">Group them</button></p>
          }

          @for (group of groups(); track group.title) {
            <h3 class="waves__wave">{{ group.title }}</h3>
            <ul class="waves__list">
              @for (number of group.numbers; track number) {
                <li class="waves__task">
                  <div class="waves__row">
                    <strong class="waves__name">{{ number }}. {{ current.tasks[number - 1].title }}</strong>
                    @if (current.taken.includes(number)) {
                      <span class="waves__hint">Put in the box</span>
                    }
                    <button type="button" class="quiet" [attr.aria-label]="'Use task ' + number" (click)="use(number)">Use as task</button>
                  </div>

                  @if (current.tasks[number - 1].after.length > 0) {
                    <p class="waves__hint">After {{ listText(texts(current.tasks[number - 1].after)) }}</p>
                  }

                  @if (current.plan?.tasks?.[number - 1]; as placing) {
                    @for (note of notes(placing); track note) {
                      <p class="waves__warning">{{ note }}</p>
                    }
                    <ul class="waves__files">
                      @for (file of placing.files; track $index) {
                        <li>
                          <span class="mono">{{ file.path }}</span>
                          <span class="waves__hint">{{ !file.valid ? 'not a usable path' : file.kind === '' ? 'does not exist yet' : file.kind + ' exists' }}</span>
                          @if (file.agents.length > 0) {
                            <span class="waves__warning">Already changed by agent {{ listText(file.agents) }}</span>
                          }
                        </li>
                      }
                    </ul>
                  }

                  <details>
                    <summary>Instruction</summary>
                    <p class="waves__instruction">{{ current.tasks[number - 1].task }}</p>
                  </details>
                </li>
              }
            </ul>
          }
        }
      </section>
    }
  `,
  styleUrl: './task-waves.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class TaskWaves {

  readonly root = input.required<string>();
  /** De opdracht die de gebruiker wil starten. */
  readonly take = output<{ number: number; task: string }>();

  /** Wie het zware werk doet, voor de naam op knoppen en in uitleg. */
  protected readonly ai = inject(AssistantStore);
  private readonly drafts = inject(StartDraftStore);
  private readonly worktrees = inject(WorktreeStore);
  private readonly dialog = inject(Dialog);
  protected readonly planner = inject(TaskPlanner);
  protected readonly listText = listText;
  protected readonly notes = placingNotes;

  private readonly draft = computed(() => this.drafts.of(this.root()));
  protected readonly proposal = computed(() => this.draft().proposal());
  protected readonly planning = computed(() => this.draft().planning());
  protected readonly groups = computed(() => {
    const current = this.proposal();

    if (current === null) {
      return [];
    }

    return current.plan === null ? [{ title: 'Tasks', numbers: current.tasks.map((_, index) => index + 1) }] : waveGroups(current.plan);
  });
  /** Verandert als een agent erbij komt of ander werk heeft; dan kloppen de waarschuwingen niet meer. */
  private readonly agentWork = computed(() =>
    this.worktrees.worktrees().filter((item) => item.agent).map((item) => `${item.path} ${item.head} ${item.changed}`).join('\n'),
  );


  constructor() {

    effect(() => {
      const root = this.root();

      this.agentWork();
      untracked(() => void this.planner.group(root));
    });
  }

  protected texts(numbers: number[]): string[] {

    return numbers.map((number) => `task ${number}`);
  }

  protected use(number: number): void {

    const current = this.proposal();

    if (current !== null) {
      this.take.emit({ number, task: agentTask(current.tasks[number - 1], current.plan?.tasks[number - 1]) });
    }
  }

  protected async discard(): Promise<void> {

    const draft = this.draft();

    if (await confirm(this.dialog, { title: 'Discard these tasks?', message: 'Getting them back means asking again.', confirm: 'Discard', danger: true })) {
      draft.proposal.set(null);
    }
  }
}
