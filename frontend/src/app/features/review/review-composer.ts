import { ChangeDetectionStrategy, Component, ElementRef, afterRenderEffect, computed, effect, inject, input, signal, untracked, viewChild } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { ToastStore } from '../../core/state/toast-store';
import { Backend, LocalThread, LocalThreadStatus } from '../../core/wails/backend';
import { InputText } from '../../shared/ui/field-events';
import { describeStatus, localPlace, threadState } from './local-review';
import { ReviewComments, draftLines } from './review-comments';

/**
 * Het veld onder de diff waarin de gebruiker commentaar voor de agent schrijft (begonnen met de `+` in de kantlijn, de
 * toets C of het contextmenu), of een aangeklikt gesprek leest, markeert en verwijdert. Een veld tussen de regels kan niet:
 * de diff scrolt virtueel met rijen van gelijke hoogte. Toont alleen wat bij `branch` hoort.
 */
@Component({
  selector: 'app-review-composer',
  imports: [InputText],
  template: `
    @if (draft(); as d) {
      <section class="composer" aria-label="Comment for the agent">
        <div class="composer__head">
          <span class="composer__title">Comment on <code>{{ d.path }}</code>, {{ lines() }}</span>
          <span class="composer__hint">Saved with {{ d.branch }} on this computer</span>
        </div>
        @if (d.target.code) {
          <pre class="composer__code selectable">{{ d.target.code }}</pre>
        }
        <textarea
          #field
          rows="3"
          class="composer__field"
          aria-label="Your comment"
          placeholder="What should the agent change here?"
          [value]="text()"
          (appInput)="text.set($event)"
          (keydown)="onKey($event)"
        ></textarea>
        <div class="composer__bar">
          <span class="composer__hint">Ctrl+Enter saves, Escape cancels</span>
          <span class="composer__spacer"></span>
          <button type="button" class="button button--small" (click)="cancel()">Cancel</button>
          <button type="button" class="button button--small button--primary" [disabled]="text().trim() === '' || saving()" (click)="save()">
            {{ saving() ? 'Saving…' : 'Save comment' }}
          </button>
        </div>
      </section>
    } @else if (thread(); as t) {
      <section class="composer" aria-label="Your comment">
        <div class="composer__head">
          <span class="composer__title"><code>{{ place(t) }}</code></span>
          <span class="composer__badge">{{ state() }}</span>
          <span class="composer__spacer"></span>
          <button type="button" class="button button--small" title="Close" (click)="cancel()">Close</button>
        </div>
        @if (t.code) {
          <pre class="composer__code selectable">{{ t.code }}</pre>
        }
        <p class="composer__body selectable">{{ t.body }}</p>
        @for (reply of t.replies; track $index) {
          <p class="composer__reply selectable"><strong>The agent{{ reply.agent ? ' (' + reply.agent + ')' : '' }}:</strong> {{ reply.body }}</p>
        }
        <div class="composer__bar">
          <span class="composer__hint">{{ status() }}</span>
          <span class="composer__spacer"></span>
          @if (state() === 'addressed') {
            <button type="button" class="button button--small" title="Mark this comment as not dealt with" (click)="mark(t, 'open')">Reopen</button>
          } @else {
            <button type="button" class="button button--small" title="Mark this comment as dealt with" (click)="mark(t, 'addressed')">Mark addressed</button>
          }
          <button type="button" class="button button--small composer__delete" (click)="remove(t)">Delete</button>
        </div>
      </section>
    }
  `,
  styles: `
    .composer {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
      padding: var(--space-2);
      border-top: 1px solid var(--color-border);
      background: var(--color-surface);
    }

    .composer__head,
    .composer__bar {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--space-2);
    }

    .composer__title {
      font-weight: 600;
      overflow-wrap: anywhere;
    }

    .composer__hint {
      font-size: var(--font-size-sm);
      color: var(--color-text-muted);
    }

    .composer__spacer {
      flex: 1;
    }

    .composer__badge {
      padding: 0 var(--space-1);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-sm);
      font-size: var(--font-size-sm);
      color: var(--color-text-muted);
    }

    .composer__code {
      max-height: 6rem;
      margin: 0;
      padding: var(--space-1);
      overflow: auto;
      font-family: var(--font-mono);
      font-size: var(--font-size-sm);
      color: var(--color-text-muted);
    }

    .composer__field {
      resize: vertical;
      font: inherit;
    }

    .composer__body {
      margin: 0;
      white-space: pre-wrap;
      overflow-wrap: anywhere;
    }

    .composer__reply {
      margin: 0 0 0 var(--space-3);
      padding-left: var(--space-2);
      border-left: 2px solid var(--color-border);
      white-space: pre-wrap;
      overflow-wrap: anywhere;
    }

    .composer__delete {
      color: var(--color-danger);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ReviewComposer {

  private readonly reviews = inject(ReviewComments);
  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly toasts = inject(ToastStore);

  /** De branch waar de composer bij hoort; een commentaar bij een andere branch toont hij niet. */
  readonly branch = input.required<string>();

  protected readonly text = signal('');
  protected readonly saving = signal(false);
  protected readonly place = localPlace;

  protected readonly draft = computed(() => {
    const draft = this.reviews.draft();

    return draft !== null && draft.branch === this.branch() ? draft : null;
  });
  protected readonly lines = computed(() => {
    const draft = this.draft();

    return draft === null ? '' : draftLines(draft.target);
  });

  /** Het aangeklikte gesprek met zijn stand, gelezen uit de backend. */
  private readonly found = signal<{ thread: LocalThread; status: LocalThreadStatus | undefined } | null>(null);
  protected readonly thread = computed(() => this.found()?.thread ?? null);
  protected readonly state = computed(() => threadState(this.found()?.status));
  protected readonly status = computed(() => describeStatus(this.found()?.status));

  private readonly field = viewChild<ElementRef<HTMLTextAreaElement>>('field');

  constructor() {

    // Een nieuw commentaar begint leeg.
    effect(() => {
      this.draft();
      untracked(() => this.text.set(''));
    });

    // Het veld krijgt de focus zodra het verschijnt, zodat de gebruiker meteen kan typen.
    afterRenderEffect(() => {
      this.field()?.nativeElement.focus();
    });

    // Het aangeklikte gesprek, opnieuw gelezen na elke wijziging (markeren, een antwoord van de agent).
    effect(() => {
      const opened = this.reviews.opened();
      const branch = this.branch();
      const root = this.repositories.repository()?.root;

      this.reviews.saved();

      untracked(() => {
        if (opened === null || opened.branch !== branch || root === undefined) {
          this.found.set(null);
        } else {
          void this.read(root, branch, opened.id);
        }
      });
    });
  }

  protected cancel(): void {

    this.reviews.close();
  }

  protected async save(): Promise<void> {

    this.saving.set(true);

    try {
      await this.reviews.save(this.text());
    } finally {
      this.saving.set(false);
    }
  }

  /** In het veld: Ctrl+Enter (of Cmd+Enter) bewaart, Escape sluit. */
  protected onKey(event: KeyboardEvent): void {

    if (event.key === 'Escape') {
      event.preventDefault();
      this.cancel();
    } else if (event.key === 'Enter' && (event.ctrlKey || event.metaKey)) {
      event.preventDefault();
      void this.save();
    }
  }

  protected async mark(thread: LocalThread, state: 'open' | 'addressed'): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    try {
      await this.backend.markLocalReview(root, this.branch(), thread.id, state);
      this.reviews.changed();
    } catch (error) {
      this.toasts.failure(error);
    }
  }

  protected async remove(thread: LocalThread): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    try {
      await this.backend.deleteLocalReviewComment(root, this.branch(), thread.id);
      this.reviews.close();
      this.reviews.changed();
    } catch (error) {
      this.toasts.failure(error);
    }
  }

  private async read(root: string, branch: string, id: string): Promise<void> {

    try {
      const [threads, statuses] = await Promise.all([this.backend.localReviewThreads(root, branch), this.backend.localReviewStatuses(root, branch)]);
      const thread = threads.find((item) => item.id === id);

      this.found.set(thread === undefined ? null : { thread, status: statuses.find((status) => status.id === id) });
    } catch (error) {
      this.found.set(null);
      this.toasts.failure(error);
    }
  }
}
