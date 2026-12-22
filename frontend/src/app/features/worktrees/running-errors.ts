import { ChangeDetectionStrategy, Component, DestroyRef, computed, effect, inject, input, signal, untracked } from '@angular/core';

import { AgentModelStore } from '../../core/state/agent-model-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { TerminalStore } from '../../core/state/terminal-store';
import { ToastStore } from '../../core/state/toast-store';
import { toAppError } from '../../core/wails/app-error';
import { AppError, AppErrorKind, AppErrors, Backend, FaultLanguage, WorktreeInfo } from '../../core/wails/backend';
import { plural } from '../../shared/format';
import { AgentDelivery } from '../../shared/ui/agent-delivery';

/** Zo lang wacht de lijst na nieuwe uitvoer voordat hij opnieuw leest: een stacktrace komt in stukken binnen. */
const SETTLE_MS = 1000;

/** De namen van de talen van een stacktrace. */
const LANGUAGES: Record<FaultLanguage, string> = {
  [FaultLanguage.$zero]: '',
  [FaultLanguage.LangDotNet]: '.NET',
  [FaultLanguage.LangJVM]: 'JVM',
  [FaultLanguage.LangGo]: 'Go',
  [FaultLanguage.LangPython]: 'Python',
  [FaultLanguage.LangRust]: 'Rust',
  [FaultLanguage.LangNode]: 'Node',
};

/** Waar een fout vandaan komt, voor de gebruiker. */
export function errorSource(error: AppError): string {

  if (error.kind === AppErrorKind.AppErrorLog) {
    return 'Server log';
  }

  const language = LANGUAGES[error.language];

  return language === '' ? 'Stack trace' : `${language} stack trace`;
}

/**
 * Fouten uit de draaiende app (ROADMAP 117): draait het startcommando van deze worktree ("Try this branch"), dan staan hier
 * de stacktraces en foutregels uit zijn uitvoer. De gebruiker kiest wat de agent krijgt; vanzelf gaat er niets heen.
 */
