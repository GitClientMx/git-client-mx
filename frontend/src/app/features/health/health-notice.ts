import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, inject } from '@angular/core';

import { HealthStore } from '../../core/state/health-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { checkHealth } from './health-dialog';

/**
 * De balk onder de top bar na de automatische gezondheidscontrole bij het openen van een
 * repository: alleen als er iets te herstellen of te weten valt. **Review** opent Repository health.
 */
@Component({
  selector: 'app-health-notice',
  template: `
    @if (health.finding(); as finding) {
      <div class="notice" role="status">
        <p class="notice__text">
          Repository health found something to look at: {{ finding.titles.join(', ') }}.
        </p>
        <div class="button-row">
          <button type="button" class="button button--small button--primary" (click)="review()">Review…</button>
          <button type="button" class="button button--small" (click)="health.dismiss(finding.root)">Dismiss</button>
        </div>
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
      border-left: 4px solid var(--color-warning);
      background: var(--color-bg-subtle);

      &__text {
        flex: 1;
        min-width: 0;
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class HealthNotice {

  protected readonly health = inject(HealthStore);
  private readonly repositories = inject(RepositoryStore);
  private readonly dialog = inject(Dialog);

  protected async review(): Promise<void> {

    const repo = this.repositories.repository();

    if (repo === null) {
      return;
    }

    // De melding gaat weg: wat de gebruiker in de dialoog ziet, is de controle zelf.
    this.health.dismiss(repo.root);
    await checkHealth(this.dialog, { root: repo.root, name: repo.name });
  }
}
