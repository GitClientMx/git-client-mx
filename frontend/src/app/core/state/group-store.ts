import { Injectable, computed, inject, signal } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Backend, BackendEvent, Group, GroupFetch, GroupFetchProgress, GroupFolder, Operation } from '../wails/backend';
import { ActionState } from './action-state';
import { RepositoryStore } from './repository-store';
import { ToastStore } from './toast-store';

/** Wat het ophalen van een groep nu doet: de groep, de voortgang per map en, als het klaar is, de samenvatting. */
export interface GroupFetchView {
  group: string;
  running: boolean;
  done: number;
  total: number;
  /** De laatste melding per map, op pad. */
  rows: Record<string, GroupFetchProgress>;
  summary: GroupFetch | null;
}

/** Wat het openen van een groep als tabs deed. */
export interface GroupOpened {
  opened: number;
  /** De mappen die niet open konden: ze bestaan niet meer, of zijn geen repository. */
  skipped: GroupFolder[];
}

/**
 * De groepen repositories (`GroupService` in Go): een naam en een lijst mappen. Een groep open je in één keer als tabs, en Fetch
 * werkt voor de hele groep. Een map die niet meer bestaat, blijft in de groep staan met status `missing`; de gebruiker haalt hem zelf weg.
 */
@Injectable({ providedIn: 'root' })
export class GroupStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly action = ActionState.toasting(inject(ToastStore));

  private readonly groupsState = signal<Group[]>([]);
  private readonly loadedState = signal(false);
  private readonly loadErrorState = signal<AppError | null>(null);
  private readonly fetchState = signal<GroupFetchView | null>(null);
  private running: Operation<GroupFetch> | null = null;

  /** De groepen, in de volgorde waarin ze gemaakt zijn. */
  readonly groups = this.groupsState.asReadonly();
  /** Of de groepen geladen zijn. */
  readonly loaded = this.loadedState.asReadonly();
  /** Wat het laatste ophalen van een groep deed; `null` zolang er niets opgehaald is. */
  readonly fetch = this.fetchState.asReadonly();
  /** Of er een groep wordt opgehaald. */
  readonly fetching = computed(() => this.fetchState()?.running === true);
  /** Of een beheeractie loopt. */
  readonly busy = this.action.busy;
  /** Waarom het laden mislukte; een beheeractie die mislukt, komt als toast. */
  readonly error = this.loadErrorState.asReadonly();

  /** Laadt de groepen met de stand van elke map. */
  async load(): Promise<void> {

    // Apart van de beheeracties: die laden na afloop opnieuw, en dat mag hun fout niet wissen.
    try {
      this.groupsState.set(await this.backend.groups());
      this.loadErrorState.set(null);
    } catch (error) {
      this.loadErrorState.set(toAppError(error));
    }

    this.loadedState.set(true);
  }

  /** Maakt een lege groep. */
  async create(name: string): Promise<boolean> {

    return (await this.action.run(() => this.backend.createGroup(name), { after: () => this.load() })).ok;
  }

  /** Geeft een groep een andere naam. */
  async rename(name: string, to: string): Promise<boolean> {

    return (await this.action.run(() => this.backend.renameGroup(name, to), { after: () => this.load() })).ok;
  }

  /** Haalt een groep weg; de repositories zelf blijven staan. */
  async remove(name: string): Promise<boolean> {

    return (await this.action.run(() => this.backend.deleteGroup(name), { after: () => this.load() })).ok;
  }

  /** Laat de gebruiker een map kiezen en zet de repository daarin in de groep. */
  async addFolder(name: string): Promise<boolean> {

    const result = await this.action.run(async () => {
      const path = await this.backend.chooseDirectory('Add repository to the group');

      if (path === null) {
        return false;
      }

      await this.backend.addGroupFolder(name, path);

      return true;
    }, { after: () => this.load() });

    return result.ok && result.value;
  }

  /** Haalt een map uit de groep, ook als hij niet meer bestaat. */
  async removeFolder(name: string, path: string): Promise<boolean> {

    return (await this.action.run(() => this.backend.removeGroupFolder(name, path), { after: () => this.load() })).ok;
  }

  /** Opent de mappen van de groep die nog een repository zijn, elk in een eigen tab. De rest meldt hij terug. */
  async openAll(name: string): Promise<GroupOpened> {

    const folders = this.groupsState().find((group) => group.name === name)?.folders ?? [];
    const skipped: GroupFolder[] = [];
    let opened = 0;

    for (const folder of folders) {
      if (folder.status !== 'ok' || !(await this.repositories.open(folder.path))) {
        skipped.push(folder);
      } else {
        opened++;
      }
    }

    return { opened, skipped };
  }

  /** Haalt alle repositories van de groep op, een paar tegelijk. Een mislukking in één repository stopt de rest niet. */
  async fetchGroup(name: string): Promise<void> {

    if (this.fetching()) {
      return;
    }

    const total = this.groupsState().find((group) => group.name === name)?.folders.length ?? 0;

    this.fetchState.set({ group: name, running: true, done: 0, total, rows: {}, summary: null });

    const stop = this.backend.on(BackendEvent.GroupFetchProgress, (progress) => {
      this.fetchState.update((view) => {
        if (view === null || view.group.toLowerCase() !== progress.group.toLowerCase()) {
          return view;
        }

        return { ...view, done: progress.done, total: progress.total, rows: { ...view.rows, [progress.path]: progress } };
      });
    });

    this.running = this.backend.fetchGroup(name);

    const result = await this.action.run(() => this.running?.result ?? Promise.reject(new Error('no fetch')));

    stop();
    this.running = null;
    this.fetchState.update((view) => (view === null ? null : { ...view, running: false, summary: result.ok ? result.value : null }));
  }

  /** Breekt het ophalen van de groep af; wat nog niet begon, slaat hij over. */
  cancelFetch(): void {

    this.running?.cancel();
  }

  /** Verbergt de samenvatting van het laatste ophalen. */
  dismissFetch(): void {

    if (!this.fetching()) {
      this.fetchState.set(null);
    }
  }

  /** Verbergt waarom het laden mislukte. */
  dismissError(): void {

    this.loadErrorState.set(null);
  }
}
