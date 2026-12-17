import { ChangeDetectionStrategy, Component, TemplateRef, inject, viewChild } from '@angular/core';

import { PendingStash, StashStore, stashTitle } from '../../core/state/stash-store';
import { ToastStore } from '../../core/state/toast-store';
import { errorText } from '../../core/wails/error-messages';
import { heldToast } from '../../shared/ui/held-toast';
import { AskClaude } from '../assistant/ask-claude';

/**
 * De balk onder de top bar voor stashes: een stash die na een gestopte merge of rebase nog terug
 * moet, wat er gebeurde na opnieuw proberen, en een fout bij opbergen of terugzetten.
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
    @if (!toasts.hosted()) {
      @if (errorMessage(); as message) {
        <div class="notice notice--error" role="alert">
          <div class="notice__text">
            <p>{{ message }}</p>
            @if (stash.actionError()?.detail; as detail) {
              <p class="notice__detail mono selectable">{{ detail }}</p>
            }
          </div>
          <div class="button-row">
            <app-ask-claude [error]="stash.actionError()" />
            <button type="button" class="button button--small" (click)="stash.dismissActionError()">Close</button>
          </div>
        </div>
      }
      @if (stash.pending(); as pending) {
        <div class="notice" role="status">
          <div class="notice__text">
            <p>{{ pendingText(pending) }}</p>
          </div>
          <div class="button-row">
            <button type="button" class="button button--small button--primary" [disabled]="stash.busy() || stash.operationRunning()" (click)="stash.restorePending()">
              Pop
            </button>
            <button type="button" class="button button--small" title="The stash stays in the list under Stashes" (click)="stash.forgetPending()">Leave it</button>
          </div>
        </div>
      }
    }
  `,
  styles: `
    @use '../../../styles/text';

    .notice {
      display: flex;
      align-items: flex-start;
      gap: var(--space-3);
      padding: var(--space-2) var(--space-3);
      border-bottom: 1px solid var(--color-border);
      border-left: 4px solid var(--color-accent);
      background: var(--color-bg-subtle);

      &--error {
        border-left-color: var(--color-danger);
        color: var(--color-danger);
      }
    }

    .notice__text {
      display: flex;
      flex: 1;
      flex-direction: column;
      gap: var(--space-1);
      min-width: 0;
    }

    .notice__detail {
      @extend %detail-output;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class StashNotice {

  protected readonly stash = inject(StashStore);
  protected readonly title = stashTitle;
  protected readonly errorMessage = errorText(this.stash.actionError);
  protected readonly toasts = inject(ToastStore);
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
