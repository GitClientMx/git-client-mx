import { ChangeDetectionStrategy, Component, TemplateRef, inject, viewChild } from '@angular/core';

import { SubmoduleStore } from '../../core/state/submodule-store';
import { ToastStore } from '../../core/state/toast-store';
import { heldToast } from '../../shared/ui/held-toast';
import { LFS_MISSING } from '../health/health-report';

/**
 * De melding boven de gewijzigde bestanden als de repository Git LFS gebruikt maar git-lfs niet
 * geïnstalleerd is: wat er dan misgaat en hoe je het oplost. **Check again** kijkt opnieuw, na
 * het installeren.
 */
@Component({
  selector: 'app-lfs-notice',
  template: `
    <ng-template #actions>
      <button type="button" class="button button--small" (click)="store.checkLfs()">Check again</button>
    </ng-template>
    @if (!toasts.hosted()) {
    <div class="notice" role="status">
      <p class="notice__title">Git LFS is not installed</p>
      <p>{{ text }}</p>
      <div class="button-row">
        <button type="button" class="button button--small" (click)="store.checkLfs()">Check again</button>
      </div>
    </div>
    }
  `,
  styles: `
    .notice {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
      padding: var(--space-2) var(--space-3);
      border-bottom: 1px solid var(--color-border);
      border-left: 4px solid var(--color-warning);
      background: var(--color-bg-subtle);
      font-size: var(--font-size-sm);

      &__title {
        font-weight: 600;
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class LfsNotice {

  protected readonly store = inject(SubmoduleStore);
  protected readonly text = LFS_MISSING;
  protected readonly toasts = inject(ToastStore);
  private readonly actions = viewChild<TemplateRef<unknown>>('actions');

  constructor() {

    // Canvas D51: zolang de component er is (git-lfs ontbreekt), staat dit rechtsonder als waarschuwing.
    heldToast(() => ({ kind: 'warning', title: 'Git LFS is not installed', message: this.text, actions: this.actions() }));
  }
}
