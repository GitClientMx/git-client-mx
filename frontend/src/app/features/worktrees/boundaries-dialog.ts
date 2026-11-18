import { Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';

import { BoundaryStore } from '../../core/state/boundary-store';
import { AppError } from '../../core/wails/app-error';
import { describeErrorDetailed } from '../../core/wails/error-messages';
import { inputValue } from '../../shared/format';
import { Icon } from '../../shared/ui/icon';
import { openDialog } from '../../shared/ui/open-dialog';

/** Een regel in de dialoog. `id` houdt de velden op hun plek als er een regel weggaat. */
interface Row {
  id: number;
  pattern: string;
  reason: string;
}

/**
 * Bewerkt de grenzen voor agents van de repository: per regel een patroon en de reden. Opslaan
 * blijft in de dialoog als de backend een patroon weigert, zodat de invoer niet verloren gaat.
 */
@Component({
  selector: 'app-boundaries-dialog',
  imports: [Icon],
  template: `
    <form class="dialog dialog--wide boundaries" (submit)="save($event)">
      <h2 id="boundaries-title" class="dialog__title">Boundaries for agents</h2>
      <p id="boundaries-message" class="dialog__message">
        Files agents should not change without your OK, and why. who_edits tells an agent before it starts, this view marks a worktree that
        changes them anyway, and merging asks you once more.
      </p>
      @if (rows().length > 0) {
        <div class="boundaries__row boundaries__labels" aria-hidden="true">
          <span>Path</span>
          <span>Reason</span>
        </div>
      }
      @for (row of rows(); track row.id; let index = $index) {
        <div class="boundaries__row">
          <input
            class="field__input boundaries__pattern"
            autocomplete="off"
            spellcheck="false"
            placeholder="database/migrations/**"
            [attr.aria-label]="'Path ' + (index + 1)"
            [value]="row.pattern"
            (input)="edit(row, 'pattern', $event)"
          />
          <input
            class="field__input"
            autocomplete="off"
            placeholder="Why: for the agent and for you"
            [attr.aria-label]="'Reason ' + (index + 1)"
            [value]="row.reason"
            (input)="edit(row, 'reason', $event)"
          />
          <button type="button" class="button button--small" title="Remove" [attr.aria-label]="'Remove boundary ' + (index + 1)" (click)="remove(row)">
            <app-icon name="close" [size]="14" />
          </button>
        </div>
      }
      <div>
        <button type="button" class="button button--small" (click)="add()">
          <app-icon name="plus" [size]="14" />
          Add boundary
        </button>
      </div>
      <p class="dialog__hint">
        Paths work like .gitignore: * within a folder, ** across folders, and a folder covers everything in it, so composer.lock or
        .github/** or database/migrations. Not case-sensitive. Stored in the app, not in the repository, so an agent cannot loosen them in its
        branch.
      </p>
      @if (error(); as error) {
        <p class="dialog__error" role="alert">{{ error }}</p>
      }
      <div class="dialog__actions">
        <button type="button" class="button" (click)="ref.close(false)">Cancel</button>
        <button type="submit" class="button button--primary" [disabled]="store.busy()">Save</button>
      </div>
    </form>
  `,
  styles: `
    .boundaries__row {
      display: grid;
      grid-template-columns: 2fr 3fr auto;
      align-items: center;
      gap: var(--space-2);
    }

    .boundaries__labels {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    // Een pad, zoals elders in de app: field__input zet anders de gewone letter terug.
    .boundaries__pattern {
      font-family: var(--font-mono);
      font-size: var(--font-size-sm);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class BoundariesDialog {

  protected readonly store = inject(BoundaryStore);
  protected readonly ref = inject<DialogRef<boolean>>(DialogRef);

  private nextId = 0;
  /** Zonder grenzen meteen een lege regel: daar komt de eerste. */
  protected readonly rows = signal<Row[]>(this.initialRows());
  protected readonly error = signal<string | null>(null);

  protected add(): void {

    this.rows.update((rows) => [...rows, this.row('', '')]);
  }

  protected remove(row: Row): void {

    this.rows.update((rows) => rows.filter((other) => other.id !== row.id));
  }

  protected edit(row: Row, field: 'pattern' | 'reason', event: Event): void {

    const value = inputValue(event);

    this.rows.update((rows) => rows.map((other) => (other.id === row.id ? { ...other, [field]: value } : other)));
  }

  /** Bewaart de regels in deze volgorde; lege regels laat de backend weg. */
  protected async save(event: Event): Promise<void> {

    event.preventDefault();
    // De melding van een vorige poging klopt niet meer zodra de gebruiker opnieuw bewaart.
    this.error.set(null);

    const error = await this.store.save(this.rows().map(({ pattern, reason }) => ({ pattern, reason })));

    if (error === null) {
      this.ref.close(true);
    } else {
      this.error.set(errorText(error));
    }
  }

  private initialRows(): Row[] {

    const boundaries = this.store.boundaries();

    return boundaries.length === 0 ? [this.row('', '')] : boundaries.map((boundary) => this.row(boundary.pattern, boundary.reason));
  }

  private row(pattern: string, reason: string): Row {

    return { id: this.nextId++, pattern, reason };
  }
}

/** Een geweigerde grens zegt zelf wat er mis is, zoals: boundary "[abc": the pattern is malformed. */
function errorText(error: AppError): string {

  return error.code === 'invalid_argument' && error.detail ? `Not saved: ${error.detail}.` : describeErrorDetailed(error);
}

/**
 * Opent de dialoog met de grenzen voor agents van de repository in de tab.
 *
 * @returns `true` als de gebruiker ze bewaarde.
 */
export async function editBoundaries(dialog: Dialog): Promise<boolean> {

  return (await openDialog<boolean>(dialog, BoundariesDialog, { ariaLabelledBy: 'boundaries-title', ariaDescribedBy: 'boundaries-message' })) === true;
}
