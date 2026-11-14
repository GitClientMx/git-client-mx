import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';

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
}

/** Het resultaat van een invoerdialoog. */
export interface PromptResult {
  value: string;
  checked: boolean;
}

/**
 * Een dialoog met één tekstveld en eventueel een vinkje. Enter bevestigt, Escape annuleert; leeg
 * bevestigen kan niet.
 */
@Component({
  selector: 'app-prompt-dialog',
  template: `
    <form class="prompt" (submit)="submit($event)">
      <h2 id="prompt-title" class="prompt__title">{{ options.title }}</h2>
      <label class="prompt__label" for="prompt-input">{{ options.label }}</label>
      <input
        id="prompt-input"
        class="prompt__input"
        autocomplete="off"
        spellcheck="false"
        cdkFocusInitial
        [value]="value()"
        (input)="value.set($any($event.target).value)"
      />
      @if (options.hint) {
        <p class="prompt__hint">{{ options.hint }}</p>
      }
      @if (options.checkbox; as checkbox) {
        <label class="prompt__check">
          <input type="checkbox" [checked]="checked()" (change)="checked.set($any($event.target).checked)" />
          {{ checkbox.label }}
        </label>
      }
      <div class="prompt__actions">
        <button type="button" class="button" (click)="ref.close(null)">Cancel</button>
        <button type="submit" class="button button--primary" [disabled]="value().trim() === ''">{{ options.confirm }}</button>
      </div>
    </form>
  `,
  styles: `
    .prompt {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
      width: 440px;
      max-width: calc(100vw - 32px);
      padding: var(--space-4);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-md);
      background: var(--color-bg);
      box-shadow: 0 8px 32px rgb(0 0 0 / 30%);
    }

    .prompt__title {
      margin-bottom: var(--space-1);
      font-size: var(--font-size-lg);
      font-weight: 600;
    }

    .prompt__label,
    .prompt__hint {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    .prompt__input {
      padding: var(--space-1) var(--space-2);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-sm);
      background: var(--color-bg);
      color: var(--color-text);
      font: inherit;
      user-select: text;
    }

    .prompt__check {
      display: flex;
      align-items: center;
      gap: var(--space-2);
    }

    .prompt__actions {
      display: flex;
      justify-content: flex-end;
      gap: var(--space-2);
      margin-top: var(--space-2);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PromptDialog {

  protected readonly options = inject<PromptOptions>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<PromptResult | null>>(DialogRef);
  protected readonly value = signal(this.options.value ?? '');
  protected readonly checked = signal(this.options.checkbox?.value ?? false);

  protected submit(event: Event): void {

    event.preventDefault();

    if (this.value().trim() !== '') {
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

  const ref = dialog.open<PromptResult | null, PromptOptions>(PromptDialog, { data: options, ariaLabelledBy: 'prompt-title', restoreFocus: true });

  return (await firstValueFrom(ref.closed)) ?? null;
}
