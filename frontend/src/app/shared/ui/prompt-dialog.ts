import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { toAppError } from '../../core/wails/app-error';
import { describeError } from '../../core/wails/error-messages';
import { inputValue } from '../format';
import { openDialog } from './open-dialog';

/** Eén keuze in de keuzelijst van een invoerdialoog. */
export interface PromptChoice {
  value: string;
  label: string;
}

/** Wat een invoerdialoog toont. */
export interface PromptOptions {
  title: string;
  label: string;
  value?: string;
  /** Tekst van de knop die bevestigt, zoals "Create". */
  confirm: string;
  /** Een extra keuze onder het veld, zoals "Switch to the new branch right away". */
  checkbox?: { label: string; value: boolean };
  /**
   * Een keuzelijst onder het vinkje, zoals de WSL-distributie. Met `whenChecked` is hij alleen te
   * kiezen als het vinkje aan staat: de keuze hoort dan bij het vinkje.
   */
  select?: { label: string; options: PromptChoice[]; value: string; whenChecked?: boolean };
  /** Een toelichting onder het veld. */
  hint?: string;
  /**
   * De invoer is een commando: één regel, maar vaak lang. De dialoog is dan breder en het veld laat
   * de tekst doorlopen over een paar regels, in plaats van hem opzij te schuiven. Enter bevestigt.
   */
  command?: boolean;
  /**
   * Een knop onder het veld die een voorstel in het veld zet, zoals een branchnaam van een model. `run` geeft de tekst,
   * `null` als er niets te zetten is (de gebruiker annuleerde); een fout komt als melding onder de knop.
   */
  suggest?: { label: string; run: () => Promise<string | null> };
  /** Leeg bevestigen mag, om een instelling te wissen; dan zegt de hint wat leeg betekent. */
  optional?: boolean;
}

/** Het resultaat van een invoerdialoog. */
export interface PromptResult {
  value: string;
  checked: boolean;
  /** De waarde uit de keuzelijst; leeg zonder keuzelijst. */
  selected: string;
}

/**
 * Een dialoog met één tekstveld en eventueel een vinkje en een keuzelijst. Enter bevestigt, Escape
 * annuleert; leeg bevestigen kan alleen met `optional`.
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
      @if (options.suggest; as suggest) {
        <div class="prompt__suggest">
          <button type="button" class="button button--small" [disabled]="suggesting()" [attr.aria-busy]="suggesting()" (click)="suggestValue(suggest)">
            {{ suggesting() ? 'Thinking…' : suggest.label }}
          </button>
          @if (suggestError(); as message) {
            <p class="dialog__hint dialog__error" role="alert">{{ message }}</p>
          }
        </div>
      }
      @if (options.checkbox; as checkbox) {
        <label class="dialog__option">
          <input type="checkbox" [checked]="checked()" (change)="checked.set($any($event.target).checked)" />
          {{ checkbox.label }}
        </label>
      }
      @if (options.select; as select) {
        <label class="dialog__hint" for="prompt-select">{{ select.label }}</label>
        <select id="prompt-select" class="field__input" [disabled]="select.whenChecked === true && !checked()" (change)="choose($event)">
          @for (choice of select.options; track choice.value) {
            <option [value]="choice.value" [selected]="choice.value === selected()">{{ choice.label }}</option>
          }
        </select>
      }
      <div class="dialog__actions">
        <button type="button" class="button" (click)="ref.close(null)">Cancel</button>
        <button type="submit" class="button button--primary" [disabled]="!canSubmit()">{{ options.confirm }}</button>
      </div>
    </form>
  `,
  // Alleen in de hoogte: breder dan de dialoog kan het veld niet.
  styles: `
    .prompt__suggest {
      display: flex;
      flex-direction: column;
      align-items: flex-start;
      gap: var(--space-1);
    }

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
  protected readonly selected = signal(this.options.select?.value ?? '');
  protected readonly suggesting = signal(false);
  protected readonly suggestError = signal<string | null>(null);
  protected readonly canSubmit = computed(() => this.options.optional === true || this.value().trim() !== '');

  /**
   * Een commando blijft één regel, zoals in een gewoon tekstveld: een regeleinde, ook uit geplakte
   * tekst, wordt een spatie. De backend weigert een commando met een regeleinde.
   */
  protected input(event: Event): void {

    const text = inputValue(event);

    this.value.set(this.options.command ? text.replace(/\r?\n/g, ' ') : text);
  }

  protected async suggestValue(suggest: NonNullable<PromptOptions['suggest']>): Promise<void> {

    this.suggesting.set(true);
    this.suggestError.set(null);

    try {
      const text = await suggest.run();

      if (text !== null && text !== '') {
        this.value.set(text);
      }
    } catch (error) {
      this.suggestError.set(describeError(toAppError(error)));
    } finally {
      this.suggesting.set(false);
    }
  }

  protected choose(event: Event): void {

    this.selected.set((event.target as HTMLSelectElement).value);
  }

  protected submit(event: Event): void {

    event.preventDefault();

    if (this.canSubmit()) {
      this.ref.close({ value: this.value().trim(), checked: this.checked(), selected: this.selected() });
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
