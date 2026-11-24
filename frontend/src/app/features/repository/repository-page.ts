import { Dialog } from '@angular/cdk/dialog';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, signal } from '@angular/core';

import { ForgeStore } from '../../core/state/forge-store';
import { RepositoryActivityStore } from '../../core/state/repository-activity-store';
import { Backend } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { Icon } from '../../shared/ui/icon';
import { PluralPipe } from '../../shared/ui/plural-pipe';
import { askIssue } from './issue-dialog';

/** Wat de tab zegt als de forge niet te lezen is, per `reason` van de backend. */
const REASONS: Record<string, string> = {
  'no-forge': 'This repository has no remote on a forge the app knows (GitHub, GitLab, Forgejo or Codeberg).',
  'no-access': 'The forge did not let the app in. Add a token under Settings to see more.',
  'rate-limited': 'The forge asked the app to slow down. The lists below may be out of date; it tries again by itself.',
  unreachable: 'The forge did not answer in time, or with an error. The lists below may be incomplete or out of date; it tries again by itself.',
};

/**
 * De tab Repository: de laatste runs van CI, en de open issues en pull requests van de forge achter de
 * remote. Een rij opent op de forge; "New issue…" maakt er een. Verder alleen lezen. De tab ververst zolang hij open is, en sneller zolang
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
  private readonly forge = inject(ForgeStore);
  private readonly dialog = inject(Dialog);

  protected readonly errorMessage = errorText(this.store.error);
  protected readonly actionMessage = errorText(this.forge.actionError);
  protected readonly creating = this.forge.busy;
  /** De issue die de gebruiker net maakte, voor de bevestiging met een link. */
  protected readonly created = signal<{ number: number; url: string } | null>(null);
  protected readonly reasonText = computed(() => REASONS[this.store.activity().reason] ?? '');

  constructor() {

    this.store.watch();
    inject(DestroyRef).onDestroy(() => this.store.unwatch());
  }

  protected refresh(): void {

    void this.store.refresh();
  }

  /** Vraagt titel en beschrijving, maakt de issue en ververst de lijst. Annuleren is geen fout. */
  protected async newIssue(): Promise<void> {

    const choice = await askIssue(this.dialog);

    if (choice === null) {
      return;
    }

    this.created.set(null);

    const result = await this.forge.createIssue(choice);

    if (result !== null) {
      this.created.set({ number: result.number, url: result.url });
      void this.store.refresh();
    }
  }

  protected dismissAction(): void {

    this.forge.dismissError();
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
