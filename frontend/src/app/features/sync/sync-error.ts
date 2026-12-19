import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, TemplateRef, inject, viewChild } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { heldToast } from '../../shared/ui/held-toast';
import { SyncStore } from '../../core/state/sync-store';
import { errorText } from '../../core/wails/error-messages';
import { AskClaude } from '../assistant/ask-claude';
import { AuthRetry } from '../credentials/auth-retry';
import { OutgoingStore } from '../outgoing/outgoing-store';
import { StashRetry } from '../stash/stash-retry';
import { forcePushWithPreview } from './force-push-dialog';

/**
 * De fout van de laatste fetch, pull of push als melding rechtsonder (canvas D51), met de melding van git en de knoppen die
 * erbij horen. Zelf tekent de component niets.
 */
@Component({
  selector: 'app-sync-error',
  imports: [AskClaude, AuthRetry, StashRetry],
  template: `
    <ng-template #actions>
      @if (sync.error()?.code === 'push_rejected') {
        <button type="button" class="button button--small" (click)="forcePush()">Force push…</button>
      }
      <app-stash-retry [error]="sync.error()" />
      <app-auth-retry [error]="sync.error()" />
      <app-ask-claude [error]="sync.error()" />
    </ng-template>
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SyncError {

  protected readonly sync = inject(SyncStore);
  protected readonly message = errorText(this.sync.error);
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
