import { Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, DestroyRef, inject, signal } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { toAppError } from '../../core/wails/app-error';
import { Backend, IntegrityReport } from '../../core/wails/backend';
import { describeErrorDetailed } from '../../core/wails/error-messages';
import { openDialog } from '../../shared/ui/open-dialog';

/** Draait git fsck en toont wat het vond. Sluiten tijdens de controle stopt git. */
@Component({
  selector: 'app-integrity-dialog',
  template: `
    <div class="dialog dialog--wide">
      <h2 id="integrity-title" class="dialog__title">Repository integrity</h2>
      @if (report(); as found) {
        <p class="dialog__message" role="status">
          {{ found.ok ? 'All objects are there and intact.' : 'Git found problems. A fresh clone or a fetch from a remote can bring missing objects back.' }}
        </p>
        @if (found.lines.length > 0) {
          <pre class="integrity mono">{{ found.lines.join('\n') }}</pre>
        }
        @if (found.truncated) {
          <p class="dialog__hint">Only the first lines are shown. Run git fsck in a terminal to see everything.</p>
        }
      } @else if (error(); as message) {
        <p class="dialog__error" role="alert">{{ message }}</p>
      } @else {
        <p class="dialog__hint" role="status">Checking every object… this can take minutes in a large repository.</p>
      }
      <div class="dialog__actions">
        <button type="button" class="button" cdkFocusInitial (click)="ref.close()">{{ report() || error() ? 'Close' : 'Cancel' }}</button>
      </div>
    </div>
  `,
  styles: `
    .integrity {
      max-height: 320px;
      overflow: auto;
      margin: 0;
      font-size: var(--font-size-sm);
      white-space: pre-wrap;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class IntegrityDialog {

  protected readonly ref = inject<DialogRef<void>>(DialogRef);

  /** `null` zolang de controle loopt of mislukte. */
  protected readonly report = signal<IntegrityReport | null>(null);
  protected readonly error = signal<string | null>(null);

  constructor() {

    const check = inject(Backend).checkIntegrity(inject(RepositoryStore).repository()?.root ?? '');

    inject(DestroyRef).onDestroy(() => {

      if (this.report() === null && this.error() === null) {
        check.cancel();
      }
    });
    check.result.then(
      (report) => this.report.set(report),
      (error: unknown) => this.error.set(describeErrorDetailed(toAppError(error))),
    );
  }
}

/** Opent de controle van de repository. */
export function openIntegrityCheck(dialog: Dialog): void {

  void openDialog<void, null>(dialog, IntegrityDialog, { data: null, role: 'dialog', ariaLabelledBy: 'integrity-title' });
}
