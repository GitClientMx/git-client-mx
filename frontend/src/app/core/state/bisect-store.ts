import { DestroyRef, Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { Backend, BackendEvent, BisectPhase, BisectState, BisectVerdict, OperationKind } from '../wails/backend';
import { ActionState } from './action-state';
import { ChangesStore } from './changes-store';
import { Latest } from './latest';
import { OperationStore } from './operation-store';
import { RepositoryStore } from './repository-store';

/** Wat een commit in Historie is tijdens een bisect. */
export type BisectMarkKind = 'bad' | 'good' | 'skip' | 'current' | 'first-bad' | 'candidate';

/** De markering van een commit in Historie: de soort, en het woord erbij (met de termen van de bisect). */
export interface BisectMark {
  kind: BisectMarkKind;
  text: string;
}

/**
 * De bisect van de repository (`BisectService` in Go): een foute en een goede commit, en dan per
 * stap good, bad of skip, met de hand of met het testcommando, tot de eerste foute commit
 * gevonden is.
 *
 * Dat er een bisect loopt, komt uit de status (OperationStore), net als bij een merge: zo ziet de
 * app ook een bisect die in de terminal begon. De rest (welke commits gemarkeerd zijn, hoeveel
 * stappen er nog zijn) laadt deze store als die status verandert. De automatische bisect meldt
 * zijn voortgang zelf (`bisect:run-changed`).
 */
@Injectable({ providedIn: 'root' })
export class BisectStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly operations = inject(OperationStore);
  private readonly changes = inject(ChangesStore);

  private readonly loaded = signal<BisectState | null>(null);
  private readonly savedLog = signal(false);
  private readonly action = new ActionState();
  private readonly request = new Latest();
  private readonly root = computed(() => this.repositories.repository()?.root ?? null);

  /** Of er een bisect loopt. */
  readonly active = computed(() => this.operations.operation()?.kind === OperationKind.OperationBisect);
  /** De stand van de bisect; `null` zonder bisect, of zolang hij nog niet geladen is. */
  readonly state = computed(() => (this.active() ? this.loaded() : null));
  /** De automatische bisect die loopt of het laatst liep. */
  readonly run = computed(() => this.state()?.run ?? null);
  /** Of de automatische bisect nu loopt. */
  readonly running = computed(() => this.run()?.running === true);
  /** Of er een actie loopt, zoals markeren of stoppen. */
  readonly busy = this.action.busy;
  /** Waarom de laatste actie mislukte. */
  readonly error = this.action.error;
  /** Het woord voor goed, met een hoofdletter: Good, of een eigen term uit de terminal. */
  readonly goodLabel = computed(() => capitalize(this.state()?.termGood || 'good'));
  /** Het woord voor fout, met een hoofdletter: Bad, of een eigen term. */
  readonly badLabel = computed(() => capitalize(this.state()?.termBad || 'bad'));

  /** Of er een gestopte bisect is waarvan het logboek bewaard bleef, en `replay` hem dus kan hervatten. */
  readonly canReplay = computed(() => !this.active() && this.savedLog());

  /** Per commit-hash wat hij in de bisect is, voor de markeringen in Historie. */
  readonly marks = computed<Partial<Record<string, BisectMark>>>(() => {
    const state = this.state();
    const marks: Partial<Record<string, BisectMark>> = {};

    if (state === null) {
      return marks;
    }

    state.good.forEach((hash) => (marks[hash] = { kind: 'good', text: state.termGood }));
    state.skipped.forEach((hash) => (marks[hash] = { kind: 'skip', text: 'skipped' }));

    if (state.bad !== '') {
      marks[state.bad] = { kind: 'bad', text: state.termBad };
    }

    switch (state.phase) {
      case BisectPhase.BisectTesting:
        marks[state.current.hash] = { kind: 'current', text: 'testing' };
        break;
      case BisectPhase.BisectFound:
        marks[state.firstBad.hash] = { kind: 'first-bad', text: `first ${state.termBad}` };
        break;
      case BisectPhase.BisectOnlySkipped:
        state.candidates.forEach((commit) => (marks[commit.hash] = { kind: 'candidate', text: `maybe first ${state.termBad}` }));
        break;
    }

    return marks;
  });

  constructor() {

    // Een fout van de vorige repository zegt hier niets.
    effect(() => {
      this.root();
      untracked(() => this.action.reset());
    });

    // Elke nieuwe status: een stap in de app of in de terminal verandert HEAD of de refs.
    effect(() => {
      const bisecting = this.active();

      this.operations.operation();
      this.root();
      untracked(() => {
        if (bisecting) {
          void this.load();
        } else {
          this.request.invalidate();
          this.loaded.set(null);
          void this.refreshSaved();
        }
      });
    });

    // Hoeveel stappen van de lus al een oordeel hadden: bij een nieuw oordeel verschoof git.
    let judged = 0;
    const stop = this.backend.on(BackendEvent.BisectRunChanged, ({ root, run }) => {
      if (root !== this.root()) {
        return;
      }

      this.loaded.update((state) => (state === null ? state : { ...state, run }));

      // Na elk oordeel en na de laatste stap: de stand van git, met de nieuwe markeringen. De
      // status ziet dat ook, maar pas na de vertraging van de watcher.
      const now = run.steps.filter((step) => step.verdict !== BisectVerdict.$zero).length;

      if (now !== judged || !run.running) {
        judged = now;
        void this.load();
      }
    });

    inject(DestroyRef).onDestroy(stop);
  }

  /** Laadt de stand van de bisect opnieuw. */
  async load(): Promise<void> {

    const root = this.root();

    if (root === null) {
      return;
    }

    const isCurrent = this.request.next();

    try {
      const state = await this.backend.bisectState(root);

      if (isCurrent()) {
        this.loaded.set(state);
      }
    } catch {
      // De status ververst zich bij de volgende verandering; dan probeert de store het opnieuw.
    }
  }

  /**
   * Begint een bisect met deze commit als fout of goed. `other` is de andere kant (een hash,
   * branch of tag), of leeg om die later in Historie te markeren.
   */
  start(verdict: BisectVerdict.BisectBad | BisectVerdict.BisectGood, hash: string, other: string): Promise<boolean> {

    const bad = verdict === BisectVerdict.BisectBad ? hash : other.trim();
    const good = verdict === BisectVerdict.BisectGood ? hash : other.trim();

    return this.act((root) => this.backend.startBisect(root, bad, good));
  }

  /** Geeft een commit een oordeel; meestal de commit die getest wordt. */
  mark(verdict: BisectVerdict, hash: string): Promise<boolean> {

    return this.act((root) => this.backend.markBisect(root, verdict, hash));
  }

  /** Start de automatische bisect met het testcommando van de repository. */
  runTests(): Promise<boolean> {

    return this.act((root) => this.backend.runBisect(root));
  }

  /** Bewaart het testcommando van de repository (dat van de merge-wachtrij) en start daarmee. */
  runWith(command: string): Promise<boolean> {

    return this.act(async (root) => {
      await this.backend.setTestCommand(root, command.trim());
      await this.backend.runBisect(root);
    });
  }

  /** Breekt de automatische bisect af; de bisect zelf loopt door. */
  cancelRun(): Promise<boolean> {

    return this.act((root) => this.backend.cancelBisectRun(root));
  }

  /** Stopt de bisect: terug naar de branch of commit waar hij begon. */
  stop(): Promise<boolean> {

    return this.act((root) => this.backend.stopBisect(root));
  }

  /** Speelt het bewaarde logboek van de laatste gestopte bisect opnieuw af. */
  replay(): Promise<boolean> {

    return this.act((root) => this.backend.replayBisect(root));
  }

  /** Het logboek van de bisect (`git bisect log`); `null` als het niet te lezen was. */
  async log(): Promise<string | null> {

    const root = this.root();

    if (root === null) {
      return null;
    }

    try {
      return await this.backend.bisectLog(root);
    } catch {
      return null;
    }
  }

  /** Verbergt de fout van de laatste actie. */
  dismissError(): void {

    this.action.clear();
  }

  /** Of de app een logboek van een gestopte bisect bewaarde; staat er niets, dan is er niets te hervatten. */
  private async refreshSaved(): Promise<void> {

    const root = this.root();

    if (root === null) {
      this.savedLog.set(false);

      return;
    }

    const isCurrent = this.request.next();

    try {
      const state = await this.backend.bisectState(root);

      if (isCurrent()) {
        this.savedLog.set(state.savedLog);
      }
    } catch {
      // Zonder antwoord blijft staan wat er was.
    }
  }

  private async act(task: (root: string) => Promise<void>): Promise<boolean> {

    const root = this.root();

    if (root === null || this.action.busy()) {
      return false;
    }

    const result = await this.action.run(() => task(root), {
      after: async () => {
        await this.changes.refresh();
        await this.load();
      },
    });

    return result.ok;
  }
}

function capitalize(word: string): string {

  return word.charAt(0).toUpperCase() + word.slice(1);
}
