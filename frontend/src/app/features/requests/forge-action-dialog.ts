import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { inputValue } from '../../shared/format';
import { openDialog } from '../../shared/ui/open-dialog';

/** Eén manier om te kiezen, zoals een manier van mergen. */
export interface ForgeActionChoice {
  value: string;
  label: string;
  description: string;
}

/** Wat de bevestiging van een handeling op de forge toont. */
export interface ForgeActionOptions {
  title: string;
  /** Precies wat er gebeurt en waar: "Merge pull request #4 into main on codeberg.org/team/app." */
  summary: string;
  /** Een keuze, zoals de manier van mergen. */
  choices?: { label: string; options: ForgeActionChoice[]; value: string };
  /** Een tekstveld, zoals de reactie die geplaatst wordt. */
  text?: { label: string; value?: string; required: boolean };
  /** Vinkjes, zoals de branch opruimen. */
  checks?: { value: string; label: string; checked: boolean }[];
  /** Iets dat de gebruiker moet weten, zoals dat GitLab de manier bepaalt. */
  note?: string;
  /** Tekst van de knop die bevestigt, zoals "Merge". */
  confirm: string;
  /** Rood maken: de handeling is niet terug te draaien. */
  danger?: boolean;
}

/** Wat de gebruiker koos. */
export interface ForgeActionResult {
  choice: string;
  text: string;
  /** De waarden van de vinkjes die aan staan. */
  checks: string[];
}

/**
 * De bevestiging bij een handeling die iets op de forge verandert (mergen, reageren, goedkeuren): zegt wat er gebeurt en
 * waar, vraagt zo nodig om een keuze of een tekst, en doet niets voor de gebruiker op de knop klikt. De focus begint op Cancel.
 */
@Component({
  selector: 'app-forge-action-dialog',
  template: `
    <form class="dialog dialog--narrow action" (submit)="submit($event)">
      <h2 id="action-title" class="dialog__title">{{ options.title }}</h2>
      <p id="action-summary" class="dialog__message action__summary">{{ options.summary }}</p>
      @if (options.choices; as choices) {
        <fieldset class="action__choices">
          <legend class="dialog__hint">{{ choices.label }}</legend>
          @for (choice of choices.options; track choice.value) {
            <label class="dialog__option action__choice">
              <input type="radio" name="action-choice" [value]="choice.value" [checked]="choice.value === picked()" (change)="picked.set(choice.value)" />
              <span>
                <strong>{{ choice.label }}</strong>
                <span class="dialog__hint action__description">{{ choice.description }}</span>
              </span>
            </label>
          }
        </fieldset>
      }
      @if (options.text; as text) {
        <label class="dialog__hint" for="action-text">{{ text.label }}</label>
        <textarea id="action-text" class="field__input action__text" rows="5" spellcheck="true" [value]="written()" (input)="written.set(value($event))"></textarea>
      }
      @for (check of options.checks ?? []; track check.value) {
        <label class="dialog__option">
          <input type="checkbox" [checked]="ticked().has(check.value)" (change)="tick(check.value)" />
          {{ check.label }}
        </label>
      }
      @if (options.note) {
        <p class="dialog__hint">{{ options.note }}</p>
      }
      <div class="dialog__actions">
        <button type="button" class="button" cdkFocusInitial (click)="ref.close(null)">Cancel</button>
        <button type="submit" class="button button--primary" [class.button--danger]="options.danger" [disabled]="!canSubmit()">{{ options.confirm }}</button>
      </div>
    </form>
  `,
  styles: `
    .action {
      &__summary {
        white-space: pre-line;
      }

      &__choices {
        display: flex;
        flex-direction: column;
        gap: var(--space-1);
        margin: 0;
        padding: 0;
        border: 0;
      }

      &__description {
        display: block;
        margin: 0;
      }

      &__text {
        resize: vertical;
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ForgeActionDialog {

  protected readonly options = inject<ForgeActionOptions>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<ForgeActionResult | null>>(DialogRef);
  protected readonly picked = signal(this.options.choices?.value ?? '');
  protected readonly written = signal(this.options.text?.value ?? '');
  protected readonly ticked = signal<ReadonlySet<string>>(new Set((this.options.checks ?? []).filter((check) => check.checked).map((check) => check.value)));
  protected readonly value = inputValue;
  protected readonly canSubmit = computed(() => {
    const needsText = this.options.text?.required === true;
    const needsChoice = this.options.choices !== undefined;

    return (!needsText || this.written().trim() !== '') && (!needsChoice || this.picked() !== '');
  });

  protected tick(value: string): void {

    this.ticked.update((current) => {
      const next = new Set(current);

      if (!next.delete(value)) {
        next.add(value);
      }

      return next;
    });
  }

  protected submit(event: Event): void {

    event.preventDefault();

    if (this.canSubmit()) {
      this.ref.close({ choice: this.picked(), text: this.written().trim(), checks: [...this.ticked()] });
    }
  }
}

/**
 * Vraagt de gebruiker om een handeling op de forge te bevestigen.
 *
 * @returns wat hij koos, of `null` bij annuleren.
 */
export async function confirmForgeAction(dialog: Dialog, options: ForgeActionOptions): Promise<ForgeActionResult | null> {

  return (await openDialog<ForgeActionResult | null, ForgeActionOptions>(dialog, ForgeActionDialog, {
    data: options,
    role: 'alertdialog',
    ariaLabelledBy: 'action-title',
    ariaDescribedBy: 'action-summary',
  })) ?? null;
}
