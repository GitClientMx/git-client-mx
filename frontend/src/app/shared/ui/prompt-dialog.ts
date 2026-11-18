import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { inputValue } from '../format';
import { openDialog } from './open-dialog';

/** Wat een invoerdialoog toont. */
export interface PromptOptions {
  title: string;
  label: string;
  value?: string;
  /** Tekst van de knop die bevestigt, zoals "Create". */
  confirm: string;
  /** Een extra keuze onder het veld, zoals "Switch to the new branch right away". */
  checkbox?: { label: string; value: boolean };
  /** Een toelichting onder het veld. */
  hint?: string;
  /**
   * De invoer is een commando: één regel, maar vaak lang. De dialoog is dan breder en het veld laat
   * de tekst doorlopen over een paar regels, in plaats van hem opzij te schuiven. Enter bevestigt.
   */
  command?: boolean;
  /** Leeg bevestigen mag, om een instelling te wissen; dan zegt de hint wat leeg betekent. */
  optional?: boolean;
}

/** Het resultaat van een invoerdialoog. */
export interface PromptResult {
  value: string;
  checked: boolean;
}

/**
 * Een dialoog met één tekstveld en eventueel een vinkje. Enter bevestigt, Escape annuleert; leeg
 * bevestigen kan alleen met `optional`.
 */
@Component({
  selector: 'app-prompt-dialog',
  template: `
    <form class="dialog prompt" [class.dialog--narrow]="!options.command" [class.dialog--wide]="options.command" (submit)="submit($event)">
      <h2 id="prompt-title" class="dialog__title">{{ options.title }}</h2>
      <label class="dialog__hint" for="prompt-input">{{ options.label }}</label>
      @if (options.command) {
        <textarea
          id="prompt-input"
          class="field__input prompt__command"
          rows="3"
          autocomplete="off"
          spellcheck="false"
          cdkFocusInitial
          [value]="value()"
          (input)="input($event)"
          (keydown.enter)="submit($event)"
        ></textarea>
      } @else {
        <input
          id="prompt-input"
          class="field__input"
          autocomplete="off"
          spellcheck="false"
          cdkFocusInitial
          [value]="value()"
          (input)="input($event)"
        />
      }
      @if (options.hint) {
        <p class="dialog__hint">{{ options.hint }}</p>
      }
      @if (options.checkbox; as checkbox) {
        <label class="dialog__option">
          <input type="checkbox" [checked]="checked()" (change)="checked.set($any($event.target).checked)" />
          {{ checkbox.label }}
        </label>
      }
      <div class="dialog__actions">
        <button type="button" class="button" (click)="ref.close(null)">Cancel</button>
        <button type="submit" class="button button--primary" [disabled]="!canSubmit()">{{ options.confirm }}</button>
      </div>
    </form>
  `,
  // Alleen in de hoogte: breder dan de dialoog kan het veld niet.
  styles: `
    .prompt__command {
      font-family: var(--font-mono);
      font-size: var(--font-size-sm);
      resize: vertical;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PromptDialog {

  protected readonly options = inject<PromptOptions>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<PromptResult | null>>(DialogRef);
  protected readonly value = signal(this.options.value ?? '');
  protected readonly checked = signal(this.options.checkbox?.value ?? false);
  protected readonly canSubmit = computed(() => this.options.optional === true || this.value().trim() !== '');

  /**
   * Een commando blijft één regel, zoals in een gewoon tekstveld: een regeleinde, ook uit geplakte
   * tekst, wordt een spatie. De backend weigert een commando met een regeleinde.
   */
  protected input(event: Event): void {

    const text = inputValue(event);

    this.value.set(this.options.command ? text.replace(/\r?\n/g, ' ') : text);
  }

  protected submit(event: Event): void {

    event.preventDefault();

    if (this.canSubmit()) {
      this.ref.close({ value: this.value().trim(), checked: this.checked() });
    }
  }
}

/**
 * Vraagt de gebruiker om een tekst.
 *
 * @returns de invoer, of `null` bij annuleren.
 */
export async function prompt(dialog: Dialog, options: PromptOptions): Promise<PromptResult | null> {

  return (await openDialog<PromptResult | null, PromptOptions>(dialog, PromptDialog, { data: options, ariaLabelledBy: 'prompt-title' })) ?? null;
}
