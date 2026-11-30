import { Clipboard } from '@angular/cdk/clipboard';
import { Injectable, inject } from '@angular/core';

import { ToastStore } from '../../core/state/toast-store';

/**
 * Kopieert iets naar het klembord en zegt het met een toast ("Copied the commit hash."), of dat het
 * niet lukte. Voor een knop of menu-item dat alleen kopieert. Kopiëren in een editor, de terminal of
 * het tekstmenu blijft stil, zoals Ctrl+C overal; een knop die zijn eigen label in "Copied" verandert,
 * zegt het al zelf.
 */
@Injectable({ providedIn: 'root' })
export class CopyText {

  private readonly clipboard = inject(Clipboard);
  private readonly toasts = inject(ToastStore);

  /**
   * Zet `text` op het klembord; `what` zegt in de melding wat het was ("the commit hash"). Past
   * "Copied the commit hash." niet, bijvoorbeeld omdat er uitleg bij moet over wat je er nu mee doet,
   * geef dan `success` mee: die tekst komt in plaats daarvan. De foutmelding blijft dezelfde.
   *
   * @returns of het gelukt is
   */
  copy(text: string, what: string, success?: string): boolean {

    if (this.clipboard.copy(text)) {
      this.toasts.success(success ?? `Copied ${what}.`);

      return true;
    }

    this.toasts.error(`Could not copy ${what} to the clipboard.`);

    return false;
  }
}
