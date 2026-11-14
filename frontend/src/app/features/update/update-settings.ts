import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';

import { UpdateStore } from '../../core/state/update-store';
import { describeError } from '../../core/wails/error-messages';
import { openUpdateDialog } from './update-dialog';

/** Bij Instellingen: de versie, vanzelf zoeken aan of uit, en met de hand zoeken. */
@Component({
  selector: 'app-update-settings',
  template: `
    @if (updates.status(); as status) {
      <p>Je hebt versie <strong>{{ status.version }}</strong>.</p>

      @if (!status.supported) {
        <p class="updates__hint">
          Deze build zoekt niet naar updates. Dat doen alleen de builds uit de releases op Codeberg, op Windows; een eigen build werk je bij
          met git en <span class="mono">wails3 build</span>.
        </p>
      } @else {
        <div class="updates__row">
          <label class="updates__toggle">
            <input type="checkbox" [checked]="status.automatic" (change)="onAutomatic($event)" />
            Vanzelf zoeken, bij het starten en daarna elke dag
          </label>
          <button type="button" class="button button--small" [disabled]="updates.checking() || updates.installing()" (click)="updates.check(true)">
            {{ updates.checking() ? 'Zoeken…' : 'Nu zoeken' }}
          </button>
        </div>

        <p class="updates__result" aria-live="polite">
          @if (updates.release(); as release) {
            Versie {{ release.version }} is er.
            <button type="button" class="button button--small button--primary" (click)="open()">Bekijken</button>
          } @else if (updates.checked()) {
            Je hebt de nieuwste versie.
          }
        </p>

        @if (errorMessage(); as message) {
          <p class="updates__error" role="alert">{{ message }}</p>
        }

        <p class="updates__hint">
          De app vraagt alleen de nieuwste release op bij Codeberg. Bijwerken haalt de installer op, controleert hem met de SHA-256 uit de
          release en start hem.
        </p>
      }
    }
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
    }

    .updates__row,
    .updates__result {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--space-3);
    }

    .updates__toggle {
      display: flex;
      align-items: center;
      gap: var(--space-2);
    }

    .updates__result:empty {
      display: none;
    }

    .updates__hint {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    .updates__error {
      color: var(--color-danger);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class UpdateSettings {

  protected readonly updates = inject(UpdateStore);
  private readonly dialog = inject(Dialog);

  protected readonly errorMessage = computed(() => {
    const error = this.updates.error();

    return error === null ? null : `${describeError(error)}${error.detail ? ` (${error.detail})` : ''}`;
  });

  protected onAutomatic(event: Event): void {

    void this.updates.setAutomatic((event.target as HTMLInputElement).checked);
  }

  protected open(): void {

    openUpdateDialog(this.dialog);
  }
}
