import { DestroyRef, Injectable, computed, inject } from '@angular/core';

import { Backend, GoldenCandidate, GoldenRun, GoldenRunState, GoldenSet, GoldenTaskInfo } from '../wails/backend';
import { ActionState } from './action-state';
import { onRepositoryChange } from './on-repository-change';
import { RepositoryStore } from './repository-store';
import { Resource } from './resource';
import { TerminalStore } from './terminal-store';
import { ToastStore } from './toast-store';
import { WorktreeStore } from './worktree-store';

/**
 * De herhaalset (`GoldenService` in Go): afgeronde taken die goed afliepen, en de uitslagen van elke keer dat de app ze opnieuw
 * door wegwerp-agents liet doen. De store haalt de set en de stand van de run op, markeert en haalt taken weg, en start een run:
 * Go maakt de worktrees, deze store start Claude Code in elk ervan (zoals bij de tegenspeler).
 */
@Injectable({ providedIn: 'root' })
export class GoldenStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly worktrees = inject(WorktreeStore);
  private readonly terminals = inject(TerminalStore);
  private readonly toasts = inject(ToastStore);

  private readonly setResource = new Resource<GoldenSet | null>(null);
  private readonly stateResource = new Resource<GoldenRunState | null>(null);
  private readonly action = ActionState.toasting(this.toasts);
  private readonly root = computed(() => this.repositories.repository()?.root ?? null);

  /** De taken van de set. */
  readonly tasks = computed<GoldenTaskInfo[]>(() => this.setResource.value()?.tasks ?? []);
  /** De afgeronde opdrachten die er nog bij kunnen. */
  readonly candidates = computed<GoldenCandidate[]>(() => this.setResource.value()?.candidates ?? []);
  /** De uitslagen, de nieuwste eerst. */
  readonly runs = computed<GoldenRun[]>(() => this.setResource.value()?.runs ?? []);
  /** De drempel in procenten. */
  readonly bar = computed(() => this.setResource.value()?.bar ?? 0);
  /** Waar de run nu staat; `null` zolang dat niet is opgehaald. */
  readonly run = computed<GoldenRunState | null>(() => this.stateResource.value());
  /** Of er een run bezig is: de agents werken, of wachten op een oordeel. */
  readonly running = computed(() => this.run()?.phase === 'running');
  /** Of er iets gebeurt dat de knoppen moet blokkeren. */
  readonly busy = this.action.busy;

  constructor() {

    onRepositoryChange(this.root, () => {
      this.setResource.reset();
      this.stateResource.reset();
      this.action.reset();
      void this.load();
    }, { whenOpen: () => void this.load() });

    // De meldingen van de herhalingen komen binnen als worktree-meldingen; een run die klaar is, geeft een nieuwe uitslag.
    const stop = this.backend.onWorktreeStatus(() => {
      if (this.run()?.phase === 'running') {
        void this.load();
      }
    });

    inject(DestroyRef).onDestroy(stop);
  }

  /** Haalt de set en de stand van de run opnieuw op; een fout laat de oude stand staan. */
  async load(): Promise<void> {

    const root = this.root();

    if (root === null) {
      return;
    }

    await Promise.all([
      this.setResource.load(() => this.backend.golden(root)),
      this.stateResource.load(() => this.backend.goldenState(root)),
    ]);
  }

  /** Zet een opdracht uit de promptbibliotheek in de set. */
  async mark(candidate: GoldenCandidate): Promise<boolean> {

    return this.change((root) => this.backend.markGolden(root, candidate.promptId));
  }

  /** Haalt een taak uit de set; de uitslagen van eerdere runs blijven staan. */
  async unmark(task: GoldenTaskInfo): Promise<boolean> {

    return this.change((root) => this.backend.unmarkGolden(root, task.id));
  }

  /** Bewaart de drempel in procenten. */
  async setBar(bar: number): Promise<boolean> {

    return this.change((root) => this.backend.setGoldenBar(root, bar));
  }

  /**
   * Start een run: Go maakt per taak een wegwerp-worktree vanaf zijn beginstand, en geeft de opdrachten; hier start Claude Code in
   * elk ervan, in het terminalpaneel. `cause` is waarom de set draait, voor in de uitslag.
   */
  async start(cause: string): Promise<boolean> {

    const root = this.root();

    if (root === null || this.action.busy()) {
      return false;
    }

    const result = await this.action.run(async () => {
      const started = await this.backend.startGolden(root, cause);

      await this.worktrees.load(true);

      for (const item of started) {
        const created = this.worktrees.worktrees().filter((worktree) => item.paths.includes(worktree.path));

        for (const terminal of await this.worktrees.startAgents(created, item.task, true)) {
          this.terminals.add(terminal);
        }
      }
    }, { after: () => this.load() });

    return result.ok;
  }

  /** Oordeelt nu over wat de herhalingen brachten, zonder op hun done-melding te wachten. */
  async finish(): Promise<boolean> {

    return this.change((root) => this.backend.finishGolden(root).then(() => undefined));
  }

  /** Stopt de run en ruimt alles op, zonder uitslag. */
  async discard(): Promise<boolean> {

    return this.change((root) => this.backend.discardGolden(root));
  }

  /** Voert een wijziging uit en leest daarna de set en de stand opnieuw. */
  private async change(work: (root: string) => Promise<void>): Promise<boolean> {

    const root = this.root();

    if (root === null || this.action.busy()) {
      return false;
    }

    const result = await this.action.run(() => work(root), { after: () => this.load() });

    return result.ok;
  }
}
