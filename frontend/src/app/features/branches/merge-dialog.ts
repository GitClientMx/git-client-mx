import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';

/** Wat er gemerged wordt, en waarin. */
interface MergeContext {
  source: string;
  target: string;
}

/** De keuze uit de dialoog. */
export interface MergeChoice {
  noFF: boolean;
}

/**
 * Vraagt of een branch of tag gemerged moet worden, en of er altijd een merge-commit komt.
 */
@Component({
  selector: 'app-merge-dialog',
  template: `
    <div class="merge">
      <h2 id="merge-title" class="merge__title">Merge {{ context.source }} into {{ context.target }}?</h2>
      <p id="merge-message" class="merge__message">
        The commits from {{ context.source }} are added to {{ context.target }}. If they conflict, the merge stops and you resolve the
        conflicts in Changes.
      </p>
      <label class="merge__option">
        <input type="checkbox" [checked]="noFF()" (change)="noFF.set($any($event.target).checked)" />
        Always create a merge commit (--no-ff)
      </label>
      <p class="merge__hint">Without this, git simply fast-forwards {{ context.target }} when it can (unless merge.ff in your config says otherwise).</p>
      <div class="merge__actions">
        <button type="button" class="button" (click)="ref.close(null)">Cancel</button>
        <button type="button" class="button button--primary" cdkFocusInitial (click)="ref.close({ noFF: noFF() })">Merge</button>
      </div>
    </div>
  `,
  styles: `
    .merge {
      display: flex;
      flex-direction: column;
      gap: var(--space-3);
      width: 460px;
      max-width: calc(100vw - 32px);
      padding: var(--space-4);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-md);
      background: var(--color-bg);
      box-shadow: 0 8px 32px rgb(0 0 0 / 30%);
    }

    .merge__title {
      font-size: var(--font-size-lg);
      font-weight: 600;
      overflow-wrap: anywhere;
    }

    .merge__message,
    .merge__hint {
      color: var(--color-text-muted);
    }

    .merge__hint {
      margin-top: calc(-1 * var(--space-2));
      font-size: var(--font-size-sm);
    }

    .merge__option {
      display: flex;
      align-items: center;
      gap: var(--space-2);
    }

    .merge__actions {
      display: flex;
      justify-content: flex-end;
      gap: var(--space-2);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class MergeDialog {

  protected readonly context = inject<MergeContext>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<MergeChoice | null>>(DialogRef);
  protected readonly noFF = signal(false);
}

/**
 * Vraagt of `source` in `target` gemerged moet worden.
 *
 * @returns de keuze, of `null` bij annuleren.
 */
export async function confirmMerge(dialog: Dialog, source: string, target: string): Promise<MergeChoice | null> {

  const ref = dialog.open<MergeChoice | null, MergeContext>(MergeDialog, {
    data: { source, target },
    role: 'dialog',
    ariaLabelledBy: 'merge-title',
    ariaDescribedBy: 'merge-message',
    restoreFocus: true,
  });

  return (await firstValueFrom(ref.closed)) ?? null;
}
