import { Clipboard } from '@angular/cdk/clipboard';
import { ChangeDetectionStrategy, Component, computed, DestroyRef, effect, inject, input, signal, untracked } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { TerminalStore } from '../../core/state/terminal-store';
import { toAppError } from '../../core/wails/app-error';
import { Backend, LocalThread, LocalThreadStatus } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { plural } from '../../shared/format';
import { RequestActions } from '../requests/request-actions';
import { MAX_SEND } from '../requests/request-comments';
import { ReviewComments } from './review-comments';

/** Waar een lokaal gesprek staat, in woorden: `internal/a.go, lines 12 to 15`. */
export function localPlace(thread: LocalThread): string {

  const side = thread.side === 'old' ? ' (old version)' : '';

  if (thread.endLine > thread.line) {
    return `${thread.path}, lines ${thread.line} to ${thread.endLine}${side}`;
  }

  return `${thread.path}, line ${thread.line}${side}`;
}

/** Welke gesprekken de lijst toont. */
export type ThreadFilter = 'all' | 'open' | 'addressed';

/** De filters, met hun opschrift. */
export const THREAD_FILTERS: readonly { readonly id: ThreadFilter; readonly label: string }[] = [
  { id: 'all', label: 'All' },
  { id: 'open', label: 'Open' },
  { id: 'addressed', label: 'Addressed' },
];

/**
 * De geldende stand van een gesprek. Ontbreekt de stand (hij kon niet gelezen worden), dan is hij `unknown`: een stand
 * verzinnen we niet.
 */
export function threadState(status: LocalThreadStatus | undefined): string {

  return status?.state ?? 'unknown';
}

/** Of een gesprek bij het filter hoort. Een gesprek waarvan de stand onbekend is, hoort bij Open: het vraagt aandacht. */
export function matchesFilter(status: LocalThreadStatus | undefined, filter: ThreadFilter): boolean {

  const state = threadState(status);

  switch (filter) {
    case 'open':
      return state !== 'addressed';
    case 'addressed':
      return state === 'addressed';
    default:
      return true;
  }
}

/** De stand in woorden voor onder het gesprek: `addressed in 1a2b3c4 Fix it`, `unknown: the file is binary`. */
export function describeStatus(status: LocalThreadStatus | undefined): string {

  if (status === undefined) {
    return 'unknown: the state could not be read';
  }

  const by = status.manual ? ' (set by you)' : '';

  switch (status.state) {
    case 'addressed':
      return (status.commit === '' ? 'addressed' : `addressed in ${status.commit.slice(0, 7)} ${status.subject}`.trimEnd()) + by;
    case 'open':
      return 'still open' + by;
    default:
      return `unknown: ${status.reason}` + by;
  }
}

/** Of een gesprek ooit naar de agent ging: Go geeft de nultijd (jaar 1) als dat niet zo is. */
export function wasSent(thread: LocalThread): boolean {

  return thread.sent.getFullYear() > 1971;
}

/**
 * De gesprekken die de gebruiker zelf bij een agent-branch schreef (nice 65): commentaar bij regels in de diff van Compare,
 * lokaal bewaard bij de branch. Elk gesprek heeft een stand (open, addressed of unknown), uit de commits van de branch na het
 * gesprek, met de hand te wijzigen. Gekozen gesprekken gaan als één opdracht naar de agent (Send to agent), in zijn terminal
 * als hij in de app draait, anders naar het klembord; vooraf zijn alleen de open gesprekken gekozen. De tekst van de
 * gebruiker staat als gewone tekst, nooit als HTML.
 */
