import { ChangeDetectionStrategy, Component, effect, inject, input, output, signal, untracked } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { Backend, Twin } from '../../core/wails/backend';
import { Icon } from '../../shared/ui/icon';
import { ShortHashPipe } from '../../shared/ui/short-hash-pipe';

/** Waar een tweeling staat, in een paar woorden: "on main, feature". */
export function twinWhere(twin: Twin): string {

  return twin.refs.length === 0 ? 'on no branch' : `on ${twin.refs.join(', ')}`;
}

/**
 * In de details van een commit: de andere commits met dezelfde wijziging (patch-id), na een cherry-pick of een rebase
 * (ROADMAP 85). Zonder tweeling toont het niets. Een squash-merge vindt dit niet; die maakt één nieuwe wijziging uit meerdere.
 */
@Component({
  selector: 'app-commit-twins',
  imports: [Icon, ShortHashPipe],
  template: `
    @if (twins().length > 0) {
      <p class="twins__title">
        <app-icon name="commit" [size]="14" />
        {{ twins().length === 1 ? 'Same change in another commit' : 'Same change in other commits' }}
      </p>
      @for (twin of twins(); track twin.hash) {
        <p class="twins__line">
          <button type="button" class="twins__link mono" [title]="'Go to ' + twin.hash" (click)="selectCommit.emit(twin.hash)">
            {{ twin.hash | shortHash }}
          </button>
          <span class="twins__muted">{{ where(twin) }}</span>
          {{ twin.subject }}
        </p>
      }
    }
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
      font-size: var(--font-size-sm);
    }

    :host(:empty) {
      display: none;
    }

    .twins {
      &__title {
        display: flex;
        align-items: center;
        gap: var(--space-1);
        font-weight: 600;
      }

      &__muted {
        color: var(--color-text-muted);
      }

      &__link {
        padding: 0;
        border: 0;
        background: none;
        color: var(--color-accent);
        cursor: pointer;

        &:hover {
          text-decoration: underline;
        }
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CommitTwins {

  readonly hash = input.required<string>();
  /** Een tweeling aangeklikt. */
  readonly selectCommit = output<string>();

  protected readonly twins = signal<readonly Twin[]>([]);
  protected readonly where = twinWhere;

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  constructor() {

    effect((onCleanup) => {
      const hash = this.hash();
      const root = untracked(() => this.repositories.repository()?.root);
      let stale = false;

      onCleanup(() => (stale = true));
      this.twins.set([]);

      if (root === undefined) {

        return;
      }

      this.backend
        .commitTwins(root, hash)
        .then((twins) => (stale ? undefined : this.twins.set(twins)))
        // Een tweeling is een extraatje; als git hem niet kan zoeken, blijft de plek leeg.
        .catch(() => undefined);
    });
  }
}
