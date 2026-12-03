import { Clipboard } from '@angular/cdk/clipboard';
import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';

import { FileNavigation } from '../../core/state/file-navigation';
import { RepositoryStore } from '../../core/state/repository-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, HistorySource, Operation, Story } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { openDialog } from '../../shared/ui/open-dialog';
import { showSent } from '../assistant/sent-dialog';
import { storyText } from './story-text';
import { shortHash } from '../../shared/format';

/** Waar het verhaal over gaat: een bestand (`path`, op `rev`) of een branch (`base..rev`). */
export interface StoryRequest {
  /** De naam boven het verhaal, bijvoorbeeld het pad. */
  title: string;
  /** Het bestand; leeg bij een branch. */
  path: string;
  /** De commit waar het verhaal eindigt (een volledige hash); leeg is HEAD. */
  rev: string;
  /** De basis van een branch (een volledige hash); leeg bij een bestand. */
  base: string;
}

/**
 * Het verhaal bij een bestand of branch (ROADMAP 78): hoe is dit geworden wat het is. De app leest de log, Claude schrijft een
 * kort verhaal waarin elke zin aan commits uit die lijst hangt; zinnen zonder geldige bron komen niet terug. Wat er naar Claude
 * gaat, loopt langs de preview (Show what is sent) en de instelling om eerst te bevestigen.
 */
@Component({
  selector: 'app-story-dialog',
  template: `
    <div class="dialog dialog--wide story">
      <h2 id="story-title" class="dialog__title">Story of {{ request.title }}</h2>
      <p id="story-message" class="dialog__message">
        Claude reads the commit messages and changed lines of {{ request.path === '' ? 'this branch' : 'this file' }} and tells how it became what it is:
        the first form, the turning points, and now. Every sentence rests on commits you can open. What is sent goes to Anthropic.
      </p>
      @if (error(); as failure) {
        <p class="dialog__error" role="alert">{{ describe(failure) }}</p>
      }
      @if (running()) {
        <p role="status">Reading the history…</p>
      }
      @if (story(); as shown) {
        <ol class="story__sentences" aria-label="Story">
          @for (sentence of shown.sentences; track $index) {
            <li class="story__sentence">
              <span class="selectable">{{ sentence.text }}</span>
              @for (source of sentence.sources; track source.hash) {
                <button type="button" class="story__source" [title]="source.subject" (click)="open(source)">{{ short(source.hash) }}</button>
              }
            </li>
          }
        </ol>
      }
      <div class="dialog__actions">
        <button type="button" class="button" (click)="close()">{{ running() ? 'Cancel' : 'Close' }}</button>
        @if (story() !== null) {
          <button type="button" class="button" (click)="copy()">{{ copied() ? 'Copied' : 'Copy' }}</button>
        }
        <button type="button" class="button" [disabled]="running()" (click)="tell(true)">Show what is sent</button>
        <button type="button" class="button button--primary" [disabled]="running()" (click)="tell(false)">
          {{ story() === null ? 'Tell the story' : 'Tell it again' }}
        </button>
      </div>
    </div>
  `,
  styles: `
    .story__sentences {
      margin: 0;
      padding-left: var(--space-4);
    }

    .story__sentence {
      margin-bottom: var(--space-2);
    }

    .story__source {
      margin-left: var(--space-1);
      padding: 0 var(--space-1);
      border: 0;
      background: none;
      color: var(--color-accent);
      font-family: var(--font-mono);
      font-size: var(--font-size-sm);
      cursor: pointer;

      &:hover {
        background: var(--color-bg-hover);
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class StoryDialog {

  protected readonly request = inject<StoryRequest>(DIALOG_DATA);
  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly navigation = inject(FileNavigation);
  private readonly dialog = inject(Dialog);
  private readonly clipboard = inject(Clipboard);
  private readonly ref = inject<DialogRef<void>>(DialogRef);

  protected readonly story = signal<Story | null>(null);
  protected readonly error = signal<AppError | null>(null);
  protected readonly running = signal(false);
  protected readonly copied = signal(false);
  /** De fout in woorden; bij een verhaal zonder geldige bron zegt hij dat het verhaal wegviel, niet dat je anders moet vragen. */
  protected describe(failure: AppError): string {

    return failure.code === 'assistant_no_sources'
      ? "Claude's story named no commit from the list, so none of it is shown. Tell the story again to get a new answer."
      : describeError(failure);
  }
  protected readonly short = shortHash;

  private current: Operation<Story> | null = null;

  /**
   * Bouwt de preview en stuurt hem. Vraagt de repository om bevestiging, of is `show` gezet (Show what is sent), dan komt eerst
   * het venster met de exacte tekst; sluiten daarvan is niet versturen.
   */
  protected async tell(show: boolean): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined || this.running()) {
      return;
    }

    this.story.set(null);
    this.error.set(null);
    this.copied.set(false);
    this.running.set(true);

    try {
      const preview = await this.backend.previewStory(root, this.request.path, this.request.rev, this.request.base);
      let excluded: string[] = [];

      if (show || preview.confirm) {
        const choice = await showSent(this.dialog, { preview, setConfirm: (confirm) => this.backend.setConfirmBeforeSending(root, confirm) });

        if (choice === null) {
          await this.backend.discardPreview(preview.prompt.id);

          return;
        }

        excluded = choice.excluded;
      }

      const operation = this.backend.sendStory(root, preview.prompt.id, excluded);
      this.current = operation;
      this.story.set(await operation.result);
    } catch (error) {
      const failure = toAppError(error);

      // Annuleren is geen fout om te tonen.
      if (failure.code !== 'cancelled') {
        this.error.set(failure);
      }
    } finally {
      this.current = null;
      this.running.set(false);
    }
  }

  /** Kopieert het verhaal als tekst, met de commits achter elke zin. */
  protected copy(): void {

    const story = this.story();

    if (story !== null) {
      this.copied.set(this.clipboard.copy(storyText(story)));
    }
  }

  /** Tijdens het versturen stopt dit het verhaal; anders sluit het de dialoog. */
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

/** Opent het verhaal bij een bestand of branch. */
export async function showStory(dialog: Dialog, request: StoryRequest): Promise<void> {

  await openDialog<void>(dialog, StoryDialog, { data: request, ariaLabelledBy: 'story-title', ariaDescribedBy: 'story-message' });
}
