import { Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';

import { ChangesStore } from '../../core/state/changes-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { toAppError } from '../../core/wails/app-error';
import { Backend } from '../../core/wails/backend';
import { describeErrorDetailed } from '../../core/wails/error-messages';
import { openDialog } from '../../shared/ui/open-dialog';

/** De bestanden waarvan git de lokale wijzigingen negeert, met per bestand Track again. */
@Component({
  selector: 'app-skipped-files-dialog',
  template: `
    <div class="dialog">
      <h2 id="skipped-files-title" class="dialog__title">Files with ignored changes</h2>
      <p class="dialog__hint">Git does not show or commit what you change in these files (skip-worktree). A pull or branch switch that touches one of them can refuse.</p>
      @if (files(); as list) {
        <ul class="skipped" aria-label="Files with ignored changes">
          @for (file of list; track file) {
            <li class="skipped__row">
              <code>{{ file }}</code>
              <button type="button" class="button button--small" [disabled]="changes.busy()" (click)="track(file)">Track again</button>
            </li>
          } @empty {
            <li class="dialog__hint">No file is ignored this way.</li>
          }
        </ul>
      }
      @if (error(); as message) {
        <p class="dialog__error" role="alert">{{ message }}</p>
      }
      <div class="dialog__actions">
        <button type="button" class="button" cdkFocusInitial (click)="ref.close()">Close</button>
      </div>
    </div>
  `,
  styles: `
    .skipped {
      margin: 0;
      padding: 0;
      list-style: none;
      max-height: 320px;
      overflow: auto;

      &__row {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: var(--space-2);
        padding: 2px 0;
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SkippedFilesDialog {

  private readonly backend = inject(Backend);
  private readonly root = inject(RepositoryStore).repository()?.root ?? '';

  protected readonly changes = inject(ChangesStore);
  protected readonly ref = inject<DialogRef<void>>(DialogRef);

  /** `null` zolang de lijst niet opgehaald is. */
  protected readonly files = signal<string[] | null>(null);
  protected readonly error = signal<string | null>(null);

  constructor() {

    void this.load();
  }

  protected async track(file: string): Promise<void> {

    await this.changes.trackAgain([file]);
    await this.load();
  }

  private async load(): Promise<void> {

    try {
      this.files.set(await this.backend.skippedFiles(this.root));
    } catch (error) {
      this.error.set(describeErrorDetailed(toAppError(error)));
    }
  }
}

/** Opent de lijst van bestanden met genegeerde wijzigingen. */
export function openSkippedFiles(dialog: Dialog): void {

  void openDialog<void, null>(dialog, SkippedFilesDialog, { data: null, role: 'dialog', ariaLabelledBy: 'skipped-files-title' });
}
