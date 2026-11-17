import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';

import { SyncStore } from '../../core/state/sync-store';
import { describeError } from '../../core/wails/error-messages';
import { AskClaude } from '../assistant/ask-claude';
import { AuthRetry } from '../credentials/auth-retry';
import { StashRetry } from '../stash/stash-retry';

/**
 * De fout van de laatste fetch, pull of push, als balk onder de top bar: daar is ruimte voor de
 * melding van git, die in de top bar niet past.
 */
@Component({
  selector: 'app-sync-error',
  imports: [AskClaude, AuthRetry, StashRetry],
  template: `
    @if (message(); as text) {
      <div class="sync-error" role="alert">
        <div class="sync-error__text">
          <p>{{ text }}</p>
          @if (sync.error()?.detail; as detail) {
            <p class="sync-error__detail mono selectable">{{ detail }}</p>
          }
        </div>
        <div class="button-row">
          <app-stash-retry [error]="sync.error()" />
          <app-auth-retry [error]="sync.error()" />
          <app-ask-claude [error]="sync.error()" />
          <button type="button" class="button button--small" (click)="sync.dismiss()">Close</button>
        </div>
      </div>
    }
  `,
  styles: `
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
      max-height: 120px;
      overflow: auto;
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
      white-space: pre-wrap;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SyncError {

  protected readonly sync = inject(SyncStore);
  protected readonly message = computed(() => {
    const error = this.sync.error();

    return error === null ? null : describeError(error);
  });
}
