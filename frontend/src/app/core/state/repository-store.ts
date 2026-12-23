import { Injectable, computed, inject, signal } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Backend, Head, RecentRepository, Repository, RiskyConfig } from '../wails/backend';
import { ActionState } from './action-state';
import { ToastStore } from './toast-store';
import { readStoredJson, writeStoredJson } from '../../shared/storage';

const APP_TITLE = 'Git Client MX';

/** Onder deze sleutel staan de open tabs, om ze na een herstart terug te zetten. */
const TABS_KEY = 'open-repositories';

/** Wat er van de tabs bewaard wordt. */
interface SavedTabs {
  roots: string[];
  active: string | null;
}

/**
 * De open repositories, als tabs, met de actieve, en de recente lijst.
 *
 * De rest van de app werkt met de actieve repository (`repository`): wisselen van tab laat alle
 * stores opnieuw laden, net als het openen van een andere repository. De andere tabs blijven in
 * de backend open en gevolgd, zodat terugwisselen meteen kan.
 */
@Injectable({ providedIn: 'root' })
export class RepositoryStore {

  private readonly backend = inject(Backend);
  private readonly toasts = inject(ToastStore);

  private readonly tabsState = signal<Repository[]>([]);
  private readonly activeRoot = signal<string | null>(null);
  /** Een werkmap openen; een fout wordt een toast. */
  private readonly opener = ActionState.toasting(this.toasts);
  private readonly recentState = signal<RecentRepository[]>([]);
  /** Tabs die bij het herstellen niet opengingen, maar misschien later wel (USB, VPN): ze blijven bewaard. */
  private unreachable: string[] = [];

  /** De open repositories, in de volgorde van de tabs. */
  readonly tabs = this.tabsState.asReadonly();
  /** De actieve repository, of `null`. */
  readonly repository = computed(() => this.tabsState().find((tab) => tab.root === this.activeRoot()) ?? null);
  /**
   * De root van de actieve repository, of `null`. Lees deze in een effect dat alleen bij een andere repository opnieuw moet:
   * `repository()` is na elke commit of andere HEAD een nieuw object.
   */
  readonly root = computed(() => this.repository()?.root ?? null);
  /** De titel van het venster zonder eigen paginatitel: de actieve repository, of alleen de naam van de app. */
  readonly title = computed(() => {
    const repository = this.repository();

    return repository === null ? APP_TITLE : `${repository.name} — ${APP_TITLE}`;
  });
  /** Of er nu een repository geopend wordt. */
  readonly opening = this.opener.busy;
  /** Of er een repository open is. */
  readonly isOpen = computed(() => this.repository() !== null);
  /** De recente repositories, de laatst geopende eerst. */
  readonly recent = this.recentState.asReadonly();

  /**
   * Laat de gebruiker een map kiezen en opent die in een nieuwe tab.
   *
   * @returns of er een repository geopend is; `false` bij annuleren of een fout (die komt in een toast).
   */
  async chooseAndOpen(): Promise<boolean> {

    // Annuleren geeft ook null: dan is er niets te openen, en bij een fout staat de reden in een toast.
    const path = await this.toasts.attempt(() => this.backend.chooseDirectory('Open repository'));

    return path === null ? false : this.open(path);
  }

  /**
   * Opent de werkmap waar `path` in ligt, in een nieuwe tab; staat hij al open, dan wordt die tab
   * actief.
   *
   * @returns of het gelukt is; zo niet, dan staat de reden in een toast.
   */
  async open(path: string): Promise<boolean> {

    const result = await this.opener.run(
      async () => {
        const repository = await this.backend.openRepository(path);

        this.tabsState.update((tabs) =>
          tabs.some((tab) => tab.root === repository.root) ? tabs.map((tab) => (tab.root === repository.root ? repository : tab)) : [...tabs, repository],
        );
        await this.activate(repository.root);
      },
      { after: () => void this.loadRecent() },
    );

    return result.ok;
  }

  /** Maakt een open tab actief. */
  async activate(root: string): Promise<void> {

    if (!this.tabsState().some((tab) => tab.root === root)) {
      return;
    }

    this.activeRoot.set(root);
    this.save();
    await this.updateWindowTitle();
  }

  /** De volgende tab (of met `step` -1 de vorige) actief maken, rondom. */
  async activateNext(step = 1): Promise<void> {

    const tabs = this.tabsState();
    const index = tabs.findIndex((tab) => tab.root === this.activeRoot());

    if (tabs.length > 1 && index >= 0) {
      await this.activate(tabs[(index + step + tabs.length) % tabs.length].root);
    }
  }

