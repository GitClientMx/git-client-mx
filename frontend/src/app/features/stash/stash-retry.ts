import { ChangeDetectionStrategy, Component, computed, inject, input } from '@angular/core';

import { StashStore } from '../../core/state/stash-store';
import { AppError } from '../../core/wails/app-error';
import { Icon } from '../../shared/ui/icon';

/**
 * De knop bij de fout "lokale wijzigingen staan in de weg": bergt ze op, probeert de actie
 * opnieuw en zet ze terug. Alleen zichtbaar als de store die actie heeft aangeboden.
 */
@Component({
  selector: 'app-stash-retry',
  imports: [Icon],
  template: `
    @if (visible()) {
      <button
        type="button"
        class="button button--small button--primary"
        [disabled]="stash.busy()"
        title="Bergt je lokale wijzigingen op, probeert het opnieuw en zet ze daarna terug"
        (click)="stash.retryWithStash()"
      >
        <app-icon name="stash" [size]="14" />
        Opbergen en opnieuw proberen
      </button>
    }
  `,
  styles: `
    :host {
      display: contents;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class StashRetry {

  protected readonly stash = inject(StashStore);

  readonly error = input<AppError | null>(null);

  protected readonly visible = computed(() => this.error()?.code === 'local_changes' && this.stash.retry() !== null);
}
