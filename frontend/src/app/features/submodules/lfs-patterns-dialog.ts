import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';

import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';

import { ChangesStore } from '../../core/state/changes-store';

import { RepositoryStore } from '../../core/state/repository-store';

import { SubmoduleStore } from '../../core/state/submodule-store';

import { Backend } from '../../core/wails/backend';

import { InputText } from '../../shared/ui/field-events';

import { openDialog } from '../../shared/ui/open-dialog';

import { ListedActions } from '../../core/state/listed-actions';

/** Waarmee de dialoog opent: met `file` staat er een patroon voor dat bestand klaar. */
export interface LfsPatternsContext {
  file: string;
}

/** Het voorstel bij een bestand: alle bestanden met dezelfde extensie, en zonder extensie het bestand zelf. */
export function lfsPatternFor(file: string): string {

  const name = file.slice(file.lastIndexOf('/') + 1);
  const dot = name.lastIndexOf('.');

  return dot > 0 ? `*${name.slice(dot)}` : file;
}

/**
 * Wat Git LFS bewaart volgens .gitattributes in de root: per patroon Untrack, en een veld om er een bij te zetten. Is de
 * invoer precies het bestand waarmee de dialoog opende, dan is het een bestandsnaam en geen patroon.
 */
@Component({
  selector: 'app-lfs-patterns-dialog',
  imports: [InputText],
  template: `
    <div class="dialog">
      <h2 id="lfs-patterns-title" class="dialog__title">Git LFS patterns</h2>
      <p class="dialog__hint">Files that match are kept in Git LFS from the next time you stage them. Commit .gitattributes with them.</p>
      @if (patterns(); as list) {
        <ul class="patterns" aria-label="Tracked patterns">
          @for (pattern of list; track $index) {
            <li class="patterns__row">
              <code>{{ pattern }}</code>
              <button type="button" class="button button--small" [disabled]="busy()" (click)="untrack(pattern)">Untrack</button>
            </li>
          } @empty {
            <li class="dialog__hint">Nothing is tracked yet.</li>
          }
        </ul>
      }
      <form class="patterns__add" (submit)="track($event)">
        <label class="dialog__hint" for="lfs-pattern">Pattern, such as *.psd{{ context.file === '' ? '' : ', or the file path for only that file' }}</label>
        <input id="lfs-pattern" class="field__input mono" autocomplete="off" spellcheck="false" cdkFocusInitial [value]="pattern()" (appInput)="pattern.set($event)" />
        <button type="submit" class="button button--primary" [disabled]="busy() || pattern().trim() === ''">Track</button>
      </form>
      @if (error(); as message) {
        <p class="dialog__error" role="alert">{{ message }}</p>
      }
      <div class="dialog__actions">
        <button type="button" class="button" (click)="ref.close()">Close</button>
      </div>
    </div>
  `,
  styles: `
    .patterns {
      margin: 0;
      padding: 0;
      list-style: none;
      max-height: 240px;
      overflow: auto;

      &__row {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: var(--space-2);
        padding: 2px 0;
      }

      &__add {
        display: flex;
        flex-direction: column;
        align-items: stretch;
        gap: var(--space-1);

        .button {
          align-self: flex-start;
        }
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class LfsPatternsDialog {

  private readonly backend = inject(Backend);
  private readonly changes = inject(ChangesStore);
  private readonly submodules = inject(SubmoduleStore);
  private readonly root = inject(RepositoryStore).repository()?.root ?? '';

  protected readonly context = inject<LfsPatternsContext>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<void>>(DialogRef);

  protected readonly pattern = signal(this.context.file === '' ? '' : lfsPatternFor(this.context.file));
  private readonly actions = new ListedActions(() => this.backend.lfsPatterns(this.root));
  protected readonly patterns = this.actions.items;
  protected readonly busy = this.actions.busy;
  protected readonly error = this.actions.error;

  protected track(event: Event): void {

    event.preventDefault();

    const pattern = this.pattern().trim();

    if (pattern !== '') {
      void this.actions.run(async () => {
        await this.backend.lfsTrack(this.root, pattern, pattern === this.context.file);
        this.pattern.set('');
        await this.refreshRepository();
      });
    }
  }

  protected untrack(pattern: string): void {

    void this.actions.run(async () => {
      await this.backend.lfsUntrack(this.root, pattern);
      await this.refreshRepository();
    });
  }

  private async refreshRepository(): Promise<void> {

    await Promise.all([this.changes.refresh(), this.submodules.checkLfs()]);
  }

}

/** Opent de patronen van Git LFS; met `file` staat er een voorstel voor dat bestand in het veld. */
export function openLfsPatterns(dialog: Dialog, file = ''): void {

  void openDialog<void, LfsPatternsContext>(dialog, LfsPatternsDialog, {
    data: { file },
    role: 'dialog',
    ariaLabelledBy: 'lfs-patterns-title',
  });
}
