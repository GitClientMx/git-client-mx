import { ChangeDetectionStrategy, Component, computed, effect, inject, signal, untracked } from '@angular/core';

import { HistoryStore } from '../../core/state/history-store';
import { Latest } from '../../core/state/latest';
import { RepositoryStore } from '../../core/state/repository-store';
import { SyncStore } from '../../core/state/sync-store';
import { Backend } from '../../core/wails/backend';

/** Hoeveel commits "Fetch more" erbij haalt. */
export const DEEPEN_STEP = 500;

/**
 * Boven de historie van een shallow clone: dat oudere commits ontbreken, met knoppen om er meer of alles bij te halen.
 * Voortgang en fouten staan, zoals bij een fetch, in de balk bovenaan.
 */
@Component({
  selector: 'app-shallow-notice',
  template: `
    @if (shallow()) {
      <div class="shallow" role="note">
        <span>This is a shallow clone: older commits are not on this machine.</span>
        <button type="button" class="button button--small" [disabled]="sync.busy()" (click)="deepen(step)">Fetch {{ step }} more</button>
        <button type="button" class="button button--small" [disabled]="sync.busy()" (click)="deepen(0)">Fetch all history</button>
      </div>
    }
  `,
  styles: `
    .shallow {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--space-2);
      padding: var(--space-1) var(--space-3);
      border-bottom: 1px solid var(--color-border);
      font-size: var(--font-size-sm);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ShallowNotice {

  private readonly backend = inject(Backend);
  private readonly history = inject(HistoryStore);
  private readonly repositories = inject(RepositoryStore);
  private readonly root = computed(() => this.repositories.repository()?.root ?? null);
  private readonly request = new Latest();

  protected readonly sync = inject(SyncStore);
  protected readonly step = DEEPEN_STEP;
  protected readonly shallow = signal(false);

  constructor() {

    effect(() => {
      const root = this.root();

      untracked(() => {
        this.shallow.set(false);
        void this.check(root);
      });
    });
  }

  protected async deepen(depth: number): Promise<void> {

    const root = this.root();

    if (await this.sync.deepen(depth)) {
      // Verdiepen verandert geen ref, dus de historie merkt het niet vanzelf.
      await this.history.reload();
      await this.check(root);
    }
  }

  private async check(root: string | null): Promise<void> {

    const isCurrent = this.request.next();

    if (root === null) {
      return;
    }

    try {
      const shallow = await this.backend.shallow(root);

      if (isCurrent()) {
        this.shallow.set(shallow);
      }
    } catch {
      // Zonder antwoord geen melding.
    }
  }
}
