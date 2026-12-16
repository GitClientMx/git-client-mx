import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, signal } from '@angular/core';
import { Router } from '@angular/router';

import { ForgeUserStore } from '../../core/state/forge-user-store';
import { RepositoryActivityStore } from '../../core/state/repository-activity-store';
import { RequestItem } from '../../core/wails/backend';
import { plural, timeAgo } from '../../shared/format';
import { InputText } from '../../shared/ui/field-events';
import { Icon } from '../../shared/ui/icon';
import { newestFirst } from './dossier-issues-text';
import { matchesRequest, reviewAskedOf, reviewerText } from './dossier-requests-text';

/** Welke pull requests de lijst toont. */
export type RequestView = 'mine' | 'all';

/**
 * De open pull requests van de forge op Dossiers, onder de open issues: per pull request van welke branch naar welke, wie hem
 * opende en van wie een review gevraagd is. Open gaat naar de pull request in de tab Repository; daar staan de beschrijving en
 * wat je ermee kunt. De lijst is die van de tab Repository (`RepositoryActivityStore`): zolang Dossiers open is, laat hij de
 * backend de forge pollen.
 *
 * Dat de forge de app niet binnenlaat of niet antwoordt, zegt de kaart met issues erboven al; deze kaart zegt het alleen als
 * die er niet is (een forge zonder issues).
 */
@Component({
  selector: 'app-dossier-requests',
  imports: [Icon, InputText],
  templateUrl: './dossier-requests.html',
  styleUrl: './dossier-requests.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DossierRequests {

  protected readonly store = inject(RepositoryActivityStore);
  private readonly router = inject(Router);

  /** De gebruiker van het token op de forge, voor "Awaiting my review"; leeg als die niet bekend is. */
  protected readonly user = inject(ForgeUserStore).user;
  protected readonly view = signal<RequestView>('all');
  protected readonly filter = signal('');

  private readonly activity = this.store.activity;
  protected readonly host = computed(() => this.activity().host || 'the forge');
  /** "pull request" of "merge request", zoals de forge ze noemt. */
  protected readonly name = computed(() => this.activity().name || 'pull request');
  /** De kaart met issues staat er niet: dan zegt deze kaart zelf wat er met de forge is. */
  private readonly alone = computed(() => this.activity().noIssues);
  protected readonly locked = computed(() => this.activity().reason === 'no-access');
  protected readonly shown = computed(() => this.store.loaded() && (this.activity().supported || (this.locked() && this.alone())));
  /** De forge gaf geen (vers) antwoord: de lijst kan van eerder zijn. */
  protected readonly stale = computed(() => {
    const reason = this.activity().reason;

    if (!this.alone()) {
      return '';
    }

    return reason === 'unreachable' ? `${this.host()} did not answer.` : reason === 'rate-limited' ? `${this.host()} asked the app to slow down.` : '';
  });

  protected readonly all = computed(() => newestFirst(this.store.requests()));
  protected readonly mineCount = computed(() => this.all().filter((request) => reviewAskedOf(request, this.user())).length);
  protected readonly requests = computed(() => {
    const user = this.user();
    const mine = this.view() === 'mine' && user !== '';

    return this.all().filter((request) => (!mine || reviewAskedOf(request, user)) && matchesRequest(request, this.filter()));
  });

  /** Waarom de lijst leeg is. */
  protected readonly emptyText = computed(() => {
    if (this.all().length === 0) {
      return 'Nothing open.';
    }

    if (this.filter().trim() !== '') {
      return `No open ${this.name()} matches "${this.filter().trim()}".`;
    }

    return `No review is asked of you. ${plural(this.all().length, this.name())} open in all.`;
  });

  constructor() {

    this.store.watch();
    inject(DestroyRef).onDestroy(() => this.store.unwatch());
  }

  protected reviewers(request: RequestItem): string {

    return reviewerText(request, this.user());
  }

  protected updated(request: RequestItem): string {

    const time = Date.parse(request.updated);

    return Number.isNaN(time) ? '' : `updated ${timeAgo(new Date(time))}`;
  }

  /** Opent de pull request in de tab Repository: de lijst met pull requests, met deze gekozen. */
  protected open(request: RequestItem): void {

    void this.router.navigate(['/repository'], { queryParams: { view: 'requests', choose: `request:${request.number}` } });
  }

  protected refresh(): void {

    void this.store.refreshNow();
  }

  protected openInRepository(): void {

    void this.router.navigate(['/repository'], { queryParams: { view: 'requests' } });
  }

  protected addToken(): void {

    void this.router.navigate(['/settings'], { queryParams: { section: 'forges' } });
  }
}
