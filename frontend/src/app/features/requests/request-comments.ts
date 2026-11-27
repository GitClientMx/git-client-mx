import { Clipboard } from '@angular/cdk/clipboard';
import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { TerminalStore } from '../../core/state/terminal-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, RequestInfo, ReviewThread } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { plural } from '../../shared/format';
import { RequestActions } from './request-actions';

/** Hoeveel gesprekken in één opdracht kunnen; zoals `maxReviewSend` in Go. */
export const MAX_SEND = 30;

/** Waar een gesprek staat, in woorden: `internal/a.go, line 12`, of dat het onder de request staat. */
export function threadPlace(thread: ReviewThread): string {

  if (thread.path === '') {
    return 'Under the request';
  }

  if (thread.line === 0) {
    return thread.path;
  }

  return `${thread.path}, line ${thread.line}${thread.side === 'old' ? ' (old version)' : ''}`;
}

/**
 * De gesprekken van de pull of merge request bij een branch (ROADMAP 55): de opmerkingen op een regel van de diff en die
 * onder de request, met wie ze schreef. Gekozen gesprekken kunnen als één opdracht naar de agent van de branch (Send to
 * agent); reageren op de forge of een gesprek afhandelen doet de gebruiker daar zelf, via de link bij elk gesprek.
 * De tekst van reviewers staat als gewone tekst, nooit als HTML.
 */
