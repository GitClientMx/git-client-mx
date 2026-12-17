import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, TemplateRef, inject, viewChild } from '@angular/core';

import { HealthStore } from '../../core/state/health-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { ToastStore } from '../../core/state/toast-store';
import { heldToast } from '../../shared/ui/held-toast';
import { checkHealth } from './health-dialog';

/**
 * De balk onder de top bar na de automatische gezondheidscontrole bij het openen van een
 * repository: alleen als er iets te herstellen of te weten valt. **Review** opent Repository health.
 */
@Component({
  selector: 'app-health-notice',
  template: `
    <ng-template #actions>
      <button type="button" class="button button--small button--primary" (click)="review()">Review…</button>
    </ng-template>
    @if (health.finding(); as finding) {
      @if (!toasts.hosted()) {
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
  protected readonly toasts = inject(ToastStore);
  private readonly actions = viewChild<TemplateRef<unknown>>('actions');

  constructor() {

    // Canvas D51: rechtsonder als waarschuwing; het kruisje legt hem weg, Dismiss in de statusbalk vergeet hem.
    heldToast(() => {
      const finding = this.health.finding();

      return finding === null ? null : {
        kind: 'warning',
        title: 'Repository health found something to look at',
        message: finding.titles.join(', '),
        context: 'Repository health',
        actions: this.actions(),
        // Ter kennisgeving: het kruisje is Dismiss, zoals de knop vroeger.
        forget: true,
        onDismiss: () => this.health.dismiss(finding.root),
      };
    });
  }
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
