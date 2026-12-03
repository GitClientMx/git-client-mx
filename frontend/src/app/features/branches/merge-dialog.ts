import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { MergeOutlook, MergeOutlookKind } from '../../core/wails/backend';
import { openDialog } from '../../shared/ui/open-dialog';
import { ChangedChecked } from '../../shared/ui/field-events';

/** Wat er gemerged wordt, en waarin. */
interface MergeContext {
  source: string;
  target: string;
  /** Wat de merge zou doen, of `null` als dat niet te voorspellen was. */
  outlook: MergeOutlook | null;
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
  imports: [ChangedChecked],
  template: `
    <div class="dialog merge">
      <h2 id="merge-title" class="dialog__title">Merge {{ context.source }} into {{ context.target }}?</h2>
      <p id="merge-message" class="dialog__message">
        The commits from {{ context.source }} are added to {{ context.target }}. If they conflict, the merge stops and you resolve the
        conflicts in Changes.
      </p>
      @if (context.outlook; as outlook) {
        <p class="merge__outlook" [class.merge__outlook--conflict]="outlook.kind === kinds.MergeConflicts" role="status">
          @switch (outlook.kind) {
            @case (kinds.MergeConflicts) {
              This merge will conflict in {{ outlook.files.length }} {{ outlook.files.length === 1 ? 'file' : 'files' }}:
            }
            @case (kinds.MergeUpToDate) {
              Nothing to merge: {{ context.target }} already contains everything from {{ context.source }}.
            }
            @case (kinds.MergeFastForward) {
              {{ context.target }} is behind {{ context.source }}, so git can move it forward without a merge commit.
            }
            @default {
              This merges cleanly: the two sides do not touch the same lines.
            }
          }
        </p>
        @if (outlook.kind === kinds.MergeConflicts) {
          <ul class="merge__files">
            @for (file of outlook.files; track file) {
              <li>{{ file }}</li>
            }
          </ul>
        }
      }
      <label class="dialog__option">
        <input type="checkbox" [checked]="noFF()" (appChecked)="noFF.set($event)" />
        Always create a merge commit (--no-ff)
      </label>
      <p class="dialog__hint">Without this, git simply fast-forwards {{ context.target }} when it can (unless merge.ff in your config says otherwise).</p>
      <div class="dialog__actions">
        <button type="button" class="button" (click)="ref.close(null)">Cancel</button>
        <button type="button" class="button button--primary" cdkFocusInitial (click)="ref.close({ noFF: noFF() })">Merge</button>
      </div>
    </div>
  `,
  styles: `
    .merge__outlook {
      margin: 0;
      color: var(--color-success);

      &--conflict {
        color: var(--color-warning);
      }
    }

    .merge__files {
      max-height: 8rem;
      margin: 0;
      padding-left: var(--space-4);
      overflow-y: auto;
      font-family: var(--font-mono);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class MergeDialog {

  protected readonly kinds = MergeOutlookKind;
  protected readonly context = inject<MergeContext>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<MergeChoice | null>>(DialogRef);
  protected readonly noFF = signal(false);
}

/**
 * Vraagt of `source` in `target` gemerged moet worden.
 *
 * @returns de keuze, of `null` bij annuleren.
 */
export async function confirmMerge(dialog: Dialog, source: string, target: string, outlook: MergeOutlook | null = null): Promise<MergeChoice | null> {

  return (await openDialog<MergeChoice | null, MergeContext>(dialog, MergeDialog, {
    data: { source, target, outlook },
    role: 'dialog',
    ariaLabelledBy: 'merge-title',
    ariaDescribedBy: 'merge-message',
  })) ?? null;
}
