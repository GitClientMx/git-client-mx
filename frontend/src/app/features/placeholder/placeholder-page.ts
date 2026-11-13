import { ChangeDetectionStrategy, Component, computed, inject, input } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { headLabel } from '../../shared/head-label';

/**
 * Een weergave die nog gebouwd wordt. Toont alvast wat er over de repository bekend is.
 */
@Component({
  selector: 'app-placeholder-page',
  templateUrl: './placeholder-page.html',
  styleUrl: './placeholder-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PlaceholderPage {

  /** De kop, uit de route-data. */
  readonly heading = input.required<string>();
  /** De mijlpaal waarin deze weergave komt, uit de route-data. */
  readonly milestone = input.required<string>();

  protected readonly repository = inject(RepositoryStore).repository;
  protected readonly head = computed(() => {
    const repository = this.repository();

    return repository === null ? '' : headLabel(repository.head);
  });
}
