import { DestroyRef, Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { Poller } from './poller';
import { Backend, BisectRepro } from '../wails/backend';
import { ActionState } from './action-state';
import { Latest } from './latest';
import { RepositoryStore } from './repository-store';

/** Hoe vaak de stand van een lopende zoektocht wordt opgevraagd, in milliseconden. */
const POLL_MS = 1000;

/**
 * De bisect met een reproductie (`BisectReproService` in Go): een script van de gebruiker dat
 * `git bisect run` in een wegwerp-worktree laat zoeken. De werkmap van de gebruiker en zijn eigen
 * bisect blijven buiten beeld, dus deze store staat los van `BisectStore`.
 *
 * De backend meldt geen events: zolang de zoektocht loopt, vraagt de store zijn stand elke seconde op.
 */
@Injectable({ providedIn: 'root' })
export class ReproStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  private readonly loaded = signal<BisectRepro | null>(null);
  private readonly action = new ActionState();
  private readonly request = new Latest();
  private readonly root = computed(() => this.repositories.repository()?.root ?? null);

  /** De zoektocht die loopt of het laatst liep; `null` als er geen is. */
  readonly repro = this.loaded.asReadonly();
  /** Of de zoektocht nu loopt. */
  readonly running = computed(() => this.loaded()?.running === true);
  /** Of er een actie loopt, zoals starten of afbreken. */
  readonly busy = this.action.busy;
  /** Waarom de laatste actie mislukte. */
  readonly error = this.action.error;

  constructor() {

    let lastRoot = untracked(this.root);

    effect(() => {
      const root = this.root();

      if (root !== lastRoot) {
        lastRoot = root;
        untracked(() => {
          this.request.invalidate();
          this.action.reset();
          this.loaded.set(null);
          void this.load();
        });
      }
    });

    // Zolang de zoektocht loopt, de stand opvragen.
    const poll = new Poller();

    effect(() => {
      if (this.running()) {
        untracked(() => poll.every(POLL_MS, () => this.load()));
      } else {
        poll.stop();
      }
    });

    inject(DestroyRef).onDestroy(() => this.request.invalidate());
  }

  /** Laadt de stand opnieuw. */
  async load(): Promise<void> {

    const root = this.root();

    if (root === null) {
      return;
    }

    const isCurrent = this.request.next();

    try {
      const repro = await this.backend.reproStatus(root);

      if (isCurrent()) {
        this.loaded.set(repro);
      }
    } catch {
      // De volgende poging probeert het opnieuw.
    }
  }

  /** Begint de zoektocht; `bad` leeg is HEAD. De gebruiker bevestigde het script al. */
  start(script: string, bad: string, good: string, keep: boolean): Promise<boolean> {

    return this.act((root) => this.backend.runRepro(root, script, bad.trim(), good.trim(), true, keep));
  }

  /** Breekt de zoektocht af. */
  cancel(): Promise<boolean> {

    return this.act((root) => this.backend.cancelRepro(root));
  }

  /** Vergeet de uitkomst van de laatste zoektocht. */
  dismiss(): Promise<boolean> {

    return this.act((root) => this.backend.dismissRepro(root));
  }

  /** Verbergt de fout van de laatste actie. */
  dismissError(): void {

    this.action.clear();
  }

  private async act(task: (root: string) => Promise<void>): Promise<boolean> {

    const root = this.root();

    if (root === null || this.action.busy()) {
      return false;
    }

    const result = await this.action.run(() => task(root), { after: () => this.load() });

    return result.ok;
  }
}
