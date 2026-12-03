import { Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Backend, RemovedRoutine, RoutineInfo, RoutineList, RoutineSchedule, StartedTask } from '../wails/backend';
import { Latest } from './latest';
import { RepositoryStore } from './repository-store';
import { ToastStore } from './toast-store';

/**
 * De routines per repository (docs/ONTWIKKELEN.md, 80): opdrachten voor achtergrond-agents die
 * alleen een branch voorstellen. De backend houdt bij wanneer een routine kan starten en pauzeert hem
 * na drie afwijzingen; deze store toont dat en stuurt de knoppen door.
 */
@Injectable({ providedIn: 'root' })
export class RoutineStore {

  private readonly backend = inject(Backend);
  private readonly toasts = inject(ToastStore);
  private readonly repositories = inject(RepositoryStore);

  private readonly listState = signal<RoutineList | null>(null);
  private readonly busyState = signal(false);
  private readonly errorState = signal<AppError | null>(null);
  private readonly root = computed(() => this.repositories.repository()?.root ?? null);
  private readonly request = new Latest();

  /** De routines en hun grens; `null` zolang ze niet zijn opgehaald. */
  readonly list = this.listState.asReadonly();
  /** Er loopt een wijziging. */
  readonly busy = this.busyState.asReadonly();
  /** Waarom de lijst niet laadde; een routine starten of wijzigen die mislukt, komt als toast. */
  readonly error = this.errorState.asReadonly();

  constructor() {

    effect(() => {
      this.root();
      untracked(() => {
        this.listState.set(null);
        this.errorState.set(null);
        void this.load();
      });
    });
  }

  /** Haalt de routines opnieuw op. */
  async load(): Promise<void> {

    const root = this.root();
    const isCurrent = this.request.next();

    if (root === null) {
      return;
    }

    try {
      const list = await this.backend.routines(root);

      if (isCurrent()) {
        this.listState.set(list);
        this.errorState.set(null);
      }
    } catch (error) {
      if (isCurrent()) {
        this.errorState.set(toAppError(error));
      }
    }
  }

  /** Maakt de worktree voor een routine. `null` als het niet lukte; de reden staat dan in een toast. */
  async run(routine: RoutineInfo): Promise<StartedTask | null> {

    const root = this.root();

    if (root === null || this.busyState()) {
      return null;
    }

    this.busyState.set(true);

    try {
      return await this.backend.runRoutine(root, routine.id);
    } catch (error) {
      this.toasts.failure(error);

      return null;
    } finally {
      this.busyState.set(false);
      await this.load();
    }
  }

  /** Past de titel en de opdracht van een routine aan. */
  edit(routine: RoutineInfo, title: string, task: string): Promise<boolean> {

    return this.change((root) => this.backend.editRoutine(root, routine.id, title, task));
  }

  /** Pauzeert een routine. */
  pause(routine: RoutineInfo): Promise<boolean> {

    return this.change((root) => this.backend.pauseRoutine(root, routine.id));
  }

  /** Hervat een routine. */
  resume(routine: RoutineInfo): Promise<boolean> {

    return this.change((root) => this.backend.resumeRoutine(root, routine.id));
  }

  /** Voegt een eigen routine toe. */
  add(title: string, task: string, schedule: RoutineSchedule): Promise<boolean> {

    return this.change(async (root) => {
      await this.backend.addRoutine(root, title, task, schedule);
    });
  }

  /** Schrapt een routine; een ingebouwde is terug te zetten. */
  remove(routine: RoutineInfo): Promise<boolean> {

    return this.change((root) => this.backend.removeRoutine(root, routine.id));
  }

  /** Zet een geschrapte ingebouwde routine terug. */
  restore(routine: RemovedRoutine): Promise<boolean> {

    return this.change((root) => this.backend.restoreRoutine(root, routine.id));
  }

  /** Stelt het ritme van een routine in. */
  setSchedule(routine: RoutineInfo, schedule: RoutineSchedule): Promise<boolean> {

    return this.change((root) => this.backend.setRoutineSchedule(root, routine.id, schedule));
  }

  /** Stelt in hoeveel open routine-branches de repository hoogstens heeft. */
  setLimit(limit: number): Promise<boolean> {

    return this.change((root) => this.backend.setRoutineLimit(root, limit));
  }

  /** Sluit de foutmelding. */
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
