import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';

import { StashStore, stashTitle } from '../../core/state/stash-store';
import { describeError } from '../../core/wails/error-messages';
import { AskClaude } from '../assistant/ask-claude';

/**
 * De balk onder de top bar voor stashes: een stash die na een gestopte merge of rebase nog terug
 * moet, wat er gebeurde na opnieuw proberen, en een fout bij opbergen of terugzetten.
 */
@Component({
  selector: 'app-stash-notice',
  imports: [AskClaude],
  template: `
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
          <p>
            Your changes were stashed before {{ pending.label }} ("{{ title(pending.stash) }}").
            @if (stash.operationRunning()) {
              Pop the stash once the operation is finished.
            } @else {
              Pop the stash to get them back.
            }
          </p>
        </div>
        <div class="button-row">
          <button type="button" class="button button--small button--primary" [disabled]="stash.busy() || stash.operationRunning()" (click)="stash.restorePending()">
            Pop
          </button>
          <button type="button" class="button button--small" title="The stash stays in the list under Stashes" (click)="stash.forgetPending()">Leave it</button>
        </div>
      </div>
    }
    @if (stash.notice(); as notice) {
      <div class="notice" role="status">
        <p class="notice__text">{{ notice }}</p>
        <button type="button" class="button button--small" (click)="stash.dismissNotice()">Close</button>
      </div>
    }
  `,
  styles: `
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
      max-height: 120px;
      overflow: auto;
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
      white-space: pre-wrap;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class StashNotice {

  protected readonly stash = inject(StashStore);
  protected readonly title = stashTitle;
  protected readonly errorMessage = computed(() => {
    const error = this.stash.actionError();

    return error === null ? null : describeError(error);
  });
}
