import { Dialog } from '@angular/cdk/dialog';
import { Injectable, inject } from '@angular/core';

import { RoutineStore } from '../../core/state/routine-store';
import { ScheduleStore } from '../../core/state/schedule-store';
import { TaskQueueStore } from '../../core/state/task-queue-store';
import { TerminalStore } from '../../core/state/terminal-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { ToastStore } from '../../core/state/toast-store';
import { askRoutine } from './routine-dialog';
import { PUBLISH_ROUTINE_ID } from './routines-text';
import { askTask } from './task-dialog';
import { QueuedTask, RoutineInfo, RoutineSchedule, StartedTask } from '../../core/wails/backend';
import { confirm } from '../../shared/ui/confirm-dialog';
import { confirmPublishByItself } from '../../shared/ui/publish-consent';

/**
 * De taakrij en de routines van de cockpit: opschrijven, aanpassen, starten en schrappen.
 */
@Injectable({ providedIn: 'root' })
export class TaskActions {

  private readonly dialog = inject(Dialog);
  private readonly store = inject(WorktreeStore);
  private readonly toasts = inject(ToastStore);
  private readonly terminals = inject(TerminalStore);
  private readonly taskQueue = inject(TaskQueueStore);
  private readonly routines = inject(RoutineStore);
  private readonly schedule = inject(ScheduleStore);

  /** Zet een opdracht onderaan de taakrij; er start niets. */
  async queueTask(): Promise<void> {

    const choice = await askTask(this.dialog);

    if (choice !== null && (await this.taskQueue.add(choice))) {
      this.toasts.success(`Queued "${choice.title}". Start it from the task queue when you are ready.`);
    }
  }

  /** Past een taak in de rij aan. */
  async editTask(task: QueuedTask): Promise<void> {

    const choice = await askTask(this.dialog, { title: task.title, task: task.task, attempts: task.attempts, startAt: task.startAt });

    if (choice !== null) {
      await this.taskQueue.edit(task, choice);
    }
  }

  /**
   * Start een taak uit de rij: maakt de agent-worktrees, haalt de taak uit de rij en begint Claude Code
   * erin, in het terminalpaneel, zoals New agent met "in the app". Mislukt het maken (bijvoorbeeld door
   * een naam die al bestaat), dan blijft de taak staan.
   */
  async startQueued(task: QueuedTask): Promise<void> {

    const started = await this.taskQueue.start(task);

    if (started !== null) {
      await this.openStarted(started);
    }
  }

  /**
   * Draait een routine (80): maakt zijn worktree en begint Claude Code erin, zoals bij een taak uit de rij.
   * De agent mag alleen een branch voorstellen; die komt in de merge-wachtrij als hij klaar meldt.
   */
  async runRoutine(routine: RoutineInfo): Promise<boolean> {

    const started = await this.routines.run(routine);

    if (started === null) {
      return false;
    }

    await this.openStarted(started);

    return true;
  }

  /** Past de titel, de opdracht en het ritme van een routine aan. Een ritme voor de publiceerroutine vraagt eerst een bevestiging. */
  async editRoutine(routine: RoutineInfo): Promise<void> {

    const pushes = routine.builtin && routine.id === PUBLISH_ROUTINE_ID;
    const initial = { title: routine.title, task: routine.task, schedule: routine.schedule as RoutineSchedule };
    const choice = await askRoutine(this.dialog, initial, false, pushes);

    if (choice === null || !(await this.routines.edit(routine, choice.title, choice.task)) || choice.schedule === routine.schedule) {
      return;
    }

    if (pushes && choice.schedule !== '' && !(await this.confirmUnattendedPush())) {
      return;
    }

    if (await this.routines.setSchedule(routine, choice.schedule) && pushes && choice.schedule !== '') {
      await this.schedule.allowPublishByItself();
    }
  }

  /**
   * De app heeft een nieuwe standaardtekst voor een ingebouwde routine: die opent in de routinedialoog, zodat de
   * gebruiker er eigen regels aan toevoegt voor hij hem bewaart. Afbreken laat alles zoals het was.
   */
  async reviewNewDefault(routine: RoutineInfo): Promise<void> {

    const initial = { title: routine.title, task: routine.newDefault, schedule: routine.schedule as RoutineSchedule };
    const choice = await askRoutine(this.dialog, initial, false, routine.builtin && routine.id === PUBLISH_ROUTINE_ID);

    if (choice !== null) {
      await this.routines.takeNewDefault(routine, choice.title, choice.task);
    }
  }

  /** Laat de eigen opdracht van een ingebouwde routine staan en biedt de nieuwe standaardtekst niet meer aan. */
  async keepOwnTask(routine: RoutineInfo): Promise<void> {

    await this.routines.takeNewDefault(routine, routine.title, null);
  }

  /**
   * Met een ritme pusht de publiceerroutine zonder dat de gebruiker erbij is. Zonder de keuze "Publish by itself" in
   * Instellingen start de scheduler hem niet, dus deze bevestiging zet die keuze ook aan.
   */
  private confirmUnattendedPush(): Promise<boolean> {

    return confirm(this.dialog, {
      title: 'Publish on a schedule',
      message: 'With a schedule, this routine pushes your main branch and tags to GitHub and Codeberg by itself, without asking you again. '
        + 'This also switches on "Publish by itself" in Settings, which the scheduler needs before it starts this routine.',
      confirm: 'Publish on a schedule',
      danger: true,
    });
  }

  /** Laat de publiceerroutine vanzelf starten, na dezelfde vraag als in Instellingen. */
  async allowPublishByItself(): Promise<void> {

    if (await confirmPublishByItself(this.dialog)) {
      await this.schedule.allowPublishByItself();
    }
  }

  /** Voegt een eigen routine toe. */
  async addRoutine(): Promise<void> {

    const choice = await askRoutine(this.dialog, { title: '', task: '', schedule: '' }, true);

    if (choice !== null) {
      await this.routines.add(choice.title, choice.task, choice.schedule);
    }
  }

  /** Schrapt een routine, na een vraag; een ingebouwde is later terug te zetten. */
  async removeRoutine(routine: RoutineInfo): Promise<void> {

    const ok = await confirm(this.dialog, {
      title: 'Remove routine',
      message: `Remove "${routine.title}"? Its earlier branches stay as they are.${routine.builtin ? ' You can add it back later.' : ''}`,
      confirm: 'Remove',
      danger: true,
    });

    if (ok) {
      await this.routines.remove(routine);
    }
  }

  /** Selecteert de nieuwe worktrees van een gestarte taak of routine en begint Claude Code erin, in het terminalpaneel. */
  private async openStarted(started: StartedTask): Promise<void> {

    await this.store.load(true);

    const created = started.paths.map((path) => this.store.worktrees().find((worktree) => worktree.path === path)).filter((worktree) => worktree !== undefined);

    if (started.paths.length === 1) {
      this.store.select(started.paths[0]);
    } else {
      this.store.selectGroup(started.name);
    }

    for (const terminal of await this.store.startAgents(created, started.task, true)) {
      this.terminals.add(terminal);
    }
  }
}
