import { Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { SyncStore } from '../../core/state/sync-store';
import { SubtreeAction } from '../../core/wails/backend';
import { ChangedChecked, ChangedText, InputText } from '../../shared/ui/field-events';
import { openDialog } from '../../shared/ui/open-dialog';

const CONFIRM: Record<string, string> = {
  [SubtreeAction.SubtreeAdd]: 'Add',
  [SubtreeAction.SubtreePull]: 'Pull',
  [SubtreeAction.SubtreePush]: 'Push',
};

/** Vraagt wat `git subtree` moet doen; voortgang en fouten staan daarna in de synchronisatiebalk. */
@Component({
  selector: 'app-subtree-dialog',
  imports: [ChangedChecked, ChangedText, InputText],
  template: `
    <form class="dialog" (submit)="submit($event)">
      <h2 id="subtree-title" class="dialog__title">Subtree</h2>
      <p class="dialog__hint">Keeps another repository as an ordinary folder in this one (git subtree). Unlike a submodule, its files are committed here.</p>
      <label class="dialog__hint" for="subtree-action">Action</label>
      <select id="subtree-action" class="field__input" (appChange)="choose($event)">
        <option [value]="actions.SubtreeAdd" selected>Add a repository as a folder</option>
        <option [value]="actions.SubtreePull">Pull changes into the folder</option>
        <option [value]="actions.SubtreePush">Push the folder's changes back</option>
      </select>
      <label class="dialog__hint" for="subtree-prefix">Folder in this repository</label>
      <input id="subtree-prefix" class="field__input mono" autocomplete="off" spellcheck="false" cdkFocusInitial placeholder="vendor/library" (appInput)="prefix.set($event)" />
      <label class="dialog__hint" for="subtree-repository">Repository (address or remote name)</label>
      <input id="subtree-repository" class="field__input mono" autocomplete="off" spellcheck="false" (appInput)="repository.set($event)" />
      <label class="dialog__hint" for="subtree-ref">{{ pushes() ? 'Branch to push to' : 'Branch or tag' }}</label>
      <input id="subtree-ref" class="field__input mono" autocomplete="off" spellcheck="false" placeholder="main" (appInput)="ref.set($event)" />
      @if (pushes()) {
        <p class="dialog__hint">Only commits that touch the folder are sent. This can take a while on a long history.</p>
      } @else {
        <label class="dialog__option">
          <input type="checkbox" [checked]="squash()" (appChecked)="squash.set($event)" />
          Squash their history into one commit
        </label>
        <p class="dialog__hint">Needs a clean working tree. Choose the same for add and every later pull of this folder: mixing them breaks the subtree.</p>
      }
      <div class="dialog__actions">
        <button type="button" class="button" (click)="dialogRef.close()">Cancel</button>
        <button type="submit" class="button button--primary" [disabled]="!complete()">{{ confirm() }}</button>
      </div>
    </form>
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SubtreeDialog {

  private readonly sync = inject(SyncStore);

  protected readonly dialogRef = inject<DialogRef<void>>(DialogRef);
  protected readonly actions = SubtreeAction;

  protected readonly action = signal(SubtreeAction.SubtreeAdd);
  protected readonly prefix = signal('');
  protected readonly repository = signal('');
  protected readonly ref = signal('');
  protected readonly squash = signal(false);

  protected readonly pushes = computed(() => this.action() === SubtreeAction.SubtreePush);
  protected readonly confirm = computed(() => CONFIRM[this.action()]);
  protected readonly complete = computed(() => [this.prefix(), this.repository(), this.ref()].every((value) => value.trim() !== ''));

  protected choose(value: string): void {

    this.action.set(value as SubtreeAction);
  }

  protected submit(event: Event): void {

    event.preventDefault();

    if (!this.complete()) {
      return;
    }

    void this.sync.subtree({
      action: this.action(),
      prefix: this.prefix().trim(),
      repository: this.repository().trim(),
      ref: this.ref().trim(),
      squash: this.squash(),
    });
    this.dialogRef.close();
  }
}

/** Opent het venster voor `git subtree`. */
export function openSubtree(dialog: Dialog): void {

  void openDialog<void, null>(dialog, SubtreeDialog, { data: null, role: 'dialog', ariaLabelledBy: 'subtree-title' });
}
