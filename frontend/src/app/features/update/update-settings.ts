import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, inject } from '@angular/core';

import { UpdateStore } from '../../core/state/update-store';
import { openUpdateDialog } from './update-dialog';
import { ChangedChecked } from '../../shared/ui/field-events';

/** Bij Instellingen: de versie, vanzelf zoeken aan of uit, en met de hand zoeken. */
@Component({
  selector: 'app-update-settings',
  imports: [ChangedChecked],
  template: `
    @if (updates.status(); as status) {
      <p>You have version <strong>{{ status.version }}</strong>.</p>

      @if (!status.supported) {
        <p class="updates__hint">
          This build does not check for updates. Only the builds from the releases on Codeberg do, on Windows; you update your own build
          with git and <span class="mono">wails3 build</span>.
        </p>
      } @else {
        <div class="updates__row">
          <label class="updates__toggle">
            <input type="checkbox" [checked]="status.automatic" (appChecked)="onAutomatic($event)" />
            Check automatically, at startup and then every day
          </label>
          <button type="button" class="button button--small" [disabled]="updates.checking() || updates.installing()" (click)="updates.check(true)">
            {{ updates.checking() ? 'Checking…' : 'Check now' }}
          </button>
        </div>

        <p class="updates__result" aria-live="polite">
          @if (updates.release(); as release) {
            Version {{ release.version }} is available.
            <button type="button" class="button button--small button--primary" (click)="open()">View</button>
          } @else if (updates.checked()) {
            You have the latest version.
          }
        </p>

        <p class="updates__hint">
          The app only asks Codeberg for the latest release. Updating downloads the installer, verifies it against the SHA-256 from the
          release and runs it.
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
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class UpdateSettings {

  protected readonly updates = inject(UpdateStore);
  private readonly dialog = inject(Dialog);

  protected onAutomatic(checked: boolean): void {

    void this.updates.setAutomatic(checked);
  }

  protected open(): void {

    openUpdateDialog(this.dialog);
  }
}
