import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';

import { inputValue } from '../../shared/format';
import { openDialog } from '../../shared/ui/open-dialog';

/** De issue die dicht gaat. */
export interface IssueCloseData {
  number: number;
  title: string;
  /** De forge, zoals github.com. */
  host: string;
}

/** Wat de gebruiker koos: de reactie die erbij komt, of leeg voor geen. */
export interface IssueCloseChoice {
  comment: string;
}

/**
 * Bevestigt het sluiten van een issue, met een reactie erbij als de gebruiker wil zeggen waarom ("Fixed in …",
 * "Duplicate of #2"). Iedereen die de issue volgt, krijgt het te zien; terugdraaien kan op de forge (Reopen).
 * In de reactie is Enter een nieuwe regel en bevestigt Ctrl+Enter.
 */
@Component({
  selector: 'app-issue-close-dialog',
  template: `
    <form class="dialog dialog--wide" (submit)="submit($event)">
      <h2 id="issue-close-title" class="dialog__title">Close issue #{{ data.number }}?</h2>
      <p class="dialog__message">
        <strong>{{ data.title }}</strong> is closed on {{ data.host || 'the forge' }}. Everyone who follows it is told; it can be reopened there.
      </p>
      <label class="dialog__hint" for="issue-close-comment">Comment (optional), for example why or in which commit it was fixed</label>
      <textarea
        id="issue-close-comment"
        class="field__input issue-close__comment"
        rows="5"
        spellcheck="true"
        cdkFocusInitial
        [value]="comment()"
        (input)="comment.set(text($event))"
        (keydown.control.enter)="submit($event)"
      ></textarea>
      <div class="dialog__actions">
        <button type="button" class="button" (click)="ref.close(null)">Cancel</button>
        <button type="submit" class="button button--primary">{{ comment().trim() === '' ? 'Close issue' : 'Comment and close' }}</button>
      </div>
    </form>
  `,
  styles: `
    .issue-close__comment {
      resize: vertical;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class IssueCloseDialog {

  protected readonly data = inject<IssueCloseData>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<IssueCloseChoice | null>>(DialogRef);

  protected readonly comment = signal('');

  protected text(event: Event): string {

    return inputValue(event);
  }

  protected submit(event: Event): void {

    event.preventDefault();
    this.ref.close({ comment: this.comment().trim() });
  }
}

/**
 * Vraagt of de issue dicht mag, en met welke reactie.
 *
 * @returns de keuze, of `null` bij annuleren.
 */
export async function askCloseIssue(dialog: Dialog, data: IssueCloseData): Promise<IssueCloseChoice | null> {

  return (await openDialog<IssueCloseChoice | null, IssueCloseData>(dialog, IssueCloseDialog, { data, ariaLabelledBy: 'issue-close-title' })) ?? null;
}
