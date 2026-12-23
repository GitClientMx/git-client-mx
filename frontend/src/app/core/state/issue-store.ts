import { Injectable, computed, inject } from '@angular/core';

import { IssueLinkConfig } from '../../shared/issue-links';
import { AppError } from '../wails/app-error';
import { Backend, IssueDetails, IssueLinks, IssueTracker } from '../wails/backend';
import { ActionState } from './action-state';
import { RepositoryResource } from './repository-resource';
import { RepositoryStore } from './repository-store';

/** Geen forge en geen trackers: zo begint elke repository. */
const NO_LINKS: IssueLinks = { forgeUrl: '', trackers: [] };

/**
 * De links van issues voor de repository in de tab (`IssueService` in Go): het sjabloon van de forge voor `#123` en de
 * trackers die de gebruiker instelde voor sleutels als `PROJ-45`. De titel en de stand van `#123` komen pas als iemand
 * erom vraagt (de tooltip, New agent from issue), bij de forge van de remote; trackers buiten de forge hebben geen API.
 */
@Injectable({ providedIn: 'root' })
export class IssueStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  /** Bewaren; de fout gaat terug naar de dialoog, die er zelf iets mee doet. */
  private readonly action = new ActionState();
  private readonly cache = new Map<number, Promise<IssueDetails | null>>();
  private readonly trackerCache = new Map<string, Promise<IssueDetails | null>>();
  private readonly root = this.repositories.root;
  // Zonder links blijft de tekst gewone tekst; een fout laat de vorige staan.
  private readonly links = new RepositoryResource<IssueLinks>(this.root, (root) => this.backend.issueLinks(root), NO_LINKS, {
    onSwitch: () => {
      this.cache.clear();
      this.trackerCache.clear();
    },
  });

  /** De ingestelde trackers, in de volgorde van de gebruiker. */
  readonly trackers = computed(() => this.links.value().trackers);
  readonly busy = this.action.busy;
  /** Wat `linkIssues` nodig heeft. */
  readonly config = computed<IssueLinkConfig>(() => ({ forgeUrl: this.links.value().forgeUrl, trackers: this.trackers() }));

  load(): Promise<void> {

    return this.links.reload();
  }

  /**
   * De issue met dit nummer bij de forge van de remote, één keer per repository opgehaald. `null` als de forge hem niet
   * kan lezen, de issue er niet is of het mislukte; de verwijzing blijft dan een gewone link. Met `fresh` vraagt het de
   * forge opnieuw: wie een issue opent om hem te lezen, wil de tekst van nu, niet die van de tooltip van een uur geleden.
   */
  details(number: number, fresh = false): Promise<IssueDetails | null> {

    const root = this.root();

    if (root === null) {
      return Promise.resolve(null);
    }

    if (fresh) {
      this.cache.delete(number);
    }

    let found = this.cache.get(number);

    if (found === undefined) {
      found = this.backend
        .issueDetails(root, number)
        .then((details) => (details.supported && details.found ? details : null))
        .catch(() => {
          // Een weigering of een storing: de volgende keer opnieuw proberen.
          this.cache.delete(number);

          return null;
        });
      this.cache.set(number, found);
    }

    return found;
  }

  /**
   * De issue met deze sleutel (`PROJ-45`) bij de tracker met een API-koppeling, één keer per repository opgehaald. `null`
   * als de tracker geen koppeling heeft, er geen sleutel in de kluis staat, de issue er niet is of het mislukte.
   */
  trackerDetails(key: string): Promise<IssueDetails | null> {

    const root = this.root();

    if (root === null) {
      return Promise.resolve(null);
    }

    let found = this.trackerCache.get(key);

    if (found === undefined) {
      found = this.backend
        .trackerDetails(root, key)
        .then((details) => (details.supported && details.found ? details : null))
        .catch(() => {
          this.trackerCache.delete(key);

          return null;
        });
      this.trackerCache.set(key, found);
    }

    return found;
  }

  /** Of de sleutel (`PROJ-45`) bij een tracker hoort waarvan de app de issue kan lezen. */
  readsTracker(key: string): boolean {

    const prefix = key.split('-')[0].toUpperCase();

    return this.trackers().some((tracker) => tracker.prefix.toUpperCase() === prefix && tracker.kind !== '');
  }

  /** Vergeet wat de app van issue `number` wist, bijvoorbeeld nadat hij gesloten is: de volgende vraag gaat naar de forge. */
  forget(number: number): void {

    this.cache.delete(number);
  }

  /** Bewaart de trackers; `null` als het lukte, anders de fout, zodat de dialoog open kan blijven met de invoer. */
  async save(trackers: IssueTracker[]): Promise<AppError | null> {

    const root = this.root();

    if (root === null || this.busy()) {
      return null;
    }

    // Een load die nog loopt, zou de bewaarde trackers overschrijven.
    this.links.invalidate();

    const result = await this.action.run(() => this.backend.saveIssueTrackers(root, trackers), { report: () => false });

    if (!result.ok) {
      return result.error;
    }

    this.links.set({ ...this.links.value(), trackers: result.value });
    // Een andere sleutel of koppeling geeft andere antwoorden.
    this.trackerCache.clear();

    return null;
  }
}
