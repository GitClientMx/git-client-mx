import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, TemplateRef, inject, viewChild } from '@angular/core';

import { HealthStore } from '../../core/state/health-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { heldToast } from '../../shared/ui/held-toast';
import { checkHealth } from './health-dialog';

/**
 * De melding rechtsonder na de automatische gezondheidscontrole bij het openen van een repository (canvas D51): alleen als er
 * iets te herstellen of te weten valt. **Review** opent Repository health. Zelf tekent de component niets.
 */
@Component({
  selector: 'app-health-notice',
  template: `
    <ng-template #actions>
      <button type="button" class="button button--small button--primary" (click)="review()">Review…</button>
    </ng-template>
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class HealthNotice {

  protected readonly health = inject(HealthStore);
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
