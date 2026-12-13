import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';

import { WorktreeInfo } from '../../core/wails/backend';
import { plural } from '../../shared/format';
import { openDialog } from '../../shared/ui/open-dialog';
import { ChangedChecked } from '../../shared/ui/field-events';

/** Wat de dialoog nodig heeft: de worktree en de branch waar hij tegen vergeleken wordt. */
interface RemoveContext {
  worktree: WorktreeInfo;
  base: string;
}

/** De keuze uit de dialoog. */
export interface RemoveChoice {
  deleteBranch: boolean;
}

/**
 * Vraagt of een worktree weg mag, en of zijn branch mee moet. Zegt wat er met de wijzigingen
 * gebeurt die nog niet gecommit zijn (naar de prullenbak), en of de branch commits heeft die nog
 * niet in de basis staan (terug te halen met Undo).
 */
@Component({
  selector: 'app-remove-worktree-dialog',
  imports: [ChangedChecked],
  template: `
    @let w = context.worktree;
    <div class="dialog remove">
      <h2 id="remove-title" class="dialog__title">Remove the worktree {{ w.name }}?</h2>
      <div id="remove-message" class="dialog__message remove__message">
        <p>The folder <span class="mono">{{ w.path }}</span> is removed.</p>
        @if (w.changed > 0) {
          <p class="remove__warning">
            It has {{ plural(w.changed, 'uncommitted file') }}. The folder goes to the Recycle Bin, so you can still get them back.
          </p>
        }
      </div>
      @if (w.branch) {
        <label class="dialog__option">
          <input type="checkbox" [checked]="deleteBranch()" (appChecked)="deleteBranch.set($event)" />
          Also delete the branch {{ w.branch }}
        </label>
        @if (deleteBranch() && w.contained) {
          <p class="dialog__hint">The content of {{ w.branch }} is already in {{ context.base }}, so no files are lost. Undo brings the branch back.</p>
        } @else if (deleteBranch() && w.ahead > 0) {
          <p class="dialog__hint">
            {{ w.branch }} has {{ plural(w.ahead, 'commit') }} that {{ w.ahead === 1 ? 'is' : 'are' }} not in {{ context.base }}. Undo brings the branch
            back.
          </p>
        }
      }
      <div class="dialog__actions">
        <button type="button" class="button" cdkFocusInitial (click)="ref.close(null)">Cancel</button>
        <button type="button" class="button button--primary button--danger" (click)="ref.close({ deleteBranch: deleteBranch() && w.branch !== '' })">
          Remove
        </button>
      </div>
    </div>
  `,
  styles: `
    .remove__message {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
      overflow-wrap: anywhere;
    }

    .remove__warning {
      color: var(--color-warning);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RemoveWorktreeDialog {

  protected readonly context = inject<RemoveContext>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<RemoveChoice | null>>(DialogRef);
  protected readonly plural = plural;
  /** Bij een agent standaard aan: zijn branch hoort bij de klus. */
  protected readonly deleteBranch = signal(this.context.worktree.agent || this.context.worktree.contained);
}

/**
 * Vraagt of `worktree` weg mag.
 *
 * @returns de keuze, of `null` bij annuleren.
 */
export async function confirmRemove(dialog: Dialog, worktree: WorktreeInfo, base: string): Promise<RemoveChoice | null> {

  return (await openDialog<RemoveChoice | null, RemoveContext>(dialog, RemoveWorktreeDialog, {
    data: { worktree, base },
    role: 'alertdialog',
    ariaLabelledBy: 'remove-title',
    ariaDescribedBy: 'remove-message',
  })) ?? null;
}
