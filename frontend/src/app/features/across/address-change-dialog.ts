import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';

import { openDialog } from '../../shared/ui/open-dialog';
import { parseAddress, sshAddress } from '../remotes/remote-text';

/** Een remote die van adres kan veranderen. */
export interface AddressItem {
  key: string;
  repository: string;
  remote: string;
  url: string;
}

/** De remotes die van HTTPS naar SSH gaan. */
export interface AddressChange {
  items: readonly AddressItem[];
}

/** Een remote en zijn nieuwe adres, om toe te passen. */
export interface AddressUpdate {
  key: string;
  url: string;
}

/**
 * Switch to SSH op Across repositories → Remotes (canvas D35): elk nieuw adres staat er voordat er iets verandert, en wat niet
 * kan staat erbij met de reden. Naar een andere host verhuizen doet Move (canvas D36).
 */
@Component({
  selector: 'app-address-change-dialog',
  template: `
    <div class="dialog dialog--wide change">
      <h2 id="address-change-title" class="dialog__title">Switch to SSH</h2>
      <p id="address-change-message" class="dialog__message">Fetching and pushing then use your SSH key instead of a login or token.</p>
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

  protected readonly preview = computed(() => this.data.items.map((item) => ({ ...item, ...this.next(item) })));
  protected readonly updates = computed<AddressUpdate[]>(() =>
    this.preview().flatMap((line) => (line.to === null ? [] : [{ key: line.key, url: line.to }])),
  );

  private next(item: AddressItem): { to: string | null; why: string } {

    return { to: sshAddress(item.url), why: parseAddress(item.url).protocol === 'ssh' ? 'already SSH' : 'no SSH form of this address' };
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
