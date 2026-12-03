import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { InputText } from '../../shared/ui/field-events';
import { openDialog } from '../../shared/ui/open-dialog';
import { parseAddress, sshAddress, withHost } from '../remotes/remote-text';

/** Een remote die van adres kan veranderen. */
export interface AddressItem {
  key: string;
  repository: string;
  remote: string;
  url: string;
}

/** Wat er verandert: een andere host (GitHub → Codeberg) of van HTTPS naar SSH. */
export interface AddressChange {
  mode: 'host' | 'ssh';
  items: readonly AddressItem[];
}

/** Een remote en zijn nieuwe adres, om toe te passen. */
export interface AddressUpdate {
  key: string;
  url: string;
}

/**
 * Change host… en Switch to SSH op Across repositories → Remotes (canvas D35): elk nieuw adres staat er voordat er iets
 * verandert, en wat niet kan staat erbij met de reden. Alleen het adres hier verandert; op de nieuwe forge wordt niets aangemaakt.
 */
@Component({
  selector: 'app-address-change-dialog',
  imports: [InputText],
  template: `
    <div class="dialog dialog--wide change">
      <h2 id="address-change-title" class="dialog__title">{{ data.mode === 'host' ? 'Change host' : 'Switch to SSH' }}</h2>
      <p id="address-change-message" class="dialog__message">
        @if (data.mode === 'host') {
          The same projects on another server, for example after moving from GitHub to Codeberg. Only the addresses here change: the
          repositories are not created on the new host.
        } @else {
          Fetching and pushing then use your SSH key instead of a login or token.
        }
      </p>
      @if (data.mode === 'host') {
        <label class="change__host">
          <span>New host</span>
          <input
            class="field__input mono"
            autocomplete="off"
            spellcheck="false"
            placeholder="codeberg.org"
            [value]="host()"
            (appInput)="host.set($event)"
          />
        </label>
      }
      <ul class="change__list" aria-label="Preview">
        @for (line of preview(); track line.key) {
          <li class="change__item" [class.change__item--same]="line.to === null">
            <span class="change__who"><b>{{ line.repository }}</b> · <span class="mono">{{ line.remote }}</span></span>
            <span class="mono change__from">{{ line.url }}</span>
            @if (line.to; as to) {
              <span class="mono change__to">→ {{ to }}</span>
            } @else {
              <span class="change__why">stays: {{ line.why }}</span>
            }
          </li>
        }
      </ul>
      <div class="dialog__actions">
        <button type="button" class="button" (click)="ref.close(null)">Cancel</button>
        <button type="button" class="button button--primary" [disabled]="updates().length === 0" (click)="ref.close(updates())">
          Change {{ updates().length }} {{ updates().length === 1 ? 'address' : 'addresses' }}
        </button>
      </div>
    </div>
  `,
  styles: `
    .change__host {
      display: grid;
      grid-template-columns: 72px minmax(0, 1fr);
      align-items: center;
      gap: var(--space-3);
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    .change__list {
      display: flex;
      flex-direction: column;
      max-height: 320px;
      margin: 0;
      overflow: auto;
      padding: 0;
      border: 1px solid var(--color-border);
      border-radius: 8px;
      list-style: none;
    }

    .change__item {
      display: flex;
      flex-direction: column;
      gap: 2px;
      padding: 8px 12px;
      font-size: var(--font-size-sm);

      & + & {
        border-top: 1px solid var(--color-border);
      }

      &--same {
        color: var(--color-text-muted);
      }
    }

    .change__from,
    .change__why {
      color: var(--color-text-muted);
      overflow-wrap: anywhere;
    }

    .change__to {
      color: var(--color-accent);
      overflow-wrap: anywhere;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AddressChangeDialog {

  protected readonly data = inject<AddressChange>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<AddressUpdate[] | null>>(DialogRef);

  protected readonly host = signal('');

  protected readonly preview = computed(() => this.data.items.map((item) => ({ ...item, ...this.next(item) })));
  protected readonly updates = computed<AddressUpdate[]>(() =>
    this.preview().flatMap((line) => (line.to === null ? [] : [{ key: line.key, url: line.to }])),
  );

  private next(item: AddressItem): { to: string | null; why: string } {

    const address = parseAddress(item.url);

    if (this.data.mode === 'ssh') {
      const to = sshAddress(item.url);

      return { to, why: address.protocol === 'ssh' ? 'already SSH' : 'no SSH form of this address' };
    }

    const host = this.host().trim();
    const to = withHost(item.url, host);

    return { to, why: host === '' ? 'type the new host above' : address.host === host.toLowerCase() ? 'already on this host' : 'no host to change' };
  }
}

/** Laat elk nieuw adres zien; geeft wat er moet veranderen, of `null` bij Cancel. */
export async function changeAddresses(dialog: Dialog, change: AddressChange): Promise<AddressUpdate[] | null> {

  return (await openDialog<AddressUpdate[] | null, AddressChange>(dialog, AddressChangeDialog, {
    data: change,
    ariaLabelledBy: 'address-change-title',
    ariaDescribedBy: 'address-change-message',
    autoFocus: 'first-tabbable',
  })) ?? null;
}
