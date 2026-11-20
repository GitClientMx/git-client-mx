import { Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { IssueLinkConfig } from '../../shared/issue-links';
import { AppError, toAppError } from '../wails/app-error';
import { Backend, IssueTracker } from '../wails/backend';
import { Latest } from './latest';
import { RepositoryStore } from './repository-store';

/**
 * De links van issues voor de repository in de tab (`IssueService` in Go): het sjabloon van de forge voor `#123` en de
 * trackers die de gebruiker instelde voor sleutels als `PROJ-45`. Er worden geen titels opgehaald: de app weet alleen
 * waar een issue staat.
 */
@Injectable({ providedIn: 'root' })
export class IssueStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  private readonly forgeUrlState = signal('');
  private readonly trackersState = signal<IssueTracker[]>([]);
  private readonly busyState = signal(false);
  private readonly request = new Latest();
  private readonly root = computed(() => this.repositories.repository()?.root ?? null);

  /** De ingestelde trackers, in de volgorde van de gebruiker. */
  readonly trackers = this.trackersState.asReadonly();
  readonly busy = this.busyState.asReadonly();
  /** Wat `linkIssues` nodig heeft. */
  readonly config = computed<IssueLinkConfig>(() => ({ forgeUrl: this.forgeUrlState(), trackers: this.trackersState() }));

  constructor() {

    let lastRoot = untracked(this.root);

    effect(() => {
      const root = this.root();

      if (root !== lastRoot) {
        lastRoot = root;
        untracked(() => {
          this.request.invalidate();
          this.forgeUrlState.set('');
          this.trackersState.set([]);
          void this.load();
        });
      }
    });

    if (lastRoot !== null) {
      void this.load();
    }
  }

  async load(): Promise<void> {

    const root = this.root();

    if (root === null) {
      return;
    }

    const isCurrent = this.request.next();

    try {
      const links = await this.backend.issueLinks(root);

      if (isCurrent()) {
        this.forgeUrlState.set(links.forgeUrl);
        this.trackersState.set(links.trackers);
      }
    } catch {
      // Zonder links blijft de tekst gewone tekst.
    }
  }

  /** Bewaart de trackers; `null` als het lukte, anders de fout, zodat de dialoog open kan blijven met de invoer. */
  async save(trackers: IssueTracker[]): Promise<AppError | null> {

    const root = this.root();

    if (root === null || this.busyState()) {
      return null;
    }

    this.busyState.set(true);
    this.request.invalidate();

    try {
      this.trackersState.set(await this.backend.saveIssueTrackers(root, trackers));
    } catch (error) {
      return toAppError(error);
    } finally {
      this.busyState.set(false);
    }

    return null;
  }
}
