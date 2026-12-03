import { Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Backend, QueuedTask, StartedTask, TaskInput } from '../wails/backend';
import { Latest } from './latest';
import { RepositoryStore } from './repository-store';
import { ToastStore } from './toast-store';

/**
 * De taakrij (ROADMAP 43): opdrachten voor agents die klaarstaan, per repository, in de instellingen
 * van de app. Een taak is een plan, geen proces: hij is te herordenen, aan te passen, te schrappen of
 * nu te starten. De eerstvolgende staat bovenaan.
 */
@Injectable({ providedIn: 'root' })
export class TaskQueueStore {

  private readonly backend = inject(Backend);
  private readonly toasts = inject(ToastStore);
  private readonly repositories = inject(RepositoryStore);

  private readonly tasksState = signal<QueuedTask[]>([]);
  private readonly busyState = signal(false);
  private readonly errorState = signal<AppError | null>(null);
  private readonly root = computed(() => this.repositories.repository()?.root ?? null);
  private readonly request = new Latest();

  /** De taken, de eerstvolgende eerst. */
  readonly tasks = this.tasksState.asReadonly();
  /** Er loopt een wijziging van de rij. */
  readonly busy = this.busyState.asReadonly();
  /** Waarom de rij niet laadde; een taak starten of wijzigen die mislukt, komt als toast. */
  readonly error = this.errorState.asReadonly();

  constructor() {

    effect(() => {
      this.root();
      untracked(() => {
        this.tasksState.set([]);
        this.errorState.set(null);
        void this.load();
      });
    });
  }

  /** Haalt de rij opnieuw op. */
  async load(): Promise<void> {

    const root = this.root();
    const isCurrent = this.request.next();

    if (root === null) {
      return;
    }

    try {
      const tasks = await this.backend.taskQueue(root);

      if (isCurrent()) {
        this.tasksState.set(tasks);
        this.errorState.set(null);
      }
    } catch (error) {
      if (isCurrent()) {
        this.errorState.set(toAppError(error));
      }
    }
  }

  /** Zet een taak onderaan de rij. Geeft of het lukte. */
  add(input: TaskInput): Promise<boolean> {

    return this.change((root) => this.backend.addTask(root, input).then(() => undefined));
  }

  /** Past een taak aan. */
  edit(task: QueuedTask, input: TaskInput): Promise<boolean> {

    return this.change((root) => this.backend.editTask(root, task.id, input));
  }

  /** Schrapt een taak. */
  remove(task: QueuedTask): Promise<boolean> {

    return this.change((root) => this.backend.removeTask(root, task.id));
  }

  /** Verschuift een taak een plaats naar voren (`-1`) of achteren (`1`). */
  move(task: QueuedTask, offset: number): Promise<boolean> {

    return this.change((root) => this.backend.moveTask(root, task.id, offset));
  }

  /**
   * Maakt de agent-worktrees voor een taak en haalt hem uit de rij. `null` als het niet lukte (bijvoorbeeld
   * omdat de naam al bestaat): de taak blijft dan staan, met de reden in een toast.
   */
  async start(task: QueuedTask): Promise<StartedTask | null> {

    const root = this.root();

    if (root === null || this.busyState()) {
      return null;
    }

    this.busyState.set(true);

    try {
      return await this.backend.startQueuedTask(root, task.id);
    } catch (error) {
      this.toasts.failure(error);

      return null;
    } finally {
      this.busyState.set(false);
      await this.load();
    }
  }

  /** Sluit de melding dat de rij niet laadde. */
  dismissError(): void {

    this.errorState.set(null);
  }

  private async change(action: (root: string) => Promise<void>): Promise<boolean> {

    const root = this.root();

    if (root === null || this.busyState()) {
      return false;
    }

    this.busyState.set(true);

    try {
      await action(root);

      return true;
    } catch (error) {
      this.toasts.failure(error);

      return false;
    } finally {
      this.busyState.set(false);
      await this.load();
    }
  }
}
