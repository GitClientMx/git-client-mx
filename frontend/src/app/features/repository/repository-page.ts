import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject } from '@angular/core';

import { RepositoryActivityStore } from '../../core/state/repository-activity-store';
import { Backend } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { Icon } from '../../shared/ui/icon';
import { PluralPipe } from '../../shared/ui/plural-pipe';

/** Wat de tab zegt als de forge niet te lezen is, per `reason` van de backend. */
const REASONS: Record<string, string> = {
  'no-forge': 'This repository has no remote on a forge the app knows (GitHub, GitLab, Forgejo or Codeberg).',
  'no-access': 'The forge did not let the app in. Add a token under Settings to see more.',
  'rate-limited': 'The forge asked the app to slow down. The lists below may be out of date; it tries again by itself.',
  unreachable: 'The forge did not answer in time, or with an error. The lists below may be incomplete or out of date; it tries again by itself.',
};

/**
 * De tab Repository: de laatste runs van CI, en de open issues en pull requests van de forge achter de
 * remote. Alleen lezen; een rij opent op de forge. De tab ververst zolang hij open is, en sneller zolang
 * er een run loopt. Hij heeft geen eigen stijl: lijsten, kleuren en afstanden komen van de bestaande
 * weergaven (docs/ONTWERPTAAL.md).
 */
@Component({
  selector: 'app-repository-page',
  imports: [DatePipe, ErrorBanner, Icon, PluralPipe],
  templateUrl: './repository-page.html',
  styleUrl: './repository-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RepositoryPage {

  protected readonly store = inject(RepositoryActivityStore);
  private readonly backend = inject(Backend);

  protected readonly errorMessage = errorText(this.store.error);
  protected readonly reasonText = computed(() => REASONS[this.store.activity().reason] ?? '');

  constructor() {

    this.store.watch();
    inject(DestroyRef).onDestroy(() => this.store.unwatch());
  }

  protected refresh(): void {

    void this.store.refresh();
  }

  /** Opent een rij op de forge. Een adres dat ontbreekt of niet opent is geen reden voor een foutbalk. */
  protected open(url: string): void {

    if (url !== '') {
      void this.backend.openUrl(url).catch(() => undefined);
    }
  }

  protected stateLabel(state: string): string {

    switch (state) {
      case 'passed':
        return 'Passed';
      case 'failed':
        return 'Failed';
      case 'running':
        return 'Running';
      default:
        return 'No verdict';
    }
  }
}
