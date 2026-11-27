import { Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';

import { IssueStore } from '../../core/state/issue-store';
import { AppError } from '../../core/wails/app-error';
import { describeErrorDetailed } from '../../core/wails/error-messages';
import { inputValue } from '../../shared/format';
import { confirm } from '../../shared/ui/confirm-dialog';
import { Icon } from '../../shared/ui/icon';
import { openDialog } from '../../shared/ui/open-dialog';

/** Een regel in de dialoog. `id` houdt de velden op hun plek als er een regel weggaat. */
interface Row {
  id: number;
  prefix: string;
  url: string;
  /** De API-koppeling: leeg, `jira-cloud`, `jira-dc` of `linear`. */
  kind: string;
  base: string;
  email: string;
  allowPrivate: boolean;
  /** Wat de gebruiker nu intikte; leeg laat de sleutel in de kluis staan. */
  token: string;
  hasToken: boolean;
}

/** De tekstvelden van een regel. */
type TextField = 'prefix' | 'url' | 'base' | 'email' | 'token';

/** De keuzes voor de koppeling, met de naam die de gebruiker kent. */
const CONNECTIONS = [
  { kind: '', label: 'Link only' },
  { kind: 'jira-cloud', label: 'Jira Cloud' },
  { kind: 'jira-dc', label: 'Jira Data Center' },
  { kind: 'linear', label: 'Linear' },
] as const;

/**
 * Bewerkt de trackers van de repository: per regel een voorvoegsel (PROJ) en het adres van een issue, met `{id}` voor de
 * sleutel, en optioneel een API-koppeling (Jira of Linear) waarmee de app titel en stand ophaalt. De sleutel van de koppeling
 * gaat naar de kluis en komt niet terug. Een Jira op een privé-adres vraagt eerst een bevestiging. `#123` hoort bij de forge
 * en heeft geen instelling nodig. Opslaan blijft in de dialoog als de backend een regel weigert, zodat de invoer niet verloren
 * gaat.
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
          <span>Connection</span>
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
          <select class="field__input" [attr.aria-label]="'Connection ' + (index + 1)" (change)="choose(row, $event)">
            @for (connection of connections; track connection.kind) {
              <option [value]="connection.kind" [selected]="connection.kind === row.kind">{{ connection.label }}</option>
            }
          </select>
          <button type="button" class="button button--small" title="Remove" [attr.aria-label]="'Remove tracker ' + (index + 1)" (click)="remove(row)">
            <app-icon name="close" [size]="14" />
          </button>
        </div>
        @if (row.kind !== '') {
          <div class="trackers__api">
            @if (row.kind !== 'linear') {
              <input
                class="field__input"
                autocomplete="off"
                spellcheck="false"
                placeholder="https://acme.atlassian.net"
                [attr.aria-label]="'Jira address ' + (index + 1)"
                [value]="row.base"
                (input)="edit(row, 'base', $event)"
              />
            }
            @if (row.kind === 'jira-cloud') {
              <input
                class="field__input"
                type="email"
                autocomplete="off"
                spellcheck="false"
                placeholder="you@example.com"
                [attr.aria-label]="'E-mail ' + (index + 1)"
                [value]="row.email"
                (input)="edit(row, 'email', $event)"
              />
            }
            <input
              class="field__input"
              type="password"
              autocomplete="off"
              spellcheck="false"
              [placeholder]="row.hasToken ? 'Saved: type to replace' : tokenHint(row.kind)"
              [attr.aria-label]="'Key ' + (index + 1)"
              [value]="row.token"
              (input)="edit(row, 'token', $event)"
            />
            @if (row.kind !== 'linear') {
              <label class="trackers__private">
                <input type="checkbox" [attr.aria-label]="'Own network ' + (index + 1)" [checked]="row.allowPrivate" (change)="allow(row, $event)" />
                This server is on my own network
              </label>
            }
          </div>
        }
      }
      <div>
        <button type="button" class="button button--small" (click)="add()">
          <app-icon name="plus" [size]="14" />
          Add tracker
        </button>
      </div>
      <p class="dialog__hint">
        &#123;id&#125; becomes the whole key, so PROJ-45 opens https://jira.example.com/browse/PROJ-45. The prefix is capital letters and
        digits. Without a connection the app only makes the link. With one, it reads the title and status of an issue from Jira or
        Linear when you point at the key or use New agent from issue. The key is kept encrypted on this computer and goes only to
        that tracker.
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
      grid-template-columns: 1fr 4fr 2fr auto;
      align-items: center;
      gap: var(--space-2);
    }

    .trackers__api {
      display: grid;
      grid-template-columns: 1fr 1fr;
      gap: var(--space-2);
      margin-bottom: var(--space-2);
    }

    .trackers__private {
      grid-column: 1 / -1;
      font-size: var(--font-size-sm);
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
  protected readonly connections = CONNECTIONS;

  private readonly dialog = inject(Dialog);
  private nextId = 0;
  /** Zonder trackers meteen een lege regel: daar komt de eerste. */
  protected readonly rows = signal<Row[]>(this.initialRows());
  protected readonly error = signal<string | null>(null);

  protected add(): void {

    this.rows.update((rows) => [...rows, this.row({})]);
  }

  protected remove(row: Row): void {

    this.rows.update((rows) => rows.filter((other) => other.id !== row.id));
  }

  protected edit(row: Row, field: TextField, event: Event): void {

    this.change(row, { [field]: inputValue(event) });
  }

  protected choose(row: Row, event: Event): void {

    this.change(row, { kind: (event.target as HTMLSelectElement).value });
  }

  protected allow(row: Row, event: Event): void {

    this.change(row, { allowPrivate: (event.target as HTMLInputElement).checked });
  }

  /** Wat de gebruiker in het veld van de sleutel ziet voor hij iets typt. */
  protected tokenHint(kind: string): string {

    if (kind === 'jira-cloud') {
      return 'API token';
    }

    return kind === 'jira-dc' ? 'Personal access token' : 'API key';
  }

  /** Bewaart de regels in deze volgorde; lege regels laat de backend weg. */
  protected async save(event: Event): Promise<void> {

    event.preventDefault();
    this.error.set(null);

    const rows = this.rows();
    const privateRow = rows.find((row) => row.kind !== '' && row.kind !== 'linear' && row.allowPrivate);

    // Een privé-adres vraagt de app pas na een ja dat zegt wat er gebeurt en waar.
    if (privateRow !== undefined && !(await this.confirmPrivate(privateRow))) {
      return;
    }

    const error = await this.store.save(
      rows.map(({ prefix, url, kind, base, email, allowPrivate, token, hasToken }) => ({ prefix, url, kind, base, email, allowPrivate, token, hasToken })),
    );

    if (error === null) {
      this.ref.close(true);
    } else {
      this.error.set(errorText(error));
    }
  }

  private confirmPrivate(row: Row): Promise<boolean> {

    return confirm(this.dialog, {
      title: 'Allow a server on your own network?',
      message:
        `The app will send requests to ${row.base.trim()}, which may be on your own network or this computer, and send your key for ` +
        `${row.prefix.trim().toUpperCase()} along with them. Only continue if you run this server yourself.`,
      confirm: 'Allow',
      danger: true,
    });
  }

  private change(row: Row, change: Partial<Row>): void {

    this.rows.update((rows) => rows.map((other) => (other.id === row.id ? { ...other, ...change } : other)));
  }

  private initialRows(): Row[] {

    const trackers = this.store.trackers();

    return trackers.length === 0 ? [this.row({})] : trackers.map((tracker) => this.row(tracker));
  }

  /** Een regel uit een tracker. De sleutel zelf komt nooit terug uit de backend: hij begint leeg. */
  private row(from: Partial<Row>): Row {

    return { id: this.nextId++, prefix: '', url: '', kind: '', base: '', email: '', allowPrivate: false, hasToken: false, ...from, token: '' };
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