@Component({
  selector: 'app-running-errors',
  template: `
    @if (found(); as list) {
      @if (list.terminal !== '') {
        <section class="errors" aria-label="Errors from the running app">
          <header class="errors__head">
            <h3 class="errors__title">Errors from the running app</h3>
            <span class="errors__hint mono" [title]="list.command">{{ list.command }}{{ list.running ? '' : ' (stopped)' }}</span>
          </header>
          @if (list.errors.length === 0) {
            <p class="errors__empty">No errors in its output{{ cleared() ? ' since you cleared the list' : '' }}.</p>
          } @else {
            <ul class="errors__list">
              @for (error of list.errors; track error.id) {
                <li class="errors__item">
                  <label class="errors__pick">
                    <input type="checkbox" [checked]="!skipped().has(error.id)" (change)="toggle(error.id)" />
                    <span class="errors__source">{{ source(error) }}</span>
                    <span class="errors__message selectable">{{ error.message }}</span>
                    @if (error.count > 1) {
                      <span class="errors__count">× {{ error.count }}</span>
                    }
                  </label>
                  @if (error.where) {
                    <span class="errors__where mono selectable">{{ error.where }}</span>
                  }
                </li>
              }
            </ul>
            <p class="errors__actions">
              <span class="errors__muted">{{ picked().length }} of {{ list.errors.length }} selected · secrets and tokens are removed</span>
              <button type="button" class="button button--small button--primary" [disabled]="busy() || picked().length === 0" (click)="send()">
                Send to agent
              </button>
              <button type="button" class="button button--small" [disabled]="busy()" title="Start the list again from now" (click)="clear()">
                Clear list
              </button>
            </p>
            <p class="errors__muted">Nothing is sent by itself; the agent gets it as its next prompt.</p>
          }
        </section>
      }
    }
  `,
  styles: `
    .errors {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
      padding: var(--space-2) var(--space-3);
      border-bottom: 1px solid var(--color-border);
    }

    .errors__head {
      display: flex;
      flex-wrap: wrap;
      align-items: baseline;
      gap: var(--space-2);
    }

    .errors__title {
      margin: 0;
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
      font-weight: 600;
    }

    .errors__hint,
    .errors__muted,
    .errors__empty,
    .errors__count,
    .errors__where {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    .errors__empty {
      margin: 0;
    }

    .errors__list {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
      max-height: 240px;
      margin: 0;
      padding: 0;
      overflow: auto;
      list-style: none;
    }

    .errors__item {
      display: flex;
      flex-direction: column;
      gap: 2px;
    }

    .errors__pick {
      display: flex;
      align-items: baseline;
      gap: var(--space-1);
      font-size: var(--font-size-sm);
    }

    .errors__source {
      color: var(--color-danger);
      white-space: nowrap;
    }

    .errors__message {
      overflow-wrap: anywhere;
    }

    .errors__where {
      padding-left: calc(var(--space-3) + var(--space-2));
    }

    .errors__actions {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--space-2);
      margin: 0;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RunningErrors {

  readonly worktree = input.required<WorktreeInfo>();

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly terminals = inject(TerminalStore);
  private readonly toasts = inject(ToastStore);
  private readonly agentDelivery = inject(AgentDelivery);
  private readonly agents = inject(AgentModelStore);

  protected readonly found = signal<AppErrors | null>(null);
  /** De fouten die de gebruiker uitvinkte; de rest gaat mee. */
  protected readonly skipped = signal<ReadonlySet<string>>(new Set());
  protected readonly busy = signal(false);
  protected readonly cleared = signal(false);
  protected readonly source = errorSource;

  protected readonly picked = computed(() => (this.found()?.errors ?? []).filter((error) => !this.skipped().has(error.id)).map((error) => error.id));

  private timer: ReturnType<typeof setTimeout> | null = null;

  constructor() {

    // Een ander pad, of een startcommando dat begon of stopte: opnieuw lezen.
    effect(() => {
      const path = this.worktree().path;

      this.terminals.terminals();
      untracked(() => void this.load(path));
    });

    const stop = this.backend.onTerminalOutput((id) => {
      if (id === this.found()?.terminal) {
        this.later();
      }
    });

    inject(DestroyRef).onDestroy(() => {
      stop();

      if (this.timer !== null) {
        clearTimeout(this.timer);
      }
    });
  }

  protected toggle(id: string): void {

    this.skipped.update((current) => {
      const next = new Set(current);

      if (!next.delete(id)) {
        next.add(id);
      }

      return next;
    });
  }

  protected async send(): Promise<void> {

    const root = this.repositories.repository()?.root;
    const { path } = this.worktree();
    const ids = this.picked();

    if (root === undefined || ids.length === 0) {
      return;
    }

    this.busy.set(true);

    try {
      const delivery = await this.backend.sendAppErrors(root, path, ids);
      const agent = this.agents.nameAt(path);

      this.agentDelivery.deliver(delivery, {
        sent: `Sent ${plural(ids.length, 'error')} to ${agent}.`,
        what: 'the errors',
        copied: `Copied the errors: paste them into the ${agent} session of this branch.`,
      });
    } catch (error) {
      this.toasts.error(toAppError(error).message);
    } finally {
      this.busy.set(false);
    }
  }

  protected async clear(): Promise<void> {

    const root = this.repositories.repository()?.root;
    const { path } = this.worktree();

    if (root === undefined) {
      return;
    }

    try {
      await this.backend.clearAppErrors(root, path);
      this.cleared.set(true);
      this.skipped.set(new Set());
      await this.load(path);
    } catch (error) {
      this.toasts.error(toAppError(error).message);
    }
  }

  private later(): void {

    if (this.timer !== null) {
      return;
    }

    this.timer = setTimeout(() => {
      this.timer = null;
      void this.load(this.worktree().path);
    }, SETTLE_MS);
  }

  private async load(path: string): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    try {
      const found = await this.backend.appErrors(root, path);

      if (this.worktree().path === path) {
        this.found.set(found);
      }
    } catch {
      // De worktree kan net weg zijn; dan blijft de lijst zoals hij was.
    }
  }
}