  /** Sluit een tab, standaard de actieve; de tab ernaast wordt dan actief. */
  async close(root = this.activeRoot()): Promise<void> {

    const tabs = this.tabsState();
    const index = tabs.findIndex((tab) => tab.root === root);

    if (root === null || index < 0) {
      return;
    }

    const rest = tabs.filter((tab) => tab.root !== root);

    this.tabsState.set(rest);

    if (this.activeRoot() === root) {
      this.activeRoot.set(rest[Math.min(index, rest.length - 1)]?.root ?? null);
    }

    this.save();

    try {
      await this.backend.closeRepository(root);
    } catch {
      // Ook als de backend niet meer weet dat hij open was: hier is hij dicht.
    }

    await this.updateWindowTitle();
  }

  /** Sluit alle tabs in één keer; daarna is er geen repository meer open. */
  async closeAll(): Promise<void> {

    for (const tab of [...this.tabsState()]) {
      await this.close(tab.root);
    }
  }

  /**
   * Opent de tabs van de vorige keer weer, met dezelfde actieve. Wat niet meer bestaat, valt weg.
   *
   * @returns of er iets geopend is.
   */
  async restore(): Promise<boolean> {

    const saved = readTabs();

    for (const root of saved.roots) {
      try {
        const repository = await this.backend.openRepository(root);

        this.tabsState.update((tabs) => (tabs.some((tab) => tab.root === repository.root) ? tabs : [...tabs, repository]));
      } catch (error) {
        const appError = toAppError(error);

        // Geen repository meer, of de map is verwijderd (een opgeruimde worktree): die tab komt niet terug.
        // Elke andere fout (map tijdelijk onbereikbaar) houdt de tab in de bewaarde lijst, zodat de
        // volgende start het opnieuw probeert.
        if (appError.code !== 'not_repository' && appError.code !== 'folder_removed') {
          this.unreachable.push(root);
          this.toasts.failure(new AppError(appError.code, `${root} could not be opened and stays in your saved tabs: ${appError.detail}`));
        }
      }
    }

    const tabs = this.tabsState();

    if (tabs.length === 0) {
      return false;
    }

    await this.activate(tabs.some((tab) => tab.root === saved.active) && saved.active !== null ? saved.active : tabs[0].root);
    void this.loadRecent();

    return true;
  }

  /** Werkt HEAD van de repository op `root` bij, bijvoorbeeld na een commit of een nieuwe status; ook als die tab niet actief is. */
  updateHead(root: string, head: Head): void {

    this.tabsState.update((tabs) => tabs.map((tab) => (tab.root === root ? { ...tab, head } : tab)));
  }

  /** Werkt de niet vertrouwde config van de repository op `root` bij, bijvoorbeeld na Trust; ook als die tab niet actief is. */
  updateUntrusted(root: string, risks: readonly RiskyConfig[]): void {

    this.tabsState.update((tabs) => tabs.map((tab) => (tab.root === root ? { ...tab, untrustedConfig: [...risks] } : tab)));
  }

  /** Laadt de recente repositories (opnieuw). */
  async loadRecent(): Promise<void> {

    try {
      this.recentState.set(await this.backend.recentRepositories());
    } catch {
      // Zonder recente lijst werkt de app gewoon; de lijst blijft dan zoals hij was.
    }
  }

  /** Haalt een repository uit de recente lijst. */
  async forgetRecent(path: string): Promise<void> {

    try {
      await this.backend.forgetRecentRepository(path);
    } finally {
      await this.loadRecent();
    }
  }

  private save(): void {

    const open = this.tabsState().map((tab) => tab.root);
    const saved: SavedTabs = { roots: [...open, ...this.unreachable.filter((root) => !open.includes(root))], active: this.activeRoot() };

    writeStoredJson(TABS_KEY, saved);
  }

  private async updateWindowTitle(): Promise<void> {

    const title = this.title();

    // Een pagina met een eigen titel (Dossiers, Search) wint hiervan tot de volgende navigatie.
    document.title = title;

    // Een venstertitel die niet bijwerkt, is geen reden om het openen te laten mislukken.
    try {
      await this.backend.setWindowTitle(title);
    } catch {
      // Bewust genegeerd.
    }
  }
}

function readTabs(): SavedTabs {

  const parsed = readStoredJson(TABS_KEY);

  if (typeof parsed === 'object' && parsed !== null && Array.isArray((parsed as SavedTabs).roots)) {
    const { roots, active } = parsed as SavedTabs;

    return { roots: roots.filter((root): root is string => typeof root === 'string'), active: typeof active === 'string' ? active : null };
  }

  // Kapot of niet te lezen: zonder tabs beginnen.
  return { roots: [], active: null };
}
