import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, inject } from '@angular/core';

import { Icon } from '../../shared/ui/icon';
import { openDialog } from '../../shared/ui/open-dialog';

/** Wat Remove vraagt. */
export interface RemoveRemoteContext {
  name: string;
  /** De naam van de forge, voor "Nothing changes on GitHub itself". */
  forge: string;
  impact: { lines: string[]; upstreams: string };
}

/** Remove (canvas D35): zegt wat er hier met de remote meegaat, en dat er op de server niets verandert. */
@Component({
  selector: 'app-remove-remote-dialog',
  imports: [Icon],
  template: `
    <div class="dialog dialog--narrow sheet">
      <header class="sheet__head">
        <span class="sheet__tile sheet__tile--danger" aria-hidden="true"><app-icon name="trash" [size]="15" /></span>
        <span class="sheet__titles">
          <h2 id="remove-remote-title" class="dialog__title">Remove {{ context.name }}?</h2>
          <span class="sheet__sub">Nothing changes on {{ context.forge }} itself.</span>
        </span>
      </header>
      <div id="remove-remote-message" class="sheet__body">
        <div class="impact">
          Here it removes:
          <ul>
            @for (line of context.impact.lines; track line) {
              <li>{{ line }}</li>
            }
          </ul>
        </div>
        <p class="sheet__hint">{{ context.impact.upstreams }}</p>
      </div>
      <footer class="sheet__foot">
        <span class="sheet__spacer"></span>
        <button type="button" class="button" cdkFocusInitial (click)="ref.close(false)">Cancel</button>
        <button type="button" class="button button--primary button--danger" (click)="ref.close(true)">Remove {{ context.name }}</button>
      </footer>
    </div>
  `,
  styleUrls: ['./remote-badge.scss', './remote-dialogs.scss'],
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RemoveRemoteDialog {

  protected readonly context = inject<RemoveRemoteContext>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<boolean>>(DialogRef);
}

/** Vraagt of de remote weg mag; `true` alleen na een klik op Remove. */
export async function confirmRemoveRemote(dialog: Dialog, context: RemoveRemoteContext): Promise<boolean> {

  return (await openDialog<boolean, RemoveRemoteContext>(dialog, RemoveRemoteDialog, {
    data: context,
    role: 'alertdialog',
    ariaLabelledBy: 'remove-remote-title',
    ariaDescribedBy: 'remove-remote-message',
    autoFocus: 'first-tabbable',
  })) === true;
}