@Component({
  selector: 'app-request-comments',
  template: `
    <section class="comments" aria-label="Comments on the request">
      @if (loading() && !loaded()) {
        <p class="comments__line" role="status">Reading the comments…</p>
      } @else if (error(); as failure) {
        <p class="comments__line comments__line--error">Could not read the comments: {{ describe(failure) }}</p>
      } @else if (loaded()) {
        <div class="comments__bar">
          <span>{{ plural(visible().length, 'conversation') }}</span>
          @if (resolvedCount() > 0) {
            <label class="comments__option">
              <input type="checkbox" [checked]="showResolved()" (change)="showResolved.set($any($event.target).checked)" />
              Show {{ resolvedCount() }} resolved
            </label>
          }
          <span class="comments__actions">
            <button type="button" class="button button--small" [disabled]="loading()" (click)="load()">Refresh</button>
            @if (path() !== '') {
              <button
                type="button"
                class="button button--small button--primary"
                [disabled]="chosen().length === 0 || chosen().length > maxSend || sending()"
                title="Give the agent of this branch the chosen conversations as its task"
                (click)="send()"
              >
                Send {{ chosen().length }} to agent
              </button>
            }
          </span>
        </div>
        @if (chosen().length > maxSend) {
          <p class="comments__line comments__line--error">An agent gets at most {{ maxSend }} conversations at a time: untick some.</p>
        }
        @if (notice(); as text) {
          <p class="comments__line" role="status">{{ text }}</p>
        }
        @if (visible().length === 0) {
          <p class="comments__line">No comments on this request{{ resolvedCount() > 0 ? ' that are still open' : '' }}.</p>
        }
        <ul class="comments__list">
          @for (thread of visible(); track thread.id) {
            <li class="comments__thread">
              <div class="comments__place">
                @if (path() !== '') {
                  <input
                    type="checkbox"
                    [checked]="selected().has(thread.id)"
                    [attr.aria-label]="'Send ' + place(thread) + ' to the agent'"
                    (change)="toggle(thread.id)"
                  />
                }
                <code>{{ place(thread) }}</code>
                @if (thread.resolved) {
                  <span class="comments__badge">resolved</span>
                }
                @if (thread.outdated) {
                  <span class="comments__badge">the code has changed</span>
                }
                @if (request(); as shown) {
                  <button
                    type="button"
                    class="button button--small comments__open"
                    title="Write a reply on the forge, after a confirmation"
                    (click)="replyTo(shown, thread)"
                  >
                    Reply…
                  </button>
                }
                @if (thread.comments[0]?.url; as url) {
                  <button type="button" class="button button--small comments__open" title="Open this conversation on the forge" (click)="open(url)">
                    Open
                  </button>
                }
              </div>
              @for (comment of thread.comments; track $index) {
                <p class="comments__comment">
                  <strong>{{ comment.author || 'unknown' }}</strong>
                  <span class="comments__body selectable">{{ comment.body }}</span>
                </p>
              }
            </li>
          }
        </ul>
      }
    </section>
  `,
  styles: `
    .comments {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
      margin-top: var(--space-2);
      padding-top: var(--space-2);
      border-top: 1px dashed var(--color-border);
    }

    .comments__bar {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--space-3);
    }

    .comments__actions {
      display: flex;
      gap: var(--space-1);
      margin-left: auto;
    }

    .comments__line {
      margin: 0;
      color: var(--color-text-muted);

      &--error {
        color: var(--color-danger);
      }
    }

    .comments__list {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
      max-height: 22rem;
      margin: 0;
      padding: 0;
      overflow-y: auto;
      list-style: none;
    }

    .comments__thread {
      padding: var(--space-1) var(--space-2);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-sm);
    }

    .comments__place {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--space-2);
      font-size: var(--font-size-sm);
    }

    .comments__open {
      margin-left: auto;
    }

    .comments__badge {
      padding: 0 var(--space-1);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-sm);
      color: var(--color-text-muted);
    }

    .comments__comment {
      display: flex;
      flex-direction: column;
      margin: var(--space-1) 0 0;
    }

    .comments__body {
      white-space: pre-wrap;
      overflow-wrap: anywhere;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RequestComments {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly clipboard = inject(Clipboard);
  private readonly terminals = inject(TerminalStore);
  private readonly actions = inject(RequestActions);

  /** De branch waarvan de request gezocht wordt. */
  readonly branch = input.required<string>();
  /** De worktree van de agent van deze branch; leeg als er geen is, dan is er geen Send to agent. */
  readonly path = input('');
  /** De request, als de forge antwoorden toelaat: dan heeft elk gesprek een knop Reply…; anders niet. */
  readonly request = input<RequestInfo | null>(null);

  protected readonly threads = signal<ReviewThread[]>([]);
  protected readonly loading = signal(false);
  protected readonly loaded = signal(false);
  protected readonly sending = signal(false);
  protected readonly error = signal<AppError | null>(null);
  protected readonly notice = signal('');
  protected readonly showResolved = signal(false);
  protected readonly selected = signal<ReadonlySet<string>>(new Set());
  protected readonly maxSend = MAX_SEND;
  protected readonly describe = describeError;
  protected readonly plural = plural;
  protected readonly place = threadPlace;

  protected readonly visible = computed(() => this.threads().filter((thread) => this.showResolved() || !thread.resolved));
  protected readonly resolvedCount = computed(() => this.threads().filter((thread) => thread.resolved).length);
  /** De gekozen gesprekken die er nog zijn en te zien zijn. */
  protected readonly chosen = computed(() => this.visible().filter((thread) => this.selected().has(thread.id)).map((thread) => thread.id));

  constructor() {

    effect(() => {
      const root = this.repositories.repository()?.root;
      const branch = this.branch();

      untracked(() => void this.read(root, branch));
    });
  }

  /** Leest de gesprekken opnieuw. */
  protected load(): void {

    void this.read(this.repositories.repository()?.root, this.branch());
  }

  protected toggle(id: string): void {

    this.selected.update((current) => {
      const next = new Set(current);

      if (!next.delete(id)) {
        next.add(id);
      }

      return next;
    });
  }

  /** Antwoordt op een gesprek op de forge na een bevestiging; daarna worden de gesprekken opnieuw gelezen. */
  protected async replyTo(info: RequestInfo, thread: ReviewThread): Promise<void> {

    this.notice.set('');

    const outcome = await this.actions.reply(info, { id: thread.id, where: this.place(thread) });

    if (outcome !== null) {
      this.notice.set(outcome.message);

      if (outcome.changed) {
        this.load();
      }
    }
  }

  protected open(url: string): void {

    void this.backend.openUrl(url);
  }

  /**
   * Geeft de agent de gekozen gesprekken als opdracht. Draait hij in een terminal van de app, dan zet Go de opdracht daar
   * in; anders gaat hij naar het klembord.
   */
  protected async send(): Promise<void> {

    const root = this.repositories.repository()?.root;
    const ids = this.chosen();

    if (root === undefined || this.path() === '' || ids.length === 0) {
      return;
    }

    this.sending.set(true);
    this.notice.set('');

    try {
      const delivery = await this.backend.sendReviewComments(root, this.path(), ids);

      if (delivery.terminal !== '') {
        this.terminals.select(delivery.terminal);
      }

      if (delivery.sent) {
        this.notice.set(`Sent ${plural(ids.length, 'conversation')} to Claude Code.`);
      } else {
        this.notice.set(
          this.clipboard.copy(delivery.prompt)
            ? `Copied the task for ${plural(ids.length, 'conversation')}: paste it into the Claude Code session of this branch.`
            : 'Could not copy the task to the clipboard.',
        );
      }
    } catch (error) {
      this.notice.set(describeError(toAppError(error)));
    } finally {
      this.sending.set(false);
    }
  }

  private async read(root: string | undefined, branch: string): Promise<void> {

    this.error.set(null);

    if (root === undefined || branch === '') {
      this.threads.set([]);

      return;
    }

    this.loading.set(true);

    try {
      const found = await this.backend.reviewThreads(root, branch);

      if (branch === this.branch()) {
        this.threads.set(found.threads);
        // Wat nog openstaat is vooraf gekozen; wat de forge als afgehandeld toont, niet.
        this.selected.set(new Set(found.threads.filter((thread) => !thread.resolved).map((thread) => thread.id)));
        this.loaded.set(true);
      }
    } catch (error) {
      if (branch === this.branch()) {
        this.threads.set([]);
        this.error.set(toAppError(error));
      }
    } finally {
      this.loading.set(false);
    }
  }
}
