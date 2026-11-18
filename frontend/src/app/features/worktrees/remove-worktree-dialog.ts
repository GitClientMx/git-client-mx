import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';

import { WorktreeInfo } from '../../core/wails/backend';
import { plural } from '../../shared/format';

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
  template: `
    @let w = context.worktree;
    <div class="remove">
      <h2 id="remove-title" class="remove__title">Remove the worktree {{ w.name }}?</h2>
      <div id="remove-message" class="remove__message">
        <p>The folder <span class="mono">{{ w.path }}</span> is removed.</p>
        @if (w.changed > 0) {
          <p class="remove__warning">
            It has {{ plural(w.changed, 'uncommitted file') }}. The folder goes to the Recycle Bin, so you can still get them back.
          </p>
        }
      </div>
      @if (w.branch) {
        <label class="remove__option">
          <input type="checkbox" [checked]="deleteBranch()" (change)="deleteBranch.set($any($event.target).checked)" />
          Also delete the branch {{ w.branch }}
        </label>
        @if (deleteBranch() && w.ahead > 0) {
          <p class="remove__hint">
            {{ w.branch }} has {{ plural(w.ahead, 'commit') }} that {{ w.ahead === 1 ? 'is' : 'are' }} not in {{ context.base }}. Undo brings the branch
            back.
          </p>
        }
      }
      <div class="remove__actions">
        <button type="button" class="button" cdkFocusInitial (click)="ref.close(null)">Cancel</button>
        <button type="button" class="button button--primary button--danger" (click)="ref.close({ deleteBranch: deleteBranch() && w.branch !== '' })">
          Remove
        </button>
      </div>
    </div>
  `,
  styles: `
    .remove {
      display: flex;
      flex-direction: column;
      gap: var(--space-3);
      width: 480px;
      max-width: calc(100vw - 32px);
      padding: var(--space-4);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-md);
      background: var(--color-bg);
      box-shadow: 0 8px 32px rgb(0 0 0 / 30%);
    }

    .remove__title {
      font-size: var(--font-size-lg);
      font-weight: 600;
      overflow-wrap: anywhere;
    }

    .remove__message {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
      color: var(--color-text-muted);
      overflow-wrap: anywhere;
    }

    .remove__warning {
      color: var(--color-warning);
    }

    .remove__option {
      display: flex;
      align-items: center;
      gap: var(--space-2);
    }

    .remove__hint {
      margin-top: calc(-1 * var(--space-2));
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    .remove__actions {
      display: flex;
      justify-content: flex-end;
      gap: var(--space-2);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RemoveWorktreeDialog {

  protected readonly context = inject<RemoveContext>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<RemoveChoice | null>>(DialogRef);
  protected readonly plural = plural;
  /** Bij een agent standaard aan: zijn branch hoort bij de klus. */
  protected readonly deleteBranch = signal(this.context.worktree.agent);
}

/**
 * Vraagt of `worktree` weg mag.
 *
 * @returns de keuze, of `null` bij annuleren.
 */
export async function confirmRemove(dialog: Dialog, worktree: WorktreeInfo, base: string): Promise<RemoveChoice | null> {

  const ref = dialog.open<RemoveChoice | null, RemoveContext>(RemoveWorktreeDialog, {
    data: { worktree, base },
    role: 'alertdialog',
    ariaLabelledBy: 'remove-title',
    ariaDescribedBy: 'remove-message',
    restoreFocus: true,
  });

  return (await firstValueFrom(ref.closed)) ?? null;
}
