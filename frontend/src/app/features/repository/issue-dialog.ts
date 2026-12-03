import { Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { CtrlEnter } from '../../shared/ui/ctrl-enter';
import { openDialog } from '../../shared/ui/open-dialog';
import { InputText } from '../../shared/ui/field-events';

/** Wat de gebruiker invulde. */
export interface IssueChoice {
  title: string;
  body: string;
}

/**
 * Een nieuwe issue: een titel en een beschrijving. Labels, toewijzing en mijlpalen blijven bij de forge zelf.
 * Enter in de titel bevestigt; in de beschrijving is Enter een nieuwe regel en bevestigt Ctrl+Enter.
 */
@Component({
  selector: 'app-issue-dialog',
  imports: [CtrlEnter, InputText],
  template: `
    <form class="dialog dialog--wide" (submit)="submit($event)">
      <h2 id="issue-dialog-title" class="dialog__title">New issue</h2>
      <label class="dialog__hint" for="issue-title">Title</label>
      <input id="issue-title" class="field__input" autocomplete="off" spellcheck="true" cdkFocusInitial [value]="title()" (appInput)="title.set($event)" />
      <label class="dialog__hint" for="issue-body">Description (optional)</label>
      <textarea
        id="issue-body"
        class="field__input issue__body"
        rows="8"
        spellcheck="true"
        [value]="body()"
        (appInput)="body.set($event)"
        (appCtrlEnter)="submit($event)"
      ></textarea>
      <div class="dialog__actions">
        <button type="button" class="button" (click)="ref.close(null)">Cancel</button>
        <button type="submit" class="button button--primary" [disabled]="!valid()">Create issue</button>
      </div>
    </form>
  `,
  styles: `
    .issue__body {
      resize: vertical;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class IssueDialog {

  protected readonly ref = inject<DialogRef<IssueChoice | null>>(DialogRef);

  protected readonly title = signal('');
  protected readonly body = signal('');

  protected readonly valid = computed(() => this.title().trim() !== '');

  protected submit(event: Event): void {

    event.preventDefault();

    if (this.valid()) {
      this.ref.close({ title: this.title().trim(), body: this.body().trim() });
    }
  }
}

/**
 * Vraagt de titel en de beschrijving van een nieuwe issue.
 *
 * @returns de keuze, of `null` bij annuleren.
 */
export async function askIssue(dialog: Dialog): Promise<IssueChoice | null> {

  return (await openDialog<IssueChoice | null>(dialog, IssueDialog, { ariaLabelledBy: 'issue-dialog-title' })) ?? null;
}
