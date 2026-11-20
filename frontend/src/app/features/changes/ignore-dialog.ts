import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';

import { IgnoreOption } from '../../core/state/changes-store';
import { IgnoreScope } from '../../core/wails/backend';
import { openDialog } from '../../shared/ui/open-dialog';

/** Wat de dialoog nodig heeft. */
interface IgnoreContext {
  path: string;
  options: IgnoreOption[];
}

/** Wat elk bereik betekent, voor de gebruiker. */
const LABELS: Record<IgnoreScope, string> = {
  [IgnoreScope.$zero]: '',
  [IgnoreScope.IgnoreFile]: 'Only this file',
  [IgnoreScope.IgnoreExtension]: 'Every file with this extension, anywhere',
  [IgnoreScope.IgnoreName]: 'Every file with this name, anywhere',
  [IgnoreScope.IgnoreFolder]: 'The whole folder this file is in',
};

/**
 * Kiest wat er genegeerd wordt (ROADMAP 48): dit bestand, de extensie, de naam, of de map. Elke keuze toont
 * de regel die onderaan .gitignore komt. Er verandert niets tot Ignore; Ongedaan maken zet .gitignore terug.
 */
@Component({
  selector: 'app-ignore-dialog',
  template: `
    <div class="dialog dialog--wide ignore">
      <h2 id="ignore-title" class="dialog__title">Ignore {{ context.path }}</h2>
      <p id="ignore-message" class="dialog__message">
        One line is added to the bottom of .gitignore. Git then leaves matching files out of Changes. Files git already tracks stay tracked.
      </p>
      <fieldset class="ignore__options">
        <legend class="dialog__hint">What to ignore</legend>
        @for (option of context.options; track option.scope) {
          <label class="ignore__option">
            <input type="radio" name="ignore-scope" [checked]="selected() === option.scope" (change)="selected.set(option.scope)" />
            <span>{{ label(option.scope) }}</span>
            <code class="ignore__pattern selectable">{{ option.pattern }}</code>
          </label>
        }
      </fieldset>
      <div class="dialog__actions">
        <button type="button" class="button" (click)="ref.close(null)">Cancel</button>
        <button type="button" class="button button--primary" cdkFocusInitial [disabled]="context.options.length === 0" (click)="ref.close(selected())">Ignore</button>
      </div>
    </div>
  `,
  styles: `
    .ignore__options {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
      margin: 0;
      padding: 0;
      border: 0;
    }

    .ignore__option {
      display: grid;
      grid-template-columns: auto 1fr auto;
      align-items: baseline;
      gap: var(--space-2);
      padding: var(--space-1) 0;
      cursor: pointer;
    }

    .ignore__pattern {
      color: var(--color-text-muted);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class IgnoreDialog {

  protected readonly context = inject<IgnoreContext>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<IgnoreScope | null>>(DialogRef);

  /** Begint bij "alleen dit bestand": het kleinste dat kan. */
  protected readonly selected = signal<IgnoreScope>(this.context.options[0]?.scope ?? IgnoreScope.IgnoreFile);

  protected label(scope: IgnoreScope): string {

    return LABELS[scope];
  }
}

/**
 * Vraagt wat er genegeerd moet worden.
 *
 * @returns het bereik, of `null` bij annuleren.
 */
export async function askIgnore(dialog: Dialog, path: string, options: IgnoreOption[]): Promise<IgnoreScope | null> {

  return (await openDialog<IgnoreScope | null, IgnoreContext>(dialog, IgnoreDialog, {
    data: { path, options },
    role: 'dialog',
    ariaLabelledBy: 'ignore-title',
    ariaDescribedBy: 'ignore-message',
  })) ?? null;
}
