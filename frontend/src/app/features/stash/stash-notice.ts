import { ChangeDetectionStrategy, Component, TemplateRef, inject, viewChild } from '@angular/core';

import { PendingStash, StashStore, stashTitle } from '../../core/state/stash-store';
import { errorText } from '../../core/wails/error-messages';
import { heldToast } from '../../shared/ui/held-toast';
import { AskClaude } from '../assistant/ask-claude';

/**
 * Meldingen rechtsonder voor stashes (canvas D51): een stash die na een gestopte merge of rebase nog terug moet, en een fout
 * bij opbergen of terugzetten. Zelf tekent de component niets.
 */
@Component({
  selector: 'app-stash-notice',
  imports: [AskClaude],
  template: `
    <ng-template #errorActions>
      <app-ask-claude [error]="stash.actionError()" />
    </ng-template>
    <ng-template #pendingActions>
      <button type="button" class="button button--small" title="The stash stays in the list under Stashes" (click)="stash.forgetPending()">Leave it</button>
      <button type="button" class="button button--small button--primary" [disabled]="stash.busy() || stash.operationRunning()" (click)="stash.restorePending()">
        Pop
      </button>
    </ng-template>
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class StashNotice {

  protected readonly stash = inject(StashStore);
  protected readonly title = stashTitle;
  protected readonly errorMessage = errorText(this.stash.actionError);
  private readonly errorActions = viewChild<TemplateRef<unknown>>('errorActions');
  private readonly pendingActions = viewChild<TemplateRef<unknown>>('pendingActions');

  constructor() {

    // Canvas D51: beide staan rechtsonder. De stash die terug moet heeft geen kruisje: kies Pop of Leave it.
    heldToast(() => {
      const message = this.errorMessage();

      return message === null ? null : {
        kind: 'error',
        title: message,
        message: '',
        detail: this.stash.actionError()?.detail ?? '',
        context: 'Stash',
        actions: this.errorActions(),
        onDismiss: () => this.stash.dismissActionError(),
      };
    });
    heldToast(() => {
      const pending = this.stash.pending();

      return pending === null ? null : {
        kind: 'info',
        title: 'Your changes are in a stash',
        message: this.pendingText(pending),
        context: 'Stash',
        closable: false,
        actions: this.pendingActions(),
      };
    });
  }

  /** De zin bij een stash die nog terug moet. */
  protected pendingText(pending: PendingStash): string {

    const next = this.stash.operationRunning() ? 'Pop the stash once the operation is finished.' : 'Pop the stash to get them back.';

    return `Your changes were stashed before ${pending.label} ("${this.title(pending.stash)}"). ${next}`;
  }
}
