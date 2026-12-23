import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';

import { MergeQueueStore } from '../../core/state/merge-queue-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { sameValue } from '../../core/state/same-value';
import { ToastStore } from '../../core/state/toast-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { toAppError } from '../../core/wails/app-error';
import { Backend, SafetyNetOffer, SafetyNetSetup, WorktreeInfo } from '../../core/wails/backend';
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
      // Alleen een andere repository: na een commit zou een weggeklikt aanbod anders terugkomen.
      const root = this.repositories.root() ?? undefined;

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
        @if (suggestion(); as setup) {
          @if (setup.command) {
            <p class="net__text net__command">
              Test command found: <code class="mono selectable">{{ setup.command }}</code>
              @if (setup.reports.length > 0) {
                <span class="net__muted">· coverage report <code class="mono selectable">{{ setup.reports.join(', ') }}</code></span>
              }
              @if (inUse()) {
                <span class="net__muted">(the merge queue uses it)</span>
              } @else {
                <button type="button" class="button button--small" [disabled]="busy()" (click)="useCommand(setup)">Use for the merge queue</button>
              }
            </p>
            <p class="net__text net__muted">
              The merge dossier then shows how much of the app code the tests run. Check the tests (under More checks…) flips operators in that code to see whether a test notices.
            </p>
          }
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
      border: 1px solid var(--color-border);
      border-radius: var(--radius-md);
      background: var(--color-card);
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
  /** Wat het laden bepaalt; gelijk zolang de worktree bij een poll alleen een nieuw object is. */
  private readonly net = computed(() => {
    const { path, head, safetyNet } = this.worktree();

    return { path, head, safetyNet };
  }, { equal: sameValue });
  protected readonly suggestion = signal<SafetyNetSetup | null>(null);
  /** De dekkingsrapporten die de merge queue nu leest. */
  protected readonly reports = signal<readonly string[]>([]);
  protected readonly busy = signal(false);

  /** Of de merge queue dit commando en zijn rapporten al gebruikt. */
  protected readonly inUse = computed(() => {
    const setup = this.suggestion();

    return setup !== null && setup.command === this.queue.testCommand() && setup.reports.every((report) => this.reports().includes(report));
  });

  constructor() {

    // Bij elke nieuwe commit kan er een testcommando bij zijn gekomen.
    effect(() => {
      const { path, head, safetyNet } = this.net();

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

  protected async useCommand(setup: SafetyNetSetup): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    this.busy.set(true);

    try {
      if (!(await this.queue.setTestCommand(setup.command))) {
        return;
      }

      const missing = setup.reports.filter((report) => !this.reports().includes(report));

      if (missing.length > 0) {
        const reports = [...this.reports(), ...missing];

        await this.backend.setCoverageReports(root, reports);
        this.reports.set(reports);
      }

      this.toasts.success(setup.reports.length > 0
        ? 'The merge queue tests with this command now and reads its coverage report.'
        : 'The merge queue tests with this command now.');
    } catch (error) {
      this.toasts.error(toAppError(error).message);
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
      const [suggestion, reports] = await Promise.all([this.backend.safetyNetCommand(root, path), this.backend.coverageReports(root)]);
      const current = this.worktree();

      if (current.path === path && current.head === head) {
        this.suggestion.set(suggestion);
        this.reports.set(reports);
      }
    } catch {
      // De worktree kan net weg zijn; dan blijft het voorstel weg.
    }
  }
}
