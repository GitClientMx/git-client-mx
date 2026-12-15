import { DestroyRef, Injectable, computed, inject } from '@angular/core';

import { toAppError } from '../wails/app-error';
import { Backend, BackendEvent, FeedbackDelivery, MergeQueueList, QueueItem, TestEnvironment, TestSuggestion, WorktreeInfo } from '../wails/backend';
import { ActionState } from './action-state';
import { LessonStore } from './lesson-store';
import { RepositoryStore } from './repository-store';
import { Resource } from './resource';
import { Watch } from './poller';
import { sameValue } from './same-value';
import { ToastStore } from './toast-store';
import { WORKTREE_POLL_MS } from './worktree-store';
import { whenRepositoryChanged } from './when-repository-changed';
import { onRepositorySwitch } from './on-repository-switch';

/**
 * De merge-wachtrij van de cockpit (`MergeQueue` in Go): agent-branches die één voor één een
 * proef-merge krijgen, getest met het testcommando van de repository en nagekeken door Claude.
 * Mergen is altijd een klik van de gebruiker, en zet precies de geteste commit in de basis.
 *
 * Go meldt elke verandering (`merge-queue:changed`). Opnieuw kijken op een vaste tijd (`watch`) is
 * er voor wat Go niet ziet zonder te kijken: een basis of branch die intussen verschoof.
 */
