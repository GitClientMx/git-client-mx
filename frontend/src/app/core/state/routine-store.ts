import { DestroyRef, Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { Backend, BackendEvent, RemovedRoutine, RoutineInfo, RoutineList, RoutineSchedule, StartedTask } from '../wails/backend';
import { RepositoryStore } from './repository-store';
import { Resource } from './resource';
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

  private readonly routines = new Resource<RoutineList | null>(null);
  private readonly busyState = signal(false);
  private readonly root = computed(() => this.repositories.repository()?.root ?? null);

  /** De routines en hun grens; `null` zolang ze niet zijn opgehaald. */
  readonly list = this.routines.value;
  /** Er loopt een wijziging. */
  readonly busy = this.busyState.asReadonly();
  /** Waarom de lijst niet laadde; een routine starten of wijzigen die mislukt, komt als toast. */
  readonly error = this.routines.error;

  constructor() {

    effect(() => {
      this.root();
      untracked(() => {
        this.routines.reset();
        void this.load();
      });
    });

    // Een agent meldt zijn status: een routine die klaar meldde zonder commit is dan niet meer bezig, en de backend ruimt hem pas op bij het ophalen.
    const stopStatus = this.backend.on(BackendEvent.WorktreeStatus, () => void this.load());

    inject(DestroyRef).onDestroy(stopStatus);
  }

  /** Haalt de routines opnieuw op. */
  async load(): Promise<void> {

    const root = this.root();

    if (root !== null) {
      await this.routines.load(() => this.backend.routines(root));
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

  /**
   * Neemt de nieuwe standaardtekst van een ingebouwde routine over (met de aanpassingen van de gebruiker erin), of
   * laat de eigen tekst staan als `task` null is. Daarna biedt de lijst de nieuwe tekst niet meer aan.
   */
  takeNewDefault(routine: RoutineInfo, title: string, task: string | null): Promise<boolean> {

    return this.change(async (root) => {
      if (task !== null) {
        await this.backend.editRoutine(root, routine.id, title, task);
      }

      await this.backend.markRoutineDefaultSeen(root, routine.id);
    });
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

    this.routines.clearError();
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
