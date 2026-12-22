import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';

import { MergeQueueStore } from '../../core/state/merge-queue-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { ToastStore } from '../../core/state/toast-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { toAppError } from '../../core/wails/app-error';
import { Backend, SafetyNetOffer, TestSuggestion, WorktreeInfo } from '../../core/wails/backend';
import { AgentLaunchActions } from './agent-launch-actions';

/** De stand van een testvangnet-worktree, zoals de backend hem geeft (WorktreeInfo.safetyNet). */
const ONLY_TESTS = 'tests';

/**
 * Testvangnet aanleggen (ROADMAP 119): een repository met een project maar zonder één testbestand krijgt deze kaart. Hij opent
 * New agent met een opdracht per ecosysteem; die agent mag alleen tests veranderen.
 */
@Component({
  selector: 'app-safety-net-offer',
  template: `
    @if (shown(); as offer) {
      <section class="net" aria-label="No tests yet">
        <p class="net__text">
          <b>No tests yet.</b> This {{ offer.ecosystems.join(' and ') }} repository has no tests, so nothing tells you whether a change
          still works. An agent can lay a safety net: a test runner, tests for the logic, a smoke test and one test command, without
          touching the app code.
        </p>
        <p class="net__actions">
          <button type="button" class="button button--small button--primary" (click)="lay(offer)">Lay a safety net</button>
          <button type="button" class="button button--small" (click)="dismissed.set(true)">Not now</button>
        </p>
      </section>
    }
  `,
  styles: `
    .net {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--space-2);
      margin: var(--space-2) var(--space-3) 0;
      padding: var(--space-2) var(--space-3);
      border: 1px solid var(--color-border);
      border-radius: 8px;
      background: var(--color-surface-raised, transparent);
    }

    .net__text {
      flex: 1 1 320px;
      margin: 0;
      font-size: var(--font-size-sm);
    }

    .net__actions {
      display: flex;
      gap: var(--space-2);
      margin: 0;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SafetyNetOfferCard {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly worktrees = inject(WorktreeStore);
  private readonly agentLaunch = inject(AgentLaunchActions);

  private readonly offer = signal<SafetyNetOffer | null>(null);
  protected readonly dismissed = signal(false);

  /** Het aanbod, zolang er nog geen testvangnet-agent is en de gebruiker het niet wegklikte. */
  protected readonly shown = computed(() => {
    const offer = this.offer();

    if (offer === null || !offer.needed || this.dismissed()) {
      return null;
    }

    return this.worktrees.worktrees().some((worktree) => worktree.safetyNet !== '') ? null : offer;
  });

  constructor() {

    effect(() => {
      const root = this.repositories.repository()?.root;

      untracked(() => void this.load(root));
    });
  }

  protected async lay(offer: SafetyNetOffer): Promise<void> {

    await this.agentLaunch.newAgent(null, { name: 'safety-net', task: offer.task, safetyNet: true });
  }

  private async load(root: string | undefined): Promise<void> {

    this.offer.set(null);
    this.dismissed.set(false);

    if (root === undefined) {
      return;
    }

    try {
      const offer = await this.backend.safetyNet(root);

      if (this.repositories.repository()?.root === root) {
        this.offer.set(offer);
      }
    } catch {
      // Zonder aanbod blijft de kaart weg: het is een hulp, geen melding.
    }
  }
}

/**
 * Het dossier van een testvangnet-worktree (ROADMAP 119): wat de agent mag, de knop om app-code toe te staan, en het testcommando
 * dat de toolchain nu herkent, om in de merge queue over te nemen.
 */
@Component({
  selector: 'app-safety-net',
  template: `
    @if (worktree().safetyNet !== '') {
      <section class="net" aria-label="Safety net">
        @if (onlyTests()) {
          <p class="net__text">
            <b>Safety net.</b> This agent may change only tests, test configuration and build manifests; the app refuses its other edits.
            When it asks for an exception, you decide here.
          </p>
          <button type="button" class="button button--small" [disabled]="busy()" (click)="allow()">Allow app code</button>
        } @else {
          <p class="net__text"><b>Safety net.</b> You allowed this agent to change app code too; your boundaries still apply.</p>
        }
        @if (suggestion()?.command; as command) {
          <p class="net__text net__command">
            Test command found: <code class="mono selectable">{{ command }}</code>
            @if (command === queue.testCommand()) {
              <span class="net__muted">(the merge queue uses it)</span>
            } @else {
              <button type="button" class="button button--small" [disabled]="busy()" (click)="useCommand(command)">Use for the merge queue</button>
            }
          </p>
        }
      </section>
    }
  `,
  styles: `
    .net {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--space-2);
      padding: var(--space-2) var(--space-3);
      border-bottom: 1px solid var(--color-border);
    }

    .net__text {
      flex: 1 1 320px;
      margin: 0;
      font-size: var(--font-size-sm);
    }

    .net__command {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--space-1);
    }

    .net__muted {
      color: var(--color-text-muted);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SafetyNet {

  readonly worktree = input.required<WorktreeInfo>();

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly worktrees = inject(WorktreeStore);
  private readonly toasts = inject(ToastStore);
  protected readonly queue = inject(MergeQueueStore);

  protected readonly onlyTests = computed(() => this.worktree().safetyNet === ONLY_TESTS);
  protected readonly suggestion = signal<TestSuggestion | null>(null);
  protected readonly busy = signal(false);

  constructor() {

    // Bij elke nieuwe commit kan er een testcommando bij zijn gekomen.
    effect(() => {
      const { path, head, safetyNet } = this.worktree();

      if (safetyNet !== '') {
        untracked(() => void this.load(path, head));
      }
    });
  }

  protected async allow(): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    this.busy.set(true);

    try {
      await this.backend.allowAppCode(root, this.worktree().path);
      this.toasts.success(`${this.worktree().name} may change app code now.`);
      await this.worktrees.load(true);
    } catch (error) {
      this.toasts.error(toAppError(error).message);
    } finally {
      this.busy.set(false);
    }
  }

  protected async useCommand(command: string): Promise<void> {

    this.busy.set(true);

    try {
      if (await this.queue.setTestCommand(command)) {
        this.toasts.success('The merge queue tests with this command now.');
      }
    } finally {
      this.busy.set(false);
    }
  }

  private async load(path: string, head: string): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    try {
      const suggestion = await this.backend.safetyNetCommand(root, path);
      const current = this.worktree();

      if (current.path === path && current.head === head) {
        this.suggestion.set(suggestion);
      }
    } catch {
      // De worktree kan net weg zijn; dan blijft het voorstel weg.
    }
  }
}
