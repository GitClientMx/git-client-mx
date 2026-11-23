import { Injectable, computed, inject, signal } from '@angular/core';

import { HotspotStore } from '../../core/state/hotspot-store';
import { Latest } from '../../core/state/latest';
import { RepositoryStore } from '../../core/state/repository-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, Outgoing } from '../../core/wails/backend';
import { areas, checks, days, hotFiles, worst } from './outgoing-summary';

/**
 * Wat er met een push van de huidige branch meegaat (canvas D16), voor het venster onder Push en de pagina Outgoing:
 * de commits, de bestanden, de mappen, en de controles. Laadt als iemand het vraagt (`load`), en opnieuw na een push.
 */
@Injectable({ providedIn: 'root' })
export class OutgoingStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly hotspots = inject(HotspotStore);
  private readonly request = new Latest();
  /** De repository van wat er nu staat. */
  private loadedFor = '';

  private readonly outgoingState = signal<Outgoing | null>(null);
  private readonly loadingState = signal(false);
  private readonly errorState = signal<AppError | null>(null);

  readonly outgoing = this.outgoingState.asReadonly();
  readonly loading = this.loadingState.asReadonly();
  readonly error = this.errorState.asReadonly();

  readonly hot = computed(() => {
    const outgoing = this.outgoing();

    return outgoing === null ? [] : hotFiles(outgoing, this.hotspots.report()?.files ?? []);
  });
  readonly checks = computed(() => {
    const outgoing = this.outgoing();

    return outgoing === null || outgoing.commits.length === 0 ? [] : checks(outgoing, this.hot());
  });
  readonly worst = computed(() => worst(this.checks()));
  readonly areas = computed(() => areas(this.outgoing()?.files ?? []));
  readonly days = computed(() => days(this.outgoing()?.commits ?? []));

  /** Haalt op wat er meegaat, voor de repository van het actieve tabblad. */
  async load(): Promise<void> {

    const root = this.repositories.repository()?.root;
    const isCurrent = this.request.next();

    this.hotspots.load();

    if (root === undefined) {
      this.outgoingState.set(null);

      return;
    }

    // Een andere repository: niet even de commits van de vorige tonen.
    if (this.outgoingState() !== null && this.loadedFor !== root) {
      this.outgoingState.set(null);
    }

    this.loadingState.set(true);
    this.errorState.set(null);

    try {
      const outgoing = await this.backend.outgoing(root);

      if (isCurrent()) {
        this.outgoingState.set(outgoing);
        this.loadedFor = root;
      }
    } catch (error) {
      if (isCurrent()) {
        this.errorState.set(toAppError(error));
      }
    } finally {
      if (isCurrent()) {
        this.loadingState.set(false);
      }
    }
  }
}
