import { Dialog } from '@angular/cdk/dialog';
import { NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, TemplateRef, inject, viewChild } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { ToastStore } from '../../core/state/toast-store';
import { heldToast } from '../../shared/ui/held-toast';
import { SyncStore } from '../../core/state/sync-store';
import { errorText } from '../../core/wails/error-messages';
import { AskClaude } from '../assistant/ask-claude';
import { AuthRetry } from '../credentials/auth-retry';
import { OutgoingStore } from '../outgoing/outgoing-store';
import { StashRetry } from '../stash/stash-retry';
import { forcePushWithPreview } from './force-push-dialog';

/**
 * De fout van de laatste fetch, pull of push, als balk onder de top bar: daar is ruimte voor de
 * melding van git, die in de top bar niet past.
 */
@Component({
  selector: 'app-sync-error',
  imports: [AskClaude, AuthRetry, NgTemplateOutlet, StashRetry],
  template: `
    <ng-template #actions>
      @if (sync.error()?.code === 'push_rejected') {
        <button type="button" class="button button--small" (click)="forcePush()">Force push…</button>
      }
      <app-stash-retry [error]="sync.error()" />
      <app-auth-retry [error]="sync.error()" />
      <app-ask-claude [error]="sync.error()" />
    </ng-template>
    @if (message(); as text) {
      @if (!toasts.hosted()) {
        <div class="sync-error" role="alert">
          <div class="sync-error__text">
            <p>{{ text }}</p>
            @if (sync.error()?.detail; as detail) {
              <p class="sync-error__detail mono selectable">{{ detail }}</p>
            }
          </div>
          <div class="button-row">
            <ng-container [ngTemplateOutlet]="actions" />
            <button type="button" class="button button--small" (click)="sync.dismiss()">Close</button>
          </div>
        </div>
      }
    }
  `,
  styles: `
    @use '../../../styles/text';

    .sync-error {
      display: flex;
      align-items: flex-start;
      gap: var(--space-3);
      padding: var(--space-2) var(--space-3);
      border-bottom: 1px solid var(--color-border);
      border-left: 4px solid var(--color-danger);
      background: var(--color-bg-subtle);
      color: var(--color-danger);
    }

    .sync-error__text {
      display: flex;
      flex: 1;
      flex-direction: column;
      gap: var(--space-1);
      min-width: 0;
    }

    .sync-error__detail {
      @extend %detail-output;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SyncError {

  protected readonly sync = inject(SyncStore);
  protected readonly message = errorText(this.sync.error);
  protected readonly toasts = inject(ToastStore);
  private readonly actions = viewChild<TemplateRef<unknown>>('actions');
  private readonly dialog = inject(Dialog);
  private readonly repositories = inject(RepositoryStore);
  private readonly outgoing = inject(OutgoingStore);

  constructor() {

    // Canvas D51: de fout van fetch, pull of push staat rechtsonder, met zijn knoppen; Dismiss in de statusbalk sluit hem.
    heldToast(() => {
      const text = this.message();

      return text === null ? null : {
        kind: 'error',
        title: text,
        message: '',
        detail: this.sync.error()?.detail ?? '',
        context: 'Sync',
        actions: this.actions(),
        onDismiss: () => this.sync.dismiss(),
      };
    });
  }

  protected forcePush(): void {

    const root = this.repositories.repository()?.root;

    if (root !== undefined) {
      void forcePushWithPreview(this.dialog, this.sync, root).then(async (pushed) => {
        // De pagina Outgoing kan open staan: die moet de nieuwe stand tonen.
        if (pushed) {
          await this.outgoing.load();
        }
      });
    }
  }
}
