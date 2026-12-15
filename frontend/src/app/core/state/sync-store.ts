import { DestroyRef, Injectable, computed, inject, signal } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Backend, BackendEvent, Operation, PullOutcome, PullStrategy, SubmoduleRequest, SubtreeRequest, SyncOperation, SyncProgress } from '../wails/backend';
import { ChangesStore } from './changes-store';
import { RepositoryActivityStore } from './repository-activity-store';
import { RepositoryStore } from './repository-store';
import { StashStore } from './stash-store';

/** Hoe de laatste synchronisatie begon: wat, wanneer, en bij een push wat er meeging en waarheen. */
export interface SyncStart {
  operation: SyncOperation;
  /** Tijdstip in ms. */
  at: number;
  ahead: number;
  upstream: string;
}

/** Wat een afgeronde synchronisatie opleverde, voor een korte melding. */
export type SyncResult = { operation: SyncOperation; outcome: PullOutcome | 'done' };

/**
 * Ophalen, pullen en pushen van de geopende repository. Er loopt er hoogstens één tegelijk; die
 * is te annuleren, en de voortgang komt binnen via `sync:progress`.
 */
@Injectable({ providedIn: 'root' })
export class SyncStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly changes = inject(ChangesStore);
  private readonly stash = inject(StashStore);
  private readonly activity = inject(RepositoryActivityStore);

  private readonly runningState = signal<SyncOperation | null>(null);
  private readonly progressState = signal<SyncProgress | null>(null);
  private readonly errorState = signal<AppError | null>(null);
  private readonly resultState = signal<SyncResult | null>(null);
  private readonly startState = signal<SyncStart | null>(null);

  private current: Operation<unknown> | null = null;
  /** De laatste fetch, pull of push met de repository waarvoor hij startte, om na bijvoorbeeld opnieuw aanmelden te herhalen. */
  private last: { root: string; run: () => Promise<unknown> } | null = null;

  /** De lopende operatie, of `null`. */
  readonly running = this.runningState.asReadonly();
  /** De laatste voortgangsmelding van de lopende operatie. */
  readonly progress = this.progressState.asReadonly();
  readonly error = this.errorState.asReadonly();
  /** De uitkomst van de laatste geslaagde operatie. */
  readonly result = this.resultState.asReadonly();
  /** Hoe de laatste begon; blijft staan na afloop, voor "Pushed 4 commits" en "Push failed". */
  readonly started = this.startState.asReadonly();
  readonly busy = computed(() => this.runningState() !== null);

  constructor() {

    const stopListening = this.backend.on(BackendEvent.SyncProgress, (progress) => {
      if (progress.root === this.repositories.repository()?.root && progress.operation === this.runningState()) {
        this.progressState.set(progress);
      }
    });

    inject(DestroyRef).onDestroy(stopListening);
  }

  /** Haalt alle remotes op. */
  fetch(): Promise<boolean> {

    this.last = this.withRoot(() => this.fetch());

    return this.run(SyncOperation.SyncFetch, (root) => this.backend.fetch(root), () => 'done');
  }

  /** Haalt bij een shallow clone `depth` commits meer historie op, of met 0 alles. */
  deepen(depth: number): Promise<boolean> {

    this.last = this.withRoot(() => this.deepen(depth));

    return this.run(SyncOperation.SyncFetch, (root) => this.backend.deepen(root, depth), () => 'done');
  }

  /** Haalt één remote op; zijn remote branches die op de server weg zijn, gaan hier ook weg. */
  fetchRemote(remote: string): Promise<boolean> {

    this.last = this.withRoot(() => this.fetchRemote(remote));

    return this.run(SyncOperation.SyncFetch, (root) => this.backend.fetchRemote(root, remote), () => 'done');
  }

  /**
   * Pullt de huidige branch.
   *
   * @returns `needs_strategy` als de branches uit elkaar gelopen zijn en pull.rebase niet
   * ingesteld is; vraag dan merge of rebase, en roep pull opnieuw aan met die keuze.
   */
  async pull(strategy: PullStrategy = PullStrategy.PullAuto, remember = false): Promise<'ok' | 'needs_strategy' | 'failed'> {

    this.last = this.withRoot(() => this.pull(strategy, remember));

    const ok = await this.run(SyncOperation.SyncPull, (root) => this.backend.pull(root, strategy, remember), (outcome) => outcome);

    if (!ok && this.errorState()?.code === 'needs_strategy') {
      this.errorState.set(null);

      return 'needs_strategy';
    }

    if (!ok && this.errorState()?.code === 'local_changes') {
      this.stash.offer('the pull', async () => {
        if ((await this.pull(strategy, remember)) === 'ok') {
          return 'done';
        }

        return this.errorState()?.code === 'conflict' ? 'conflict' : 'failed';
      });
    }

    return ok ? 'ok' : 'failed';
  }

  /** Pusht de huidige branch; zonder upstream naar origin, die dan de upstream wordt. */
  push(): Promise<boolean> {

    this.last = this.withRoot(() => this.push());

    return this.run(SyncOperation.SyncPush, (root) => this.backend.push(root), () => 'done');
  }

  /** Pusht de huidige branch ook naar `remote`, onder dezelfde naam; de upstream blijft. */
  pushTo(remote: string): Promise<boolean> {

    this.last = this.withRoot(() => this.pushTo(remote));

    return this.run(SyncOperation.SyncPush, (root) => this.backend.pushTo(root, remote), () => 'done');
  }

  /**
   * Zet de upstream op `head`, als de remote branch nog op `expect` staat. Niet voor `retry`: na een fout is eerst een
   * nieuw voorbeeld nodig.
   */
  forcePush(head: string, expect: string): Promise<boolean> {

    this.last = null;

    return this.run(SyncOperation.SyncPush, (root) => this.backend.forcePush(root, head, expect), () => 'done');
  }

  /** Pusht de huidige branch tot en met commit `hash`; de commits erna blijven hier. */
  pushUpTo(hash: string): Promise<boolean> {

    this.last = this.withRoot(() => this.pushUpTo(hash));

    return this.run(SyncOperation.SyncPush, (root) => this.backend.pushUpTo(root, hash), () => 'done');
  }

  /**
   * Haalt de submodules op `paths` op (allemaal bij een lege lijst), initialiseert ze zo nodig en
   * zet ze op de commit die de repository vastlegt. Loopt als synchronisatie: met voortgang in de
   * balk, afbreken, en opnieuw aanmelden bij een geweigerde login.
   */
  updateSubmodules(paths: string[]): Promise<boolean> {

    this.last = this.withRoot(() => this.updateSubmodules(paths));

    return this.run(SyncOperation.SyncSubmodules, (root) => this.backend.updateSubmodules(root, paths), () => 'done');
  }

  /** Voegt een submodule toe, als synchronisatie net als `updateSubmodules`. */
  addSubmodule(request: SubmoduleRequest): Promise<boolean> {

    this.last = this.withRoot(() => this.addSubmodule(request));

    return this.run(SyncOperation.SyncSubmodules, (root) => this.backend.addSubmodule(root, request), () => 'done');
  }

  /** `git subtree` add, pull of push, met voortgang en annuleren als een synchronisatie. */
  subtree(request: SubtreeRequest): Promise<boolean> {

    this.last = this.withRoot(() => this.subtree(request));

    return this.run(SyncOperation.SyncSubtree, (root) => this.backend.subtree(root, request), () => 'done');
  }

  /** Doet de laatste fetch, pull of push nog een keer, met dezelfde keuze voor merge of rebase. */
  async retry(): Promise<void> {

    const last = this.last;

    if (last === null) {
      return;
    }

    // Een mislukte operatie van een andere tab opnieuw doen zou de nu getoonde repository pushen of pullen.
    if (last.root !== this.repositories.repository()?.root) {
      this.dismiss();

      return;
    }

    await last.run();
  }

  /** Breekt de lopende operatie af; git stopt dan ook. */
  cancel(): void {

    this.current?.cancel();
  }

  /** Verbergt fout en uitkomst. */
  dismiss(): void {

    this.errorState.set(null);
    this.resultState.set(null);
  }

  /** Bewaart `run` samen met de repository die nu actief is. */
  private withRoot(run: () => Promise<unknown>): { root: string; run: () => Promise<unknown> } | null {

    const root = this.repositories.repository()?.root;

    return root === undefined ? null : { root, run };
  }

  private async run<T>(
    operation: SyncOperation,
    start: (root: string) => Operation<T>,
    outcome: (result: T) => PullOutcome | 'done',
  ): Promise<boolean> {

    const root = this.repositories.repository()?.root;

    if (root === undefined || this.runningState() !== null) {
      return false;
    }

    const status = this.changes.status();

    this.startState.set({ operation, at: Date.now(), ahead: status?.ahead ?? 0, upstream: status?.upstream ?? '' });
    this.runningState.set(operation);
    this.progressState.set(null);
    this.errorState.set(null);
    this.resultState.set(null);

    const running = start(root);

    this.current = running;

    try {
      const result = await running.result;

      this.resultState.set({ operation, outcome: outcome(result) });

      if (operation === SyncOperation.SyncPush) {
        // De forge start de run van deze commit; de store volgt hem tot hij klaar is.
        this.activity.follow(root, this.repositories.tabs().find((tab) => tab.root === root)?.head.commit ?? '');
      }

      return true;
    } catch (error) {
      const appError = toAppError(error);

      // Zelf annuleren is geen fout om te melden.
      if (appError.code !== 'cancelled') {
        this.errorState.set(appError);
      }

      return false;
    } finally {
      this.current = null;
      this.runningState.set(null);
      this.progressState.set(null);
      // Ahead/behind en de bestanden kunnen veranderd zijn; wie hierna de status leest (zoals de
      // vraag merge of rebase), moet de nieuwe zien.
      await this.changes.refresh();
    }
  }
}
