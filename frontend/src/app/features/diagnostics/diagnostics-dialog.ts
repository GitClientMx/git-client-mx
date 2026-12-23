import { Clipboard } from '@angular/cdk/clipboard';
import { Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { Icon } from '../../shared/ui/icon';
import { openDialog } from '../../shared/ui/open-dialog';
import { CopiedFlag } from '../../shared/ui/copied-flag';

/**
 * Het diagnosepakket (ROADMAP 60): de versie van de app en van git, het besturingssysteem, de instellingen (alleen
 * schakelaars en aantallen), de laatste mislukte git-aanroepen en de grootte van de repository in de tab. De gebruiker
 * leest de tekst, kopieert hem en stuurt hem zelf; de app verstuurt niets.
 */
@Component({
  selector: 'app-diagnostics-dialog',
  imports: [Icon],
  template: `
    <div class="dialog dialog--wide diagnostics">
      <h2 id="diagnostics-title" class="dialog__title">Diagnostics</h2>
      <p id="diagnostics-message" class="dialog__message">
        Read this before you send it. It has no paths, names of repositories, servers or tokens, and the app sends nothing by itself.
      </p>
      @if (error(); as failure) {
        <p class="dialog__error" role="alert">{{ describe(failure) }}</p>
      } @else if (text() === null) {
        <p role="status">Collecting…</p>
      } @else {
        <textarea class="field__input diagnostics__text" readonly spellcheck="false" aria-label="Diagnostics" [value]="text()"></textarea>
      }
      <div class="dialog__actions">
        <button type="button" class="button" (click)="ref.close()">Close</button>
        <button type="button" class="button button--primary" [disabled]="text() === null" (click)="copy()">
          <app-icon [name]="copied() ? 'check' : 'copy'" [size]="14" />
          {{ copied() ? 'Copied' : 'Copy' }}
        </button>
      </div>
    </div>
  `,
  styles: `
    .diagnostics__text {
      min-height: 18rem;
      font-family: var(--font-mono);
      font-size: var(--font-size-sm);
      white-space: pre;
      resize: vertical;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DiagnosticsDialog {

  protected readonly ref = inject<DialogRef<void>>(DialogRef);
  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly clipboard = inject(Clipboard);

  protected readonly text = signal<string | null>(null);
  protected readonly error = signal<AppError | null>(null);
  private readonly copiedFlag = new CopiedFlag();
  protected readonly copied = this.copiedFlag.key;
  protected readonly describe = describeError;

  constructor() {

    void this.load();
  }

  protected copy(): void {

    const text = this.text();

    if (text !== null && this.clipboard.copy(text)) {
      this.copiedFlag.show(true);
    }
  }

  private async load(): Promise<void> {

    try {
      this.text.set(await this.backend.diagnostics(this.repositories.repository()?.root ?? ''));
    } catch (error) {
      this.error.set(toAppError(error));
    }
  }
}

/** Opent het diagnosepakket, voor de repository in de tab als die er is. */
export async function showDiagnostics(dialog: Dialog): Promise<void> {

  await openDialog<void>(dialog, DiagnosticsDialog, { ariaLabelledBy: 'diagnostics-title', ariaDescribedBy: 'diagnostics-message' });
}
