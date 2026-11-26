import { ChangeDetectionStrategy, Component, DestroyRef, effect, inject, input, signal } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { Backend } from '../../core/wails/backend';

/** Na hoeveel milliseconden wachten de weergaven uitleggen waarop ze wachten. */
export const PARTIAL_WAIT_MS = 1500;

/**
 * Bij een partial clone haalt git ontbrekende objecten op de remote op als een blame of een diff ze
 * nodig heeft. Dat is wachten, geen fout: dit stukje tekst zegt dat, zodra een weergave langer dan
 * `PARTIAL_WAIT_MS` bezig is én de repository een partial clone is. Voor een gewone repository
 * verschijnt er niets, en een snelle weergave toont er niets van.
 */
@Component({
  selector: 'app-partial-wait',
  template: `
    @if (explain()) {
      <span class="partial-wait" role="status">This repository is a partial clone: git is fetching the files it is missing from the remote. This can take a moment.</span>
    }
  `,
  styles: `
    .partial-wait {
      color: var(--color-text-muted);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PartialWait {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  /** Of de weergave nu wacht. */
  readonly active = input.required<boolean>();
  /** Na hoeveel milliseconden de uitleg verschijnt; een test zet dit kort. */
  readonly delay = input(PARTIAL_WAIT_MS);

  protected readonly explain = signal(false);

  /** Per repository of het een partial clone is, zodat een tweede keer wachten niet opnieuw vraagt. */
  private readonly known = new Map<string, boolean>();
  private timer: ReturnType<typeof setTimeout> | undefined;

  constructor() {

    inject(DestroyRef).onDestroy(() => clearTimeout(this.timer));

    effect(() => {
      const active = this.active();

      clearTimeout(this.timer);
      this.explain.set(false);

      if (active) {
        this.timer = setTimeout(() => void this.check(), this.delay());
      }
    });
  }

  private async check(): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined || !this.active()) {
      return;
    }

    let partial = this.known.get(root);

    if (partial === undefined) {
      try {
        partial = await this.backend.isPartialClone(root);
      } catch {
        // Geen uitleg is beter dan een foute uitleg.
        return;
      }

      this.known.set(root, partial);
    }

    this.explain.set(partial && this.active());
  }
}
