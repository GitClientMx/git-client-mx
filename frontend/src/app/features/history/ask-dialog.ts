import { Dialog, DialogRef } from '@angular/cdk/dialog';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';

import { FileNavigation } from '../../core/state/file-navigation';
import { RepositoryStore } from '../../core/state/repository-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, HistoryAnswer, HistorySource, Operation } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { openDialog } from '../../shared/ui/open-dialog';
import { InputText } from '../../shared/ui/field-events';
import { ShortHashPipe } from '../../shared/ui/short-hash-pipe';
import { AssistantStore } from '../../core/state/assistant-store';

/**
 * Vragen aan de geschiedenis (ROADMAP 61): één vraag, één antwoord, met de commits waarop het rust. Claude leest alleen
 * (log -S, blame, show, notes); de app controleert elke commit die hij noemt en toont geen antwoord zonder commit als
 * bron. Een klik op een bron opent de commit in Historie.
 */
@Component({
  selector: 'app-ask-dialog',
  imports: [DatePipe, InputText, ShortHashPipe],
  template: `
    <form class="dialog dialog--wide ask" (submit)="ask($event)">
      <h2 id="ask-title" class="dialog__title">Ask about this repository</h2>
      <p id="ask-message" class="dialog__message">
        Ask when or why something changed. {{ ai.heavyLabel() }} reads the history with read-only git commands and answers with the commits it used. The
        commit messages and changes it reads are sent to {{ ai.heavySentTo() }}.
      </p>
      <input
        class="field__input"
        type="text"
        autocomplete="off"
        spellcheck="false"
        maxlength="1000"
        placeholder="When did the retry logic change, and why?"
        aria-label="Question"
        [value]="question()"
        [disabled]="running()"
        (appInput)="question.set($event)"
      />
      @if (error(); as failure) {
        <p class="dialog__error" role="alert">{{ describe(failure) }}</p>
      }
      @if (running()) {
        <p role="status">Reading the history…</p>
      }
      @if (answer(); as shown) {
        <section class="ask__answer" aria-label="Answer">
          <p class="selectable ask__text">{{ shown.answer }}</p>
          <h3 class="ask__title">Based on</h3>
          <ul class="ask__sources">
            @for (source of shown.sources; track source.hash) {
              <li>
                <button type="button" class="ask__source" [title]="'Show ' + (source.hash | shortHash) + ' in History'" (click)="open(source)">
                  <span class="ask__hash">{{ source.hash | shortHash }}</span>
                  <span class="ask__subject">{{ source.subject }}</span>
                  <span class="ask__meta">{{ source.author }}, {{ source.date | date: 'd MMM y' }}</span>
                  @if (source.note) {
                    <span class="ask__note">{{ source.note }}</span>
                  }
                </button>
              </li>
            }
          </ul>
        </section>
      }
      <div class="dialog__actions">
        <button type="button" class="button" (click)="close()">{{ running() ? 'Cancel' : 'Close' }}</button>
        <button type="submit" class="button button--primary" [disabled]="running() || question().trim() === ''">Ask</button>
      </div>
    </form>
  `,
  styles: `
    .ask__text {
      white-space: pre-wrap;
    }

    .ask__title {
      margin: var(--space-2) 0 var(--space-1);
      font-size: var(--font-size-sm);
      color: var(--color-text-muted);
    }

    .ask__sources {
      margin: 0;
      padding: 0;
      list-style: none;
    }

    .ask__source {
      display: grid;
      grid-template-columns: auto 1fr auto;
      gap: 0 var(--space-2);
      width: 100%;
      padding: var(--space-1) var(--space-2);
      border: 0;
      background: none;
      color: var(--color-text);
      font: inherit;
      text-align: left;
      cursor: pointer;

      &:hover {
        background: var(--color-bg-hover);
      }
    }

    .ask__hash {
      color: var(--color-accent);
      font-family: var(--font-mono);
    }

    .ask__meta {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    .ask__note {
      grid-column: 2 / 4;
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AskDialog {

  /** Wie het zware werk doet, voor de naam op knoppen en in uitleg. */
  protected readonly ai = inject(AssistantStore);
  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly navigation = inject(FileNavigation);
  private readonly ref = inject<DialogRef<void>>(DialogRef);

  protected readonly question = signal('');
  protected readonly answer = signal<HistoryAnswer | null>(null);
  protected readonly error = signal<AppError | null>(null);
  protected readonly running = signal(false);
  protected readonly describe = describeError;

  private current: Operation<HistoryAnswer> | null = null;

  /** Stelt de vraag. Een lopende vraag gaat eerst weg; het antwoord van de vorige vraag blijft niet staan. */
  protected async ask(event: Event): Promise<void> {

    event.preventDefault();

    const root = this.repositories.repository()?.root;
    const question = this.question().trim();

    if (root === undefined || question === '' || this.running()) {
      return;
    }

    const operation = this.backend.askHistory(root, question);

    this.current = operation;
    this.answer.set(null);
    this.error.set(null);
    this.running.set(true);

    try {
      const answer = await operation.result;

      if (this.current === operation) {
        this.answer.set(answer);
      }
    } catch (error) {
      const failure = toAppError(error);

      // Annuleren is geen fout om te tonen.
      if (this.current === operation && failure.code !== 'cancelled') {
        this.error.set(failure);
      }
    } finally {
      if (this.current === operation) {
        this.current = null;
        this.running.set(false);
      }
    }
  }

  /** Tijdens het zoeken stopt dit de vraag (en git); anders sluit het de dialoog. */
  protected close(): void {

    if (this.current !== null) {
      this.current.cancel();

      return;
    }

    this.ref.close();
  }

  /** Opent de commit in Historie en sluit de dialoog. */
  protected open(source: HistorySource): void {

    this.ref.close();
    void this.navigation.showCommit(source.hash);
  }
}

/** Opent de dialoog om iets over de geschiedenis van de repository in de tab te vragen. */
export async function askHistory(dialog: Dialog): Promise<void> {

  await openDialog<void>(dialog, AskDialog, { ariaLabelledBy: 'ask-title', ariaDescribedBy: 'ask-message' });
}
