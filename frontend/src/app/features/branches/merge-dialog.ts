import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, effect, inject, signal } from '@angular/core';
import { MergeChoice, MergeSide } from '../../core/state/operation-store';
import { PreviewStore } from '../../core/state/preview-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { toAppError } from '../../core/wails/app-error';
import { Backend, MergeOutlook, MergeOutlookKind } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { DialogPosition, openDialog } from '../../shared/ui/open-dialog';
import { ChangedChecked, ChangedText, InputText } from '../../shared/ui/field-events';

/** Wat er gemerged wordt, en waarin. */
interface MergeContext {
  source: string;
  target: string;
  /** Wat de merge zou doen, of `null` als dat niet te voorspellen was. */
  outlook: MergeOutlook | null;
}

export type { MergeChoice } from '../../core/state/operation-store';

/**
 * Vraagt of een branch of tag gemerged moet worden, en of er altijd een merge-commit komt.
 */
@Component({
  selector: 'app-merge-dialog',
  imports: [ChangedChecked, ChangedText, InputText],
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
        <input type="checkbox" class="merge__squash" [checked]="squash()" [disabled]="!canSquash" (appChecked)="setSquash($event)" />
        Squash into one commit (--squash)
      </label>
      @if (squash()) {
        <textarea
          class="field__input merge__message"
          aria-label="Commit message"
          rows="6"
          [value]="message() ?? ''"
          [disabled]="message() === null"
          (appInput)="message.set($event)"
        ></textarea>
        <p class="dialog__hint">
          {{ context.target }} gets one new commit with all changes of {{ context.source }}. Git does not see {{ context.source }} as merged afterwards.
          If it conflicts, nothing is changed.
        </p>
        @if (error(); as error) {
          <p class="dialog__error" role="alert">{{ error }}</p>
        }
      } @else {
        <label class="dialog__option">
          <input type="checkbox" class="merge__no-ff" [checked]="noFF()" (appChecked)="noFF.set($event)" />
          Always create a merge commit (--no-ff)
        </label>
        <p class="dialog__hint">Without this, git simply fast-forwards {{ context.target }} when it can (unless merge.ff in your config says otherwise).</p>
        <label class="dialog__hint" for="merge-favor">Where both changed the same lines</label>
        <select id="merge-favor" class="field__input" (appChange)="setFavor($event)">
          <option value="">Stop, so I can resolve it</option>
          <option value="ours">Keep the lines of {{ context.target }} (-X ours)</option>
          <option value="theirs">Keep the lines of {{ context.source }} (-X theirs)</option>
        </select>
        @if (favor()) {
          <p class="dialog__hint merge__favor-warning" role="note">
            The other lines are dropped without being shown. A file that one side deleted or renamed can still stop the merge.
          </p>
        }
      }
      <div class="dialog__actions">
        <button type="button" class="button" (click)="ref.close(null)">Cancel</button>
        <button type="button" class="button button--primary" cdkFocusInitial [disabled]="squash() && !message()?.trim()" (click)="confirm()">
          {{ squash() ? 'Squash and commit' : 'Merge' }}
        </button>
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

    .merge__favor-warning {
      color: var(--color-warning);
    }

    .merge__message {
      font-family: var(--font-mono);
      resize: vertical;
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
  protected readonly squash = signal(false);
  /** De kant die wint bij botsende regels; zonder stopt de merge. */
  protected readonly favor = signal<MergeSide | undefined>(undefined);
  /** Het bericht van de squash-commit, of `null` zolang het voorstel laadt. */
  protected readonly message = signal<string | null>(null);
  protected readonly error = signal('');
  /** Niet als de voorspelling al zegt dat het conflicteert of niets doet: dan zou er niets gebeuren. */
  protected readonly canSquash =
    this.context.outlook?.kind !== MergeOutlookKind.MergeConflicts && this.context.outlook?.kind !== MergeOutlookKind.MergeUpToDate;

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  constructor() {

    // De voorvertoning in de graph volgt de keuzes; zonder graph doet dit niets.
    const preview = inject(PreviewStore);

    effect(() => preview.update({ noFF: this.noFF(), squash: this.squash(), favor: this.favor() ?? '' }));
  }

  /** Zet squashen aan of uit; de eerste keer haalt het het voorgestelde bericht op. */
  protected async setSquash(on: boolean): Promise<void> {

    this.squash.set(on);

    const root = this.repositories.repository()?.root;

    if (!on || this.message() !== null || root === undefined) {
      return;
    }

    try {
      this.message.set(await this.backend.squashMessage(root, this.context.source, this.context.target));
    } catch (error) {
      // Zonder voorstel typt de gebruiker het bericht zelf.
      this.error.set(describeError(toAppError(error)));
      this.message.set('');
    }
  }

  protected setFavor(value: string): void {

    this.favor.set(value === 'ours' || value === 'theirs' ? value : undefined);
  }

  protected confirm(): void {

    if (this.squash()) {
      this.ref.close({ squash: { message: this.message() ?? '' } });

      return;
    }

    const favor = this.favor();

    this.ref.close(favor === undefined ? { noFF: this.noFF() } : { noFF: this.noFF(), favor });
  }
}

/**
 * Vraagt of `source` in `target` gemerged moet worden.
 *
 * @returns de keuze, of `null` bij annuleren.
 */
export async function confirmMerge(
  dialog: Dialog,
  source: string,
  target: string,
  outlook: MergeOutlook | null = null,
  position: DialogPosition = {},
): Promise<MergeChoice | null> {

  return (await openDialog<MergeChoice | null, MergeContext>(dialog, MergeDialog, {
    data: { source, target, outlook },
    role: 'dialog',
    ariaLabelledBy: 'merge-title',
    ariaDescribedBy: 'merge-message',
    ...position,
  })) ?? null;
}