@Component({
  selector: 'app-local-review',
  template: `
    <section class="local" aria-label="Your comments on this branch">
      @if (error(); as failure) {
        <p class="local__line local__line--error">Could not read the comments: {{ failure }}</p>
      } @else if (threads().length === 0) {
        <p class="local__line">
          No comments yet. In Compare, select lines of this branch's diff, open the context menu and choose Comment on this line.
        </p>
      } @else {
        <div class="local__filter" role="group" aria-label="Show comments">
          @for (option of filters; track option.id) {
            <button
              type="button"
              class="button button--small"
              [class.button--primary]="filter() === option.id"
              [attr.aria-pressed]="filter() === option.id"
              (click)="filter.set(option.id)"
            >
              {{ option.label }}
            </button>
          }
        </div>
        @if (visible().length === 0) {
          <p class="local__line">No {{ filter() }} comments.</p>
        }
        <ul class="local__list">
          @for (thread of visible(); track thread.id) {
            <li class="local__thread">
              <div class="local__place">
                <input
                  type="checkbox"
                  [checked]="selected().has(thread.id)"
                  [attr.aria-label]="'Send ' + place(thread) + ' to the agent'"
                  (change)="toggle(thread.id)"
                />
                <code>{{ place(thread) }}</code>
                <span class="local__badge">{{ state(thread) }}</span>
                @if (sent(thread)) {
                  <span class="local__badge">sent</span>
                }
                @if (state(thread) === 'addressed') {
                  <button type="button" class="button button--small" title="Mark this comment as not dealt with" (click)="mark(thread.id, 'open')">Reopen</button>
                } @else {
                  <button type="button" class="button button--small" title="Mark this comment as dealt with" (click)="mark(thread.id, 'addressed')">Mark addressed</button>
                }
                <button
                  type="button"
                  class="button button--small"
                  title="Put this comment on the pull request on the forge, after a confirmation"
                  (click)="postToForge(thread)"
                >
                  Post to forge…
                </button>
                <button type="button" class="button button--small local__delete" title="Delete this comment" (click)="remove(thread.id)">Delete</button>
              </div>
              @if (thread.code) {
                <pre class="local__code selectable">{{ thread.code }}</pre>
              }
              <p class="local__body selectable">{{ thread.body }}</p>
              @for (reply of thread.replies; track $index) {
                <p class="local__reply selectable"><strong>The agent:</strong> {{ reply.body }}</p>
              }
              <p class="local__status">{{ describe(thread) }}</p>
            </li>
          }
        </ul>
        <div class="local__bar">
          @if (chosen().length > maxSend) {
            <span class="local__line local__line--error">An agent gets at most {{ maxSend }} comments at a time: untick some.</span>
          }
          <button
            type="button"
            class="button button--small button--primary local__send"
            [disabled]="chosen().length === 0 || chosen().length > maxSend || sending()"
            title="Give the agent of this branch the chosen comments as its task"
            (click)="send()"
          >
            Send {{ chosen().length }} to agent
          </button>
        </div>
      }
      @if (notice(); as text) {
        <p class="local__line" role="status">{{ text }}</p>
      }
    </section>
  `,
  styles: `
    .local {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
    }

    .local__line {
      margin: 0;
      color: var(--color-text-muted);

      &--error {
        color: var(--color-danger);
      }
    }

    .local__filter {
      display: flex;
      gap: var(--space-1);
    }

    .local__list {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
      max-height: 18rem;
      margin: 0;
      padding: 0;
      overflow-y: auto;
      list-style: none;
    }

    .local__thread {
      padding: var(--space-1) var(--space-2);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-sm);
    }

    .local__place {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--space-2);
      font-size: var(--font-size-sm);
    }

    .local__delete {
      margin-left: auto;
    }

    .local__badge {
      padding: 0 var(--space-1);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-sm);
      color: var(--color-text-muted);
    }

    .local__code {
      margin: var(--space-1) 0 0;
      padding: var(--space-1);
      overflow-x: auto;
      font-family: var(--font-mono);
      font-size: var(--font-size-sm);
      color: var(--color-text-muted);
    }

    .local__body {
      margin: var(--space-1) 0 0;
      white-space: pre-wrap;
      overflow-wrap: anywhere;
    }

    .local__reply {
      margin: var(--space-1) 0 0 var(--space-3);
      padding-left: var(--space-2);
      border-left: 2px solid var(--color-border);
      white-space: pre-wrap;
      overflow-wrap: anywhere;
    }

    .local__status {
      margin: var(--space-1) 0 0;
      font-size: var(--font-size-sm);
      color: var(--color-text-muted);
      overflow-wrap: anywhere;
    }

    .local__bar {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--space-2);
    }

    .local__send {
      margin-left: auto;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class LocalReview {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly clipboard = inject(Clipboard);
  private readonly terminals = inject(TerminalStore);
  private readonly reviews = inject(ReviewComments);
  private readonly requests = inject(RequestActions);

  /** De branch waarvan de gesprekken getoond worden. */
  readonly branch = input.required<string>();
  /** De worktree van de agent van deze branch; Send to agent gaat daarheen. */
  readonly path = input.required<string>();

  protected readonly threads = signal<LocalThread[]>([]);
  protected readonly statuses = signal<ReadonlyMap<string, LocalThreadStatus>>(new Map());
  protected readonly filter = signal<ThreadFilter>('all');
  protected readonly error = signal<string | null>(null);
  protected readonly sending = signal(false);
  protected readonly notice = signal('');
  protected readonly selected = signal<ReadonlySet<string>>(new Set());
  protected readonly maxSend = MAX_SEND;
  protected readonly filters = THREAD_FILTERS;
  protected readonly place = localPlace;
  protected readonly sent = wasSent;

  /** De gesprekken die het filter toont. */
  protected readonly visible = computed(() => this.threads().filter((thread) => matchesFilter(this.statuses().get(thread.id), this.filter())));
  /** De gekozen gesprekken die er nog zijn en getoond worden: wat verborgen is gaat nooit ongezien mee. */
  protected readonly chosen = computed(() => this.visible().filter((thread) => this.selected().has(thread.id)).map((thread) => thread.id));

  constructor() {

    effect(() => {
      const root = this.repositories.repository()?.root;
      const branch = this.branch();

      untracked(() => void this.read(root, branch, true));
    });

    // Een gesprek dat elders (in de diff) is geschreven: de lijst leest opnieuw, en de keuze blijft staan.
    effect(() => {
      const saved = this.reviews.saved();
      const root = this.repositories.repository()?.root;
      const branch = this.branch();

      if (saved > 0) {
        untracked(() => void this.read(root, branch, false));
      }
    });

    // Een agent antwoordt met reply_to_comment en meldt daarna zijn status: dan staan de antwoorden er.
    const stop = this.backend.onWorktreeStatus(() => void this.read(this.repositories.repository()?.root, this.branch(), false));

    inject(DestroyRef).onDestroy(stop);
  }

  /** Zet een lokaal gesprek als reactie bij de regel op de forge, na een bevestiging die bestand, regel en request noemt. */
  protected async postToForge(thread: LocalThread): Promise<void> {

    const outcome = await this.requests.commentOnLine(this.branch(), {
      path: thread.path,
      line: thread.line,
      endLine: thread.endLine,
      side: thread.side,
      text: thread.body,
    });

    if (outcome !== null) {
      this.notice.set(outcome.message);
    }
  }

  protected state(thread: LocalThread): string {

    return threadState(this.statuses().get(thread.id));
  }

  protected describe(thread: LocalThread): string {

    return describeStatus(this.statuses().get(thread.id));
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

  /** Zet de stand van een gesprek met de hand. Wat afgehandeld is valt uit de keuze; wat heropend wordt komt erin. */
  protected async mark(id: string, state: 'open' | 'addressed'): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    try {
      await this.backend.markLocalReview(root, this.branch(), id, state);
      this.selected.update((current) => {
        const next = new Set(current);

        if (state === 'open') {
          next.add(id);
        } else {
          next.delete(id);
        }

        return next;
      });
      await this.read(root, this.branch(), false);
    } catch (error) {
      this.notice.set(describeError(toAppError(error)));
    }
  }

  protected async remove(id: string): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    try {
      await this.backend.deleteLocalReviewComment(root, this.branch(), id);
      await this.read(root, this.branch(), false);
    } catch (error) {
      this.notice.set(describeError(toAppError(error)));
    }
  }

  /**
   * Geeft de agent de gekozen gesprekken als één opdracht. Draait hij in een terminal van de app, dan zet Go de opdracht
   * daar in; anders gaat hij naar het klembord.
   */
  protected async send(): Promise<void> {

    const root = this.repositories.repository()?.root;
    const ids = this.chosen();

    if (root === undefined || ids.length === 0) {
      return;
    }

    this.sending.set(true);
    this.notice.set('');

    try {
      const delivery = await this.backend.sendLocalReview(root, this.path(), ids);

      if (delivery.terminal !== '') {
        this.terminals.select(delivery.terminal);
      }

      if (delivery.sent) {
        this.notice.set(`Sent ${plural(ids.length, 'comment')} to Claude Code.`);
      } else {
        this.notice.set(
          this.clipboard.copy(delivery.prompt)
            ? `Copied the task for ${plural(ids.length, 'comment')}: paste it into the Claude Code session of this branch.`
            : 'Could not copy the task to the clipboard.',
        );
      }

      await this.read(root, this.branch(), false);
    } catch (error) {
      this.notice.set(describeError(toAppError(error)));
    } finally {
      this.sending.set(false);
    }
  }

  /** Leest de gesprekken en hun stand. `initial` kiest vooraf de open gesprekken; anders blijft de keuze van de gebruiker staan. */
  private async read(root: string | undefined, branch: string, initial: boolean): Promise<void> {

    this.error.set(null);

    if (root === undefined || branch === '') {
      this.threads.set([]);
      this.statuses.set(new Map());

      return;
    }

    try {
      const found = await this.backend.localReviewThreads(root, branch);
      const states = await this.readStatuses(root, branch);

      if (branch === this.branch()) {
        this.threads.set(found);
        this.statuses.set(states);

        if (initial) {
          // Vooraf gekozen: alleen wat nog open is; de gebruiker kan het wijzigen.
          this.selected.set(new Set(found.filter((thread) => threadState(states.get(thread.id)) === 'open').map((thread) => thread.id)));
        }
      }
    } catch (error) {
      if (branch === this.branch()) {
        this.threads.set([]);
        this.error.set(describeError(toAppError(error)));
      }
    }
  }

  /** De standen per gesprek; lukt het volgen niet, dan blijven ze weg en meldt de lijst `unknown`. */
  private async readStatuses(root: string, branch: string): Promise<ReadonlyMap<string, LocalThreadStatus>> {

    try {
      const found = await this.backend.localReviewStatuses(root, branch);

      return new Map(found.map((status) => [status.id, status]));
    } catch (error) {
      this.notice.set(describeError(toAppError(error)));

      return new Map();
    }
  }
}
