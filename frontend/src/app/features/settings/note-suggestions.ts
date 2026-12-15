import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, DestroyRef, effect, inject, output, signal, untracked } from '@angular/core';

import { ActionState } from '../../core/state/action-state';
import { RepositoryStore } from '../../core/state/repository-store';
import { ToastStore } from '../../core/state/toast-store';
import { toAppError } from '../../core/wails/app-error';
import { Backend, BackendEvent, NoteSuggestion } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { plural } from '../../shared/format';

/**
 * De notities die agents voorstelden (suggest_note) en die op de gebruiker wachten. Zonder voorstellen tekent hij niets. Goedkeuren
 * en afwijzen gaan op de ids die hier staan: wat binnenkomt terwijl je leest, gaat niet ongezien mee.
 */
@Component({
  selector: 'app-note-suggestions',
  imports: [DatePipe],
  template: `
    @if (suggestions().length > 0) {
      <details class="suggestions">
        <summary class="suggestions__summary">{{ title() }}</summary>
        <p class="suggestions__hint">No agent sees these until you approve them.</p>
        <ul class="suggestions__list">
          @for (suggestion of suggestions(); track suggestion.id) {
            <li class="suggestions__item">
              <div class="suggestions__head">
                <strong>{{ suggestion.topic }}</strong>
                <span class="suggestions__meta">{{ suggestion.agent || 'unknown agent' }}, {{ suggestion.created | date: 'yyyy-MM-dd HH:mm' }}</span>
              </div>
              <p class="suggestions__body">{{ suggestion.text }}</p>
              @if (suggestion.replaces) {
                <p class="suggestions__meta">Replaces the note you have now:</p>
                <p class="suggestions__body suggestions__body--old">{{ suggestion.replaces }}</p>
              }
              <div class="suggestions__actions">
                <button type="button" class="button button--small" [disabled]="busy()" (click)="approve([suggestion.id])">Approve</button>
                <button type="button" class="button button--small" [disabled]="busy()" (click)="dismiss(suggestion.id)">Dismiss</button>
              </div>
            </li>
          }
        </ul>
        @if (suggestions().length > 1) {
          <div class="suggestions__actions">
            <button type="button" class="button button--small button--primary" [disabled]="busy()" (click)="approveAll()">Approve all</button>
          </div>
        }
      </details>
    }

    @if (loadError(); as message) {
      <p class="suggestions__error" role="alert">{{ message }}</p>
    }
  `,
  styles: `
    :host {
      display: block;
      flex: none;
    }

    .suggestions {
      padding: var(--space-2) var(--space-4);
      border-bottom: 1px solid var(--color-border);
      background: var(--color-bg);
    }

    .suggestions__summary {
      cursor: pointer;
      font-weight: 600;
    }

    .suggestions__hint,
    .suggestions__meta {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    .suggestions__list {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
      max-height: 40vh;
      margin: 0 0 var(--space-2);
      padding: 0;
      overflow: auto;
      list-style: none;
    }

    .suggestions__item {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
      padding: var(--space-2);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-md);
    }

    .suggestions__head,
    .suggestions__actions {
      display: flex;
      flex-wrap: wrap;
      align-items: baseline;
      gap: var(--space-2);
    }

    .suggestions__body {
      margin: 0;
      white-space: pre-wrap;
      overflow-wrap: anywhere;
    }

    .suggestions__body--old {
      color: var(--color-text-muted);
    }

    .suggestions__error {
      color: var(--color-danger);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class NoteSuggestions {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly state = ActionState.toasting(inject(ToastStore));

  /** Er kwam een notitie bij: wie de notities toont, leest ze opnieuw. */
  readonly approved = output();

  protected readonly suggestions = signal<NoteSuggestion[]>([]);
  protected readonly loadError = signal<string | null>(null);
  protected readonly busy = this.state.busy;
  protected readonly title = () => `${plural(this.suggestions().length, 'note')} suggested by agents`;

  private readonly root = () => this.repositories.repository()?.root ?? null;

  constructor() {

    effect(() => {
      const root = this.root();

      untracked(() => {
        this.suggestions.set([]);
        void this.load(root);
      });
    });

    inject(DestroyRef).onDestroy(this.backend.on(BackendEvent.NotesSuggested, (root) => {
      if (root === this.root()) {
        void this.load(root);
      }
    }));
  }

  protected approveAll(): Promise<void> {

    return this.approve(this.suggestions().map((suggestion) => suggestion.id));
  }

  protected async approve(ids: string[]): Promise<void> {

    await this.act(async (root) => {
      await this.backend.approveNoteSuggestions(root, ids);
      this.approved.emit();
    });
  }

  protected async dismiss(id: string): Promise<void> {

    await this.act((root) => this.backend.dismissNoteSuggestions(root, [id]));
  }

  private async act(action: (root: string) => Promise<void>): Promise<void> {

    const root = this.root();

    if (root === null) {
      return;
    }

    await this.state.run(async () => {
      await action(root);
      await this.load(root);
    });
  }

  private async load(root: string | null): Promise<void> {

    this.loadError.set(null);

    if (root === null) {
      return;
    }

    try {
      const suggestions = await this.backend.noteSuggestions(root);

      // Intussen kan een andere repository open zijn.
      if (root === this.root()) {
        this.suggestions.set(suggestions);
      }
    } catch (error) {
      this.loadError.set(describeError(toAppError(error)));
    }
  }
}
