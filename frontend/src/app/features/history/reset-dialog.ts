import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';

import { ResetMode } from '../../core/wails/backend';
import { DialogPosition, openDialog } from '../../shared/ui/open-dialog';

/** Waar de reset over gaat. */
export interface ResetOptions {
  /** De branch die verschuift, of "HEAD" als die los staat. */
  branch: string;
  /** De korte hash en het onderwerp van de commit waar hij heen gaat. */
  commit: string;
}

interface Choice {
  mode: ResetMode;
  label: string;
  hint: string;
}

const CHOICES: Choice[] = [
  { mode: ResetMode.ResetSoft, label: 'Soft', hint: 'Only the branch. Whatever the later commits changed ends up staged.' },
  { mode: ResetMode.ResetMixed, label: 'Mixed', hint: 'The branch and the index. The changes stay in the working tree, unstaged.' },
  {
    mode: ResetMode.ResetHard,
    label: 'Hard',
    hint: 'Everything. The later commits and your uncommitted changes disappear from the working tree; Undo brings them back.',
  },
];

/**
 * Vraagt hoe ver een reset moet gaan: soft, mixed of hard, met uitleg. Mixed is de standaard,
 * zoals bij git; de focus begint op Annuleren.
 */
@Component({
  selector: 'app-reset-dialog',
  template: `
    <form class="dialog reset" (submit)="$event.preventDefault(); ref.close(mode())">
      <h2 id="reset-title" class="dialog__title">Reset {{ options.branch }} to {{ options.commit }}?</h2>
      <fieldset class="reset__choices">
        <legend class="reset__legend">What gets reset?</legend>
        @for (choice of choices; track choice.mode) {
          <label class="reset__choice" [class.reset__choice--danger]="choice.mode === hard">
            <input type="radio" name="mode" [value]="choice.mode" [checked]="mode() === choice.mode" (change)="mode.set(choice.mode)" />
            <span>
              <strong>{{ choice.label }}</strong>
              <span class="reset__hint">{{ choice.hint }}</span>
            </span>
          </label>
        }
      </fieldset>
      <div class="dialog__actions">
        <button type="button" class="button" cdkFocusInitial (click)="ref.close(null)">Cancel</button>
        <button type="submit" class="button button--primary" [class.button--danger]="mode() === hard">Reset</button>
      </div>
    </form>
  `,
  styles: `
    .reset__choices {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
      margin: 0;
      padding: 0;
      border: none;
    }

    .reset__legend {
      margin-bottom: var(--space-1);
      color: var(--color-text-muted);
    }

    .reset__choice {
      display: flex;
      align-items: flex-start;
      gap: var(--space-2);

      &--danger strong {
        color: var(--color-danger);
      }
    }

    .reset__hint {
      display: block;
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ResetDialog {

  protected readonly options = inject<ResetOptions>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<ResetMode | null>>(DialogRef);

  protected readonly choices = CHOICES;
  protected readonly hard = ResetMode.ResetHard;
  protected readonly mode = signal<ResetMode>(ResetMode.ResetMixed);
}

/**
 * Vraagt hoe ver een reset moet gaan.
 *
 * @returns de gekozen soort, of `null` bij annuleren.
 */
export async function askReset(dialog: Dialog, options: ResetOptions, position: DialogPosition = {}): Promise<ResetMode | null> {

  return (await openDialog<ResetMode | null, ResetOptions>(dialog, ResetDialog, { data: options, ariaLabelledBy: 'reset-title', ...position })) ?? null;
}
