import { Injectable, computed, inject, signal } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Backend, GitInfo } from '../wails/backend';

/**
 * Wat de app over zijn omgeving weet: welke git er is en of die nieuw genoeg is.
 */
@Injectable({ providedIn: 'root' })
export class SystemStore {

  private readonly backend = inject(Backend);

  private readonly gitInfoState = signal<GitInfo | null>(null);
  private readonly errorState = signal<AppError | null>(null);

  /** De gevonden git, of `null` zolang die niet bekend is. */
  readonly gitInfo = this.gitInfoState.asReadonly();
  /** Waarom git niet bruikbaar is, of `null`. */
  readonly error = this.errorState.asReadonly();
  /** Of git gevonden is en nieuw genoeg is. */
  readonly gitUsable = computed(() => this.gitInfoState()?.supported === true);

  /** Zoekt git (opnieuw) op. */
  async load(): Promise<void> {

    try {
      this.gitInfoState.set(await this.backend.gitInfo());
      this.errorState.set(null);
    } catch (error) {
      this.gitInfoState.set(null);
      this.errorState.set(toAppError(error));
    }
  }
}
