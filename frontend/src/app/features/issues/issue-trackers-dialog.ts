import { Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';

import { IssueStore } from '../../core/state/issue-store';
import { AppError } from '../../core/wails/app-error';
import { describeErrorDetailed } from '../../core/wails/error-messages';
import { inputValue } from '../../shared/format';
import { Icon } from '../../shared/ui/icon';
import { openDialog } from '../../shared/ui/open-dialog';

/** Een regel in de dialoog. `id` houdt de velden op hun plek als er een regel weggaat. */
interface Row {
  id: number;
  prefix: string;
  url: string;
}

/**
 * Bewerkt de trackers van de repository: per regel een voorvoegsel (PROJ) en het adres van een issue, met `{id}` voor de
 * sleutel. `#123` hoort bij de forge en heeft geen instelling nodig. Opslaan blijft in de dialoog als de backend een regel
 * weigert, zodat de invoer niet verloren gaat.
 */
@Component({
  selector: 'app-issue-trackers-dialog',
  imports: [Icon],
  template: `
    <form class="dialog dialog--wide trackers" (submit)="save($event)">
      <h2 id="trackers-title" class="dialog__title">Issue trackers</h2>
      <p id="trackers-message" class="dialog__message">
        Keys like PROJ-45 in commit messages become links. #123 already links to the issues of the forge of this repository.
      </p>
      @if (rows().length > 0) {
        <div class="trackers__row trackers__labels" aria-hidden="true">
          <span>Prefix</span>
          <span>Address of an issue</span>
        </div>
      }
      @for (row of rows(); track row.id; let index = $index) {
        <div class="trackers__row">
          <input
            class="field__input trackers__prefix"
            autocomplete="off"
            spellcheck="false"
            placeholder="PROJ"
            [attr.aria-label]="'Prefix ' + (index + 1)"
            [value]="row.prefix"
            (input)="edit(row, 'prefix', $event)"
          />
          <input
            class="field__input"
            autocomplete="off"
            spellcheck="false"
            placeholder="https://jira.example.com/browse/&#123;id&#125;"
            [attr.aria-label]="'Address ' + (index + 1)"
            [value]="row.url"
            (input)="edit(row, 'url', $event)"
          />
          <button type="button" class="button button--small" title="Remove" [attr.aria-label]="'Remove tracker ' + (index + 1)" (click)="remove(row)">
            <app-icon name="close" [size]="14" />
          </button>
        </div>
      }
      <div>
        <button type="button" class="button button--small" (click)="add()">
          <app-icon name="plus" [size]="14" />
          Add tracker
        </button>
      </div>
      <p class="dialog__hint">
        &#123;id&#125; becomes the whole key, so PROJ-45 opens https://jira.example.com/browse/PROJ-45. The prefix is capital letters and
        digits. The app only makes the link; it does not read the tracker.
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
    .trackers__row {
      display: grid;
      grid-template-columns: 1fr 4fr auto;
      align-items: center;
      gap: var(--space-2);
    }

    .trackers__labels {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    .trackers__prefix {
      font-family: var(--font-mono);
      font-size: var(--font-size-sm);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class IssueTrackersDialog {

  protected readonly store = inject(IssueStore);
  protected readonly ref = inject<DialogRef<boolean>>(DialogRef);

  private nextId = 0;
  /** Zonder trackers meteen een lege regel: daar komt de eerste. */
  protected readonly rows = signal<Row[]>(this.initialRows());
  protected readonly error = signal<string | null>(null);

  protected add(): void {

    this.rows.update((rows) => [...rows, this.row('', '')]);
  }

  protected remove(row: Row): void {

    this.rows.update((rows) => rows.filter((other) => other.id !== row.id));
  }

  protected edit(row: Row, field: 'prefix' | 'url', event: Event): void {

    const value = inputValue(event);

    this.rows.update((rows) => rows.map((other) => (other.id === row.id ? { ...other, [field]: value } : other)));
  }

  /** Bewaart de regels in deze volgorde; lege regels laat de backend weg. */
  protected async save(event: Event): Promise<void> {

    event.preventDefault();
    this.error.set(null);

    const error = await this.store.save(this.rows().map(({ prefix, url }) => ({ prefix, url })));

    if (error === null) {
      this.ref.close(true);
    } else {
      this.error.set(errorText(error));
    }
  }

  private initialRows(): Row[] {

    const trackers = this.store.trackers();

    return trackers.length === 0 ? [this.row('', '')] : trackers.map((tracker) => this.row(tracker.prefix, tracker.url));
  }

  private row(prefix: string, url: string): Row {

    return { id: this.nextId++, prefix, url };
  }
}

/** Een geweigerde regel zegt zelf wat er mis is, zoals: the address for PROJ must contain {id} once. */
function errorText(error: AppError): string {

  return error.code === 'invalid_argument' && error.detail ? `Not saved: ${error.detail}.` : describeErrorDetailed(error);
}

/**
 * Opent de dialoog met de trackers van de repository in de tab.
 *
 * @returns `true` als de gebruiker ze bewaarde.
 */
export async function editIssueTrackers(dialog: Dialog): Promise<boolean> {

  return (await openDialog<boolean>(dialog, IssueTrackersDialog, { ariaLabelledBy: 'trackers-title', ariaDescribedBy: 'trackers-message' })) === true;
}
