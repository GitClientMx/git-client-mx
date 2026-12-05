import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';

import { MergeParent } from '../../core/wails/backend';
import { ChangedChecked } from '../../shared/ui/field-events';
import { openDialog } from '../../shared/ui/open-dialog';
import { ShortHashPipe } from '../../shared/ui/short-hash-pipe';

/** Wat er met de merge-commit gebeurt, en welke kanten hij heeft. */
export interface MergeParentContext {
  title: string;
  message: string;
  confirm: string;
  parents: MergeParent[];
}

/** Vraagt tegenover welke ouder een merge-commit gecherry-pickt of teruggedraaid wordt. */
@Component({
  selector: 'app-merge-parent-dialog',
  imports: [ChangedChecked, ShortHashPipe],
  template: `
    <div class="dialog">
      <h2 id="merge-parent-title" class="dialog__title">{{ context.title }}</h2>
      <p id="merge-parent-message" class="dialog__message">{{ context.message }}</p>
      <fieldset class="parents">
        <legend>Compare with</legend>
        @for (parent of context.parents; track parent.number) {
          <label class="dialog__option">
            <input type="radio" name="mainline" [checked]="mainline() === parent.number" (appChecked)="mainline.set(parent.number)" />
            <span>
              Parent {{ parent.number }}: <code>{{ parent.hash | shortHash }}</code> {{ parent.subject }}
              @if (parent.number === 1) {
                (the branch it was merged into)
              }
            </span>
          </label>
        }
      </fieldset>
      <div class="dialog__actions">
        <button type="button" class="button" (click)="ref.close(null)">Cancel</button>
        <button type="button" class="button button--primary" cdkFocusInitial (click)="ref.close(mainline())">{{ context.confirm }}</button>
      </div>
    </div>
  `,
  styles: `
    .parents {
      margin: 0;
      padding: 0;
      border: 0;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class MergeParentDialog {

  protected readonly context = inject<MergeParentContext>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<number | null>>(DialogRef);
  protected readonly mainline = signal(1);
}

/** @returns het nummer van de gekozen ouder, of `null` bij annuleren. */
export async function askMergeParent(dialog: Dialog, context: MergeParentContext): Promise<number | null> {

  return (await openDialog<number | null, MergeParentContext>(dialog, MergeParentDialog, {
    data: context,
    role: 'dialog',
    ariaLabelledBy: 'merge-parent-title',
    ariaDescribedBy: 'merge-parent-message',
  })) ?? null;
}
