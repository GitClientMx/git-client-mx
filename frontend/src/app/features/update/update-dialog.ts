import { Dialog, DialogRef } from '@angular/cdk/dialog';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, inject } from '@angular/core';

import { UpdateStore } from '../../core/state/update-store';
import { errorText } from '../../core/wails/error-messages';
import { Markdown } from '../../shared/markdown/markdown';

/**
 * Een nieuwere versie: wat erin zit, en bijwerken. Bijwerken haalt de installer van de release
 * op, controleert hem met SHA256SUMS en start hem; de app sluit dan, zodat de installer de
 * bestanden kan vervangen.
 */
@Component({
  selector: 'app-update-dialog',
  imports: [DatePipe, Markdown],
  template: `
    @if (updates.release(); as release) {
      <div class="dialog dialog--wide update">
        <h2 id="update-title" class="dialog__title">Version {{ release.version }} is available</h2>
        <p class="dialog__message">
          You have {{ updates.status()?.version }}.
          @if (release.published) {
            Released on {{ release.published | date: 'd MMMM y' }}.
          }
        </p>

        @if (release.notes.trim() !== '') {
          <app-markdown class="update__notes" [text]="release.notes" />
        }

        <p class="dialog__message">
          Updating downloads the installer from Codeberg, verifies it and runs it. The app then closes; the installer starts it again at the
          end.
        </p>

        @if (errorMessage(); as message) {
          <p class="dialog__error" role="alert">{{ message }}</p>
        }

        <div class="dialog__actions">
          <button type="button" class="button" (click)="later()">Later</button>
          <button type="button" class="button" (click)="updates.openReleasePage()">View release</button>
          <button type="button" class="button button--primary" cdkFocusInitial [disabled]="updates.installing()" (click)="updates.install()">
            {{ updates.installing() ? 'Downloading…' : 'Update' }}
          </button>
        </div>
      </div>
    }
  `,
  styles: `
    // De notes scrollen zelf; de dialoog blijft staan.
    .dialog {
      max-height: calc(100vh - 64px);
      overflow: hidden;
    }

    .update__notes {
      min-height: 0;
      overflow: auto;
      padding: var(--space-2) var(--space-3);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-sm);
      background: var(--color-bg-subtle);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class UpdateDialog {

  protected readonly updates = inject(UpdateStore);
  private readonly ref = inject(DialogRef);

  protected readonly errorMessage = errorText(this.updates.error);

  /** Sluit, en meldt deze versie niet meer in de statusbalk. */
  protected later(): void {

    this.updates.dismiss();
    this.ref.close();
  }
}

/** Toont de gevonden release, met Bijwerken. */
export function openUpdateDialog(dialog: Dialog): void {

  dialog.open(UpdateDialog, { ariaLabelledBy: 'update-title', restoreFocus: true });
}
