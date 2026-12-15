import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { CtrlEnter } from '../../shared/ui/ctrl-enter';
import { openDialog } from '../../shared/ui/open-dialog';
import { InputText } from '../../shared/ui/field-events';

/** De issue waar de reactie onder komt. */
export interface IssueCommentData {
  number: number;
  title: string;
  /** De forge, zoals github.com. */
  host: string;
}

/**
 * Vraagt de tekst van een reactie onder een issue. Alleen Markdown-tekst: labels, toewijzing en mijlpalen blijven bij de
 * forge. Iedereen die de issue volgt, krijgt de reactie te zien, in naam van de gebruiker. Enter is een nieuwe regel en
 * Ctrl+Enter plaatst de reactie; zonder tekst is er niets te plaatsen.
 */
@Component({
  selector: 'app-issue-comment-dialog',
  imports: [CtrlEnter, InputText],
  template: `
    <form class="dialog dialog--wide" (submit)="submit($event)">
      <h2 id="issue-comment-title" class="dialog__title">Comment on issue #{{ data.number }}</h2>
      <p class="dialog__message">
        <strong>{{ data.title }}</strong>: your comment is posted on {{ data.host || 'the forge' }} in your name, and everyone who follows the issue is told.
      </p>
      <label class="dialog__hint" for="issue-comment-text">Comment, in Markdown</label>
      <textarea
        id="issue-comment-text"
        class="field__input issue-comment__text"
        rows="6"
        spellcheck="true"
        cdkFocusInitial
        [value]="text()"
        (appInput)="text.set($event)"
        (appCtrlEnter)="submit($event)"
      ></textarea>
      <div class="dialog__actions">
        <button type="button" class="button" (click)="ref.close(null)">Cancel</button>
        <button type="submit" class="button button--primary" [disabled]="empty()">Post comment</button>
      </div>
    </form>
  `,
  styles: `
    .issue-comment__text {
      resize: vertical;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class IssueCommentDialog {

  protected readonly data = inject<IssueCommentData>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<string | null>>(DialogRef);

  protected readonly text = signal('');
  protected readonly empty = computed(() => this.text().trim() === '');

  protected submit(event: Event): void {

    event.preventDefault();

    if (!this.empty()) {
      this.ref.close(this.text().trim());
    }
  }
}

/**
 * Vraagt de reactie die onder de issue komt.
 *
 * @returns de tekst, of `null` bij annuleren.
 */
export async function askIssueComment(dialog: Dialog, data: IssueCommentData): Promise<string | null> {

  return (await openDialog<string | null, IssueCommentData>(dialog, IssueCommentDialog, { data, ariaLabelledBy: 'issue-comment-title' })) ?? null;
}
