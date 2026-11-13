import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { firstValueFrom } from 'rxjs';

/** Wat een bevestigingsdialoog toont. */
export interface ConfirmOptions {
  title: string;
  message: string;
  /** Tekst van de knop die bevestigt, zoals "Weggooien". */
  confirm: string;
  /** Rood maken: de actie is niet zomaar terug te draaien. */
  danger?: boolean;
}

/**
 * Een dialoog met een vraag, Annuleren en een bevestigknop. Escape en klikken naast de dialoog
 * annuleren; de focus begint op Annuleren, zodat Enter nooit per ongeluk bevestigt.
 */
@Component({
  selector: 'app-confirm-dialog',
  template: `
    <div class="confirm">
      <h2 id="confirm-title" class="confirm__title">{{ options.title }}</h2>
      <p id="confirm-message" class="confirm__message">{{ options.message }}</p>
      <div class="confirm__actions">
        <button type="button" class="button" cdkFocusInitial (click)="ref.close(false)">Annuleren</button>
        <button type="button" class="button button--primary" [class.button--danger]="options.danger" (click)="ref.close(true)">{{ options.confirm }}</button>
      </div>
    </div>
  `,
  styles: `
    .confirm {
      display: flex;
      flex-direction: column;
      gap: var(--space-3);
      width: 420px;
      max-width: calc(100vw - 32px);
      padding: var(--space-4);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-md);
      background: var(--color-bg);
      box-shadow: 0 8px 32px rgb(0 0 0 / 30%);
    }

    .confirm__title {
      font-size: var(--font-size-lg);
      font-weight: 600;
    }

    .confirm__message {
      color: var(--color-text-muted);
      white-space: pre-line;
    }

    .confirm__actions {
      display: flex;
      justify-content: flex-end;
      gap: var(--space-2);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ConfirmDialog {

  protected readonly options = inject<ConfirmOptions>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<boolean>>(DialogRef);
}

/**
 * Vraagt de gebruiker om bevestiging.
 *
 * @returns `true` alleen als de gebruiker op de bevestigknop klikt.
 */
export async function confirm(dialog: Dialog, options: ConfirmOptions): Promise<boolean> {

  // De CDK-container krijgt de rol en de verwijzingen; die zet aria-modal zelf.
  const ref = dialog.open<boolean, ConfirmOptions>(ConfirmDialog, {
    data: options,
    role: 'alertdialog',
    ariaLabelledBy: 'confirm-title',
    ariaDescribedBy: 'confirm-message',
    autoFocus: 'first-tabbable',
    restoreFocus: true,
  });

  return (await firstValueFrom(ref.closed)) === true;
}
