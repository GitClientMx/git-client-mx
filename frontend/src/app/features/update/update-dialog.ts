import { Dialog, DialogRef } from '@angular/cdk/dialog';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';

import { UpdateStore } from '../../core/state/update-store';
import { describeError } from '../../core/wails/error-messages';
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
      <div class="update">
        <h2 id="update-title" class="update__title">Version {{ release.version }} is available</h2>
        <p class="update__meta">
          You have {{ updates.status()?.version }}.
          @if (release.published) {
            Released on {{ release.published | date: 'd MMMM y' }}.
          }
        </p>

        @if (release.notes.trim() !== '') {
          <app-markdown class="update__notes" [text]="release.notes" />
        }

        <p class="update__hint">
          Updating downloads the installer from Codeberg, verifies it and runs it. The app then closes; the installer starts it again at the
          end.
        </p>

        @if (errorMessage(); as message) {
          <p class="update__error" role="alert">{{ message }}</p>
        }

        <div class="update__actions">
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
    .update {
      display: flex;
      flex-direction: column;
      gap: var(--space-3);
      width: 560px;
      max-width: calc(100vw - 32px);
      max-height: calc(100vh - 64px);
      padding: var(--space-4);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-md);
      background: var(--color-bg);
      box-shadow: 0 8px 32px rgb(0 0 0 / 30%);
    }

    .update__title {
      font-size: var(--font-size-lg);
      font-weight: 600;
    }

    .update__meta,
    .update__hint {
      color: var(--color-text-muted);
    }

    .update__notes {
      min-height: 0;
      overflow: auto;
      padding: var(--space-2) var(--space-3);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-sm);
      background: var(--color-bg-subtle);
    }

    .update__error {
      color: var(--color-danger);
    }

    .update__actions {
      display: flex;
      justify-content: flex-end;
      gap: var(--space-2);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class UpdateDialog {

  protected readonly updates = inject(UpdateStore);
  private readonly ref = inject(DialogRef);

  protected readonly errorMessage = computed(() => {
    const error = this.updates.error();

    return error === null ? null : describeError(error);
  });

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
