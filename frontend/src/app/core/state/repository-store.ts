import { Injectable, computed, inject, signal } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Backend, Head, RecentRepository, Repository } from '../wails/backend';

const APP_TITLE = 'Git Client MX';

/**
 * De geopende repository en de recente lijst. Voor nu één repository tegelijk; meerdere tabs
 * of vensters komen na de MVP.
 */
@Injectable({ providedIn: 'root' })
export class RepositoryStore {

  private readonly backend = inject(Backend);

  private readonly repositoryState = signal<Repository | null>(null);
  private readonly openingState = signal(false);
  private readonly errorState = signal<AppError | null>(null);
  private readonly recentState = signal<RecentRepository[]>([]);

  /** De geopende repository, of `null`. */
  readonly repository = this.repositoryState.asReadonly();
  /** Of er nu een repository geopend wordt. */
  readonly opening = this.openingState.asReadonly();
  /** De fout van de laatste poging om te openen, of `null`. */
  readonly error = this.errorState.asReadonly();
  /** Of er een repository open is. */
  readonly isOpen = computed(() => this.repositoryState() !== null);
  /** De recente repositories, de laatst geopende eerst. */
  readonly recent = this.recentState.asReadonly();

  /**
   * Laat de gebruiker een map kiezen en opent die.
   *
   * @returns of er een repository geopend is; `false` bij annuleren of een fout.
   */
  async chooseAndOpen(): Promise<boolean> {

    this.errorState.set(null);

    let path: string | null;

    try {
      path = await this.backend.chooseDirectory('Repository openen');
    } catch (error) {
      this.errorState.set(toAppError(error));

      return false;
    }

    return path === null ? false : this.open(path);
  }

  /**
   * Opent de werkmap waar `path` in ligt.
   *
   * @returns of het gelukt is; zo niet, dan staat de reden in `error`.
   */
  async open(path: string): Promise<boolean> {

    this.openingState.set(true);
    this.errorState.set(null);

    try {
      const repository = await this.backend.openRepository(path);

      this.repositoryState.set(repository);
      await this.updateWindowTitle(repository);

      return true;
    } catch (error) {
      this.errorState.set(toAppError(error));

      return false;
    } finally {
      this.openingState.set(false);
      void this.loadRecent();
    }
  }

  /** Sluit de repository. */
  async close(): Promise<void> {

    const repository = this.repositoryState();

    this.repositoryState.set(null);
    this.errorState.set(null);

    if (repository !== null) {
      try {
        await this.backend.closeRepository(repository.root);
      } catch {
        // Ook als de backend niet meer weet dat hij open was: hier is hij dicht.
      }
    }

    await this.updateWindowTitle(null);
  }

  /** Werkt HEAD bij, bijvoorbeeld na een commit of een nieuwe status. */
  updateHead(head: Head): void {

    this.repositoryState.update((repository) => (repository === null ? null : { ...repository, head }));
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

  private async updateWindowTitle(repository: Repository | null): Promise<void> {

    const title = repository === null ? APP_TITLE : `${repository.name} — ${APP_TITLE}`;

    document.title = title;

    // Een venstertitel die niet bijwerkt, is geen reden om het openen te laten mislukken.
    try {
      await this.backend.setWindowTitle(title);
    } catch {
      // Bewust genegeerd.
    }
  }
}
