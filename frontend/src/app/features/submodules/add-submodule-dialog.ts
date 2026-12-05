import { Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { SubmoduleStore } from '../../core/state/submodule-store';
import { SubmoduleRequest } from '../../core/wails/backend';
import { InputText } from '../../shared/ui/field-events';
import { openDialog } from '../../shared/ui/open-dialog';

/** De mapnaam die bij een adres past: het laatste deel zonder ".git". */
export function folderOfUrl(url: string): string {

  const last = url.trim().replace(/[/\\]+$/, '').split(/[/\\:]/).pop() ?? '';

  return last.replace(/\.git$/i, '');
}

/** Vraagt het adres, de map en de branch van een nieuwe submodule. */
@Component({
  selector: 'app-add-submodule-dialog',
  imports: [InputText],
  template: `
    <form class="dialog" (submit)="submit($event)">
      <h2 id="add-submodule-title" class="dialog__title">Add a submodule</h2>
      <label class="dialog__hint" for="add-submodule-url">Address of the repository</label>
      <input id="add-submodule-url" class="field__input mono" autocomplete="off" spellcheck="false" cdkFocusInitial [value]="url()" (appInput)="url.set($event)" />
      <label class="dialog__hint" for="add-submodule-path">Folder in this repository</label>
      <input
        id="add-submodule-path"
        class="field__input mono"
        autocomplete="off"
        spellcheck="false"
        [placeholder]="suggested()"
        [value]="path()"
        (appInput)="path.set($event)"
      />
      <label class="dialog__hint" for="add-submodule-branch">Branch (empty for the default branch)</label>
      <input id="add-submodule-branch" class="field__input mono" autocomplete="off" spellcheck="false" [value]="branch()" (appInput)="branch.set($event)" />
      <p class="dialog__hint">The submodule is cloned and staged, ready to commit.</p>
      <div class="dialog__actions">
        <button type="button" class="button" (click)="ref.close(null)">Cancel</button>
        <button type="submit" class="button button--primary" [disabled]="request() === null">Add submodule</button>
      </div>
    </form>
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AddSubmoduleDialog {

  protected readonly ref = inject<DialogRef<SubmoduleRequest | null>>(DialogRef);

  protected readonly url = signal('');
  protected readonly path = signal('');
  protected readonly branch = signal('');
  /** De map die gebruikt wordt als het veld leeg blijft. */
  protected readonly suggested = computed(() => folderOfUrl(this.url()));

  protected readonly request = computed<SubmoduleRequest | null>(() => {
    const url = this.url().trim();
    const path = this.path().trim() || this.suggested();

    return url === '' || path === '' ? null : { url, path, branch: this.branch().trim() };
  });

  protected submit(event: Event): void {

    event.preventDefault();

    const request = this.request();

    if (request !== null) {
      this.ref.close(request);
    }
  }
}

/** Opent de dialoog en voegt de submodule toe als de gebruiker bevestigt. */
export async function addSubmoduleWithDialog(dialog: Dialog, store: SubmoduleStore): Promise<void> {

  const request = await openDialog<SubmoduleRequest | null, null>(dialog, AddSubmoduleDialog, {
    data: null,
    role: 'dialog',
    ariaLabelledBy: 'add-submodule-title',
  });

  if (request) {
    await store.add(request);
  }
}
