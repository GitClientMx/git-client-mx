import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { DialogPosition, openDialog } from './open-dialog';

/** Wat een bevestigingsdialoog toont. */
export interface ConfirmOptions {
  title: string;
  message: string;
  /** Tekst van de knop die bevestigt, zoals "Discard". */
  confirm: string;
  /** Tekst van de knop die annuleert; standaard "Cancel". */
  cancel?: string;
  /** Rood maken: de actie is niet zomaar terug te draaien. */
  danger?: boolean;
  /**
   * Een vinkje onder de vraag. De dialoog zet `value` bij elke klik; de aanroeper leest het na een bevestiging zelf uit
   * het object dat hij meegaf.
   */
  checkbox?: { label: string; value: boolean };
}

/**
 * Een dialoog met een vraag, Annuleren en een bevestigknop. Escape en klikken naast de dialoog
 * annuleren; de focus begint op Annuleren, zodat Enter nooit per ongeluk bevestigt.
 */
@Component({
  selector: 'app-confirm-dialog',
  template: `
    <div class="dialog dialog--narrow confirm">
      <h2 id="confirm-title" class="dialog__title">{{ options.title }}</h2>
      <p id="confirm-message" class="dialog__message confirm__message">{{ options.message }}</p>
      @if (options.checkbox; as box) {
        <label class="confirm__check">
          <input type="checkbox" [checked]="box.value" (change)="box.value = !box.value" />
          <span>{{ box.label }}</span>
        </label>
      }
      <div class="dialog__actions">
        <button type="button" class="button" cdkFocusInitial (click)="ref.close(false)">{{ options.cancel ?? 'Cancel' }}</button>
        <button type="button" class="button button--primary" [class.button--danger]="options.danger" (click)="ref.close(true)">{{ options.confirm }}</button>
      </div>
    </div>
  `,
  styles: `
    .confirm__message {
      white-space: pre-line;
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
export async function confirm(dialog: Dialog, options: ConfirmOptions, position: DialogPosition = {}): Promise<boolean> {

  // De CDK-container krijgt de rol en de verwijzingen; die zet aria-modal zelf.
  return (await openDialog<boolean, ConfirmOptions>(dialog, ConfirmDialog, {
    data: options,
    role: 'alertdialog',
    ariaLabelledBy: 'confirm-title',
    ariaDescribedBy: 'confirm-message',
    autoFocus: 'first-tabbable',
    ...position,
  })) === true;
}
