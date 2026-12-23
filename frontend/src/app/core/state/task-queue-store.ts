import { Injectable, inject } from '@angular/core';

import { Backend, QueuedTask, StartedTask, TaskInput } from '../wails/backend';
import { ActionState } from './action-state';
import { RepositoryStore } from './repository-store';
import { RepositoryResource } from './repository-resource';
import { ToastStore } from './toast-store';

/**
 * De taakrij (ROADMAP 43): opdrachten voor agents die klaarstaan, per repository, in de instellingen
 * van de app. Een taak is een plan, geen proces: hij is te herordenen, aan te passen, te schrappen of
 * nu te starten. De eerstvolgende staat bovenaan.
 */
@Injectable({ providedIn: 'root' })
export class TaskQueueStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  private readonly root = this.repositories.root;
  private readonly queue = new RepositoryResource<QueuedTask[]>(this.root, (root) => this.backend.taskQueue(root), []);
  /** Starten of wijzigen; een fout wordt een toast, daarna laadt de lijst opnieuw. */
  private readonly action = ActionState.toasting(inject(ToastStore));

  /** De taken, de eerstvolgende eerst. */
  readonly tasks = this.queue.value;
  /** Er loopt een wijziging van de rij. */
  readonly busy = this.action.busy;
  /** Waarom de rij niet laadde; een taak starten of wijzigen die mislukt, komt als toast. */
  readonly error = this.queue.error;

  /** Haalt de rij opnieuw op. */
  load(): Promise<void> {

    return this.queue.reload();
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

    if (root === null || this.busy()) {
      return null;
    }

    const result = await this.action.run(() => this.backend.startQueuedTask(root, task.id), { after: () => this.load() });

    return result.ok ? result.value : null;
  }

  /** Sluit de melding dat de rij niet laadde. */
  dismissError(): void {

    this.queue.clearError();
  }

  private async change(action: (root: string) => Promise<void>): Promise<boolean> {

    const root = this.root();

    if (root === null || this.busy()) {
      return false;
    }

    const result = await this.action.run(() => action(root), { after: () => this.load() });

    return result.ok;
  }
}