@Injectable({ providedIn: 'root' })
export class MergeQueueStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly lessons = inject(LessonStore);

  private readonly list = new Resource<MergeQueueList | null>(null, { equal: sameValue });
  private readonly action = ActionState.toasting(inject(ToastStore));
  private readonly root = computed(() => this.repositories.repository()?.root ?? null);
  private readonly watching = new Watch(WORKTREE_POLL_MS, () => this.load());

  /** De branches in de rij, in volgorde. */
  readonly items = computed(() => this.list.value()?.items ?? []);
  /** Het testcommando van deze repository; leeg betekent geen tests. */
  readonly testCommand = computed(() => this.list.value()?.testCommand ?? '');
  /** Waar het testcommando draait: in de shell van de app, of in WSL (met een distributie of de standaard). */
  readonly testEnvironment = computed<TestEnvironment>(() => this.list.value()?.testEnvironment ?? { wsl: false, distro: '', declined: false });
  /** Of de tests hier in WSL kunnen draaien: alleen in de desktop-app op Windows. */
  readonly wslSupported = computed(() => this.list.value()?.wslSupported ?? false);
  /** Hoe vaak de wachtrij een fout hoogstens vanzelf aan de agent doorgeeft; 0 is uit. */
  readonly autoFeedback = computed(() => this.list.value()?.autoFeedback ?? 0);
  /** Of een klaar item na Land blijft staan als zijn merge schoon past en zijn bestanden niet overlappen. */
  readonly testRound = computed(() => this.list.value()?.testRound ?? '');
  readonly nightOnly = computed(() => this.list.value()?.nightOnly ?? false);
  readonly skipRetest = computed(() => this.list.value()?.skipRetest ?? false);
  /** Hoeveel branches tegelijk testen, elk op de proef-merge van de vorige; 1 is uit. */
  readonly speculativeDepth = computed(() => this.list.value()?.speculativeDepth ?? 1);
  /** Of de wachtrij een zekere vondst van de geheimenscan als smell "possible secret" meldt; standaard aan. */
  readonly secretSmell = computed(() => this.list.value()?.secretSmell ?? true);
  /** Of de wachtrij eerst de Go-tests draait die bij de wijziging horen, vóór het volledige testcommando. Standaard uit. */
  readonly quickRound = computed(() => this.list.value()?.quickRound ?? false);
  /** De branch waarin gemerged wordt. */
  readonly base = computed(() => this.list.value()?.base ?? '');
  /** Waarom de rij niet te laden was. */
  readonly error = this.list.error;
  /** Of er een actie loopt, zoals mergen. */
  readonly busy = this.action.busy;

  constructor() {

    onRepositorySwitch(this.root, () => {
      this.list.reset();
      this.action.reset();
      void this.load();
    }, { whenOpen: () => void this.load() });

    // Elke verandering in Go; ook een commit op de basis, want dan begint de rij opnieuw.
    const stopQueue = this.backend.on(BackendEvent.MergeQueueChanged, () => void this.load());
    whenRepositoryChanged(this.root, () => this.load());

    inject(DestroyRef).onDestroy(stopQueue);
  }

  /** Het item van de worktree, als die in de rij staat. */
  itemOf(worktree: WorktreeInfo): QueueItem | null {

    return this.items().find((item) => item.path === worktree.path) ?? null;
  }

  /** Kijkt elke WORKTREE_POLL_MS opnieuw, tot de teruggegeven functie wordt aangeroepen. */
  watch(): () => void {

    return this.watching.start();
  }

  async load(): Promise<void> {

    const root = this.root();

    if (root !== null) {
      await this.list.load(() => this.backend.mergeQueue(root));
    }
  }

  /** Zet de worktree achteraan in de rij. */
  enqueue(worktree: WorktreeInfo): Promise<boolean> {

    return this.act((root) => this.backend.enqueueMerge(root, worktree.path));
  }

  remove(item: QueueItem): Promise<boolean> {

    return this.act((root) => this.backend.dequeueMerge(root, item.path));
  }

  /** Wijst de branch af: hij gaat uit de rij, en `reason` (mag leeg zijn) wordt een gebeurtenis van de leerlus. */
  reject(item: QueueItem, reason: string): Promise<boolean> {

    return this.act((root) => this.backend.rejectMerge(root, item.path, reason.trim()));
  }

  /** Noteert bij een herstelronde wat de agent verkeerd deed; de branch blijft in de rij. */
  async noteRound(item: QueueItem, note: string): Promise<boolean> {

    const done = await this.act((root) => this.backend.noteQueueRound(root, item.path, note.trim()));

    if (done) {
      await this.lessons.load();
    }

    return done;
  }

  retry(item: QueueItem): Promise<boolean> {

    return this.act((root) => this.backend.retryMerge(root, item.path));
  }

  /**
   * Geeft de agent de opdracht om te herstellen wat de wachtrij vond (`SendFeedback` in Go): in
   * zijn terminal in de app als hij daar draait. `null` als het niet lukte, met de fout in een
   * toast.
   */
  async sendFeedback(item: QueueItem): Promise<FeedbackDelivery | null> {

    const root = this.root();

    if (root === null || this.action.busy()) {
      return null;
    }

    const result = await this.action.run(() => this.backend.sendQueueFeedback(root, item.path));

    return result.ok ? result.value : null;
  }

  /** Merget de geteste proef-merge in de basis. */
  land(item: QueueItem): Promise<boolean> {

    return this.act((root) => this.backend.landMerge(root, item.path));
  }

  /** Zoals `land`, ook als een tegenspeler een test vond die op deze branch faalt: wie dit roept, zag de bevinding in het dossier. */
  landAnyway(item: QueueItem): Promise<boolean> {

    return this.act((root) => this.backend.landMergeAnyway(root, item.path));
  }

  /**
   * Kiest het merge-commitbericht; leeg laat de app het weer voorstellen. Het bericht zit in de
   * proef-merge, dus de wachtrij maakt een nieuwe en test opnieuw.
   */
  setMessage(item: QueueItem, message: string): Promise<boolean> {

    return this.act((root) => this.backend.setMergeMessage(root, item.path, message));
  }

  /** Bewaart het testcommando; wat al klaarstond, begint opnieuw. */
  setTestCommand(command: string): Promise<boolean> {

    return this.act((root) => this.backend.setTestCommand(root, command.trim()));
  }

  /** Bewaart waar het testcommando draait; verandert het, dan begint wat al klaarstond opnieuw. */
  setTestEnvironment(environment: TestEnvironment): Promise<boolean> {

    return this.act((root) => this.backend.setTestEnvironment(root, environment));
  }

  /**
   * De WSL-distributies op deze computer, voor de keuze in de dialoog. Zonder WSL is het een fout
   * met de reden; de dialoog laat die zien en biedt dan alleen de standaarddistributie aan.
   */
  async wslDistributions(): Promise<{ distributions: string[]; error: string }> {

    try {
      return { distributions: await this.backend.wslDistributions(), error: '' };
    } catch (error) {
      const appError = toAppError(error);

      return { distributions: [], error: appError.detail || appError.message };
    }
  }

  /** Bewaart hoe vaak de wachtrij een fout vanzelf doorgeeft (0 is uit); de teller van wat al loopt blijft staan. */
  setAutoFeedback(attempts: number): Promise<boolean> {

    return this.act((root) => this.backend.setAutoFeedback(root, attempts));
  }

  /** Bewaart of de wachtrij na Land een klaar item niet opnieuw test als het schoon past en niet overlapt. */
  setSkipRetest(skip: boolean): Promise<boolean> {

    return this.act((root) => this.backend.setSkipRetest(root, skip));
  }

  /** Bewaart of de wachtrij alleen in het nachtvenster met testen begint. */
  setNightOnly(only: boolean): Promise<boolean> {

    return this.act((root) => this.backend.setNightOnly(root, only));
  }

  /** Bewaart de geplande testronde op main: `''` (uit), `nightly` of `weekly`. */
  setTestRoundMode(mode: string): Promise<boolean> {

    return this.act((root) => this.backend.setTestRoundMode(root, mode));
  }

  /** Laat een wachtend item nu beginnen, ook buiten het nachtvenster. */
  testNow(item: QueueItem): Promise<boolean> {

    return this.act((root) => this.backend.testNow(root, item.path));
  }

  /** Bewaart hoeveel branches de wachtrij tegelijk test (1 tot 3; 1 is uit). */
  setSpeculativeDepth(depth: number): Promise<boolean> {

    return this.act((root) => this.backend.setSpeculativeDepth(root, depth));
  }

  /** Bewaart of de wachtrij de smell "possible secret" meldt. */
  setSecretSmell(on: boolean): Promise<boolean> {

    return this.act((root) => this.backend.setSecretSmell(root, on));
  }

  /** Bewaart of de wachtrij eerst een snelle ronde draait. Het geldt vanaf de volgende proef-merge. */
  setQuickRound(on: boolean): Promise<boolean> {

    return this.act((root) => this.backend.setQuickRound(root, on));
  }

  /** Een voorstel uit de projectbestanden, voor als er nog geen testcommando is; null als dat niet lukte. */
  async suggestTestCommand(): Promise<TestSuggestion | null> {

    const root = this.root();

    if (root === null) {
      return null;
    }

    try {
      return await this.backend.suggestTestCommand(root);
    } catch {
      // Zonder voorstel opent de dialoog gewoon leeg; een foutmelding zou alleen in de weg zitten.
      return null;
    }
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
