import { DestroyRef, Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Backend, FeedbackDelivery, SemanticReport, SemanticWarning, WorktreeInfo } from '../wails/backend';
import { ActionState } from './action-state';
import { Latest } from './latest';
import { RepositoryStore } from './repository-store';
import { WORKTREE_POLL_MS } from './worktree-store';

/**
 * De semantische controle van de cockpit (`SemanticService` in Go): paren open agent-branches die
 * schoon mergen maar samen niet bouwen. Een aanroep van `load` laat Go kijken welke paren een nieuwe
 * commit kregen en die op de achtergrond controleren; Go meldt elke verandering van een uitslag
 * (`semantic:changed`). Het blijft een waarschuwing: er wordt niets geblokkeerd.
 */
@Injectable({ providedIn: 'root' })
export class SemanticStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  private readonly reportState = signal<SemanticReport | null>(null);
  private readonly errorState = signal<AppError | null>(null);
  private readonly action = new ActionState();
  private readonly request = new Latest();
  private readonly root = computed(() => this.repositories.repository()?.root ?? null);
  private watchers = 0;
  private timer: ReturnType<typeof setInterval> | undefined;

  /** Het controlecommando van deze repository; leeg betekent dat de controle uit staat. */
  readonly command = computed(() => this.reportState()?.command ?? '');
  /** Of de controle na het commando ook de tests van de merge-wachtrij draait. */
  readonly withTests = computed(() => this.reportState()?.withTests ?? false);
  /** Alle waarschuwingen van de repository. */
  readonly warnings = computed(() => this.reportState()?.warnings ?? []);
  /** Of er een paar gecontroleerd wordt, of er een wacht. */
  readonly checking = computed(() => this.reportState()?.checking ?? false);
  /** Hoeveel paren onder controle staan, en hoeveel er buiten de grens vielen. */
  readonly pairs = computed(() => this.reportState()?.pairs ?? 0);
  readonly skipped = computed(() => this.reportState()?.skipped ?? 0);
  /** Waarom de stand niet te laden was. */
  readonly error = this.errorState.asReadonly();
  /** Of er een actie loopt, zoals een opdracht versturen. */
  readonly busy = this.action.busy;
  /** Waarom de laatste actie mislukte. */
  readonly actionError = this.action.error;

  constructor() {

    let lastRoot = untracked(this.root);

    effect(() => {
      const root = this.root();

      if (root !== lastRoot) {
        lastRoot = root;
        untracked(() => {
          this.request.invalidate();
          this.reportState.set(null);
          this.errorState.set(null);
          this.action.clear();

          if (this.watchers > 0) {
            void this.load();
          }
        });
      }
    });

    const stop = this.backend.onSemanticConflicts((main) => {
      if (this.watchers > 0 && main === this.root()) {
        void this.load();
      }
    });

    inject(DestroyRef).onDestroy(() => {
      stop();
      clearInterval(this.timer);
    });
  }

  /** De waarschuwingen waarin de worktree een van de twee kanten is. */
  warningsOf(worktree: WorktreeInfo): SemanticWarning[] {

    return this.warnings().filter((warning) => warning.first.path === worktree.path || warning.second.path === worktree.path);
  }

  /** Kijkt elke WORKTREE_POLL_MS opnieuw, tot de teruggegeven functie wordt aangeroepen. Alleen dan start Go controles. */
  watch(): () => void {

    this.watchers++;

    if (this.timer === undefined) {
      this.timer = setInterval(() => void this.load(), WORKTREE_POLL_MS);
    }

    void this.load();

    let stopped = false;

    return () => {
      if (stopped) {
        return;
      }

      stopped = true;
      this.watchers--;

      if (this.watchers === 0) {
        clearInterval(this.timer);
        this.timer = undefined;
      }
    };
  }

  async load(): Promise<void> {

    const root = this.root();

    if (root === null) {
      return;
    }

    const isCurrent = this.request.next();

    try {
      const report = await this.backend.semanticConflicts(root);

      if (isCurrent()) {
        this.reportState.set(report);
        this.errorState.set(null);
      }
    } catch (error) {
      if (isCurrent()) {
        this.errorState.set(toAppError(error));
      }
    }
  }

  /** Een voorstel voor het controlecommando uit de projectbestanden; leeg als er niets past of het niet lukt. */
  async suggestCommand(): Promise<string> {

    const root = this.root();

    if (root === null) {

      return '';
    }

    try {

      return await this.backend.suggestBuildCommand(root);
    } catch {
      // Een voorstel is een extra; zonder typt de gebruiker het zelf.

      return '';
    }
  }

  /** Bewaart het controlecommando, en of de tests van de wachtrij erachter draaien; leeg zet de controle uit. */
  async setCommand(command: string, withTests = this.withTests()): Promise<boolean> {

    const root = this.root();

    if (root === null || this.action.busy()) {
      return false;
    }

    const result = await this.action.run(async () => {
      await this.backend.setBuildCommand(root, command.trim());

      if (withTests !== this.withTests()) {
        await this.backend.setBuildWithTests(root, withTests);
      }
    }, { after: () => this.load() });

    return result.ok;
  }

  /** Breekt de lopende controle af; ze begint pas opnieuw na een nieuwe commit. */
  async stop(): Promise<boolean> {

    const root = this.root();

    if (root === null || this.action.busy()) {
      return false;
    }

    const result = await this.action.run(() => this.backend.stopSemanticCheck(root), { after: () => this.load() });

    return result.ok;
  }

  /**
   * Geeft beide agents van het paar de opdracht om de botsing te herstellen (`SendFeedback` in Go):
   * in hun terminal in de app als ze daar draaien. Geeft per agent wat Go deed, in de volgorde van het
   * paar; `null` als het niet lukte, met de fout in `actionError`.
   */
  async sendBoth(warning: SemanticWarning): Promise<FeedbackDelivery[] | null> {

    const root = this.root();

    if (root === null || this.action.busy()) {
      return null;
    }

    const result = await this.action.run(async () => {
      const first = await this.backend.sendSemanticFeedback(root, warning.first.path, warning.second.path);
      const second = await this.backend.sendSemanticFeedback(root, warning.second.path, warning.first.path);

      return [first, second];
    });

    return result.ok ? result.value : null;
  }

  dismissError(): void {

    this.action.clear();
  }
}
