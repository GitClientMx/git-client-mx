import { Injectable, computed, inject, signal } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Backend, UpdateRelease, UpdateStatus } from '../wails/backend';
import { ToastStore } from './toast-store';

/** Hoe lang na het starten de app voor het eerst zoekt: niet tijdens het openen zelf. */
export const FIRST_CHECK_MS = 30_000;

/** Daarna zoekt de app elke dag. */
export const CHECK_INTERVAL_MS = 24 * 60 * 60 * 1000;

/** De versie die de gebruiker met Later wegklikte; die meldt de app niet nog eens. */
const DISMISSED_KEY = 'update-dismissed';

/**
 * Updates van de app: de versie, of hij vanzelf zoekt, en een nieuwere release als die er is.
 * Alleen een release-build voor Windows zoekt; de backend zegt dat in `status().supported`.
 *
 * Vanzelf zoeken gaat stil: lukt het niet (offline), dan meldt de app niets. Met de hand zoeken
 * (bij Instellingen) laat een fout wel zien.
 */
@Injectable({ providedIn: 'root' })
export class UpdateStore {

  private readonly backend = inject(Backend);
  private readonly toasts = inject(ToastStore);

  private readonly statusState = signal<UpdateStatus | null>(null);
  private readonly releaseState = signal<UpdateRelease | null>(null);
  private readonly checkingState = signal(false);
  private readonly checkedState = signal(false);
  private readonly installingState = signal(false);
  private readonly errorState = signal<AppError | null>(null);
  private readonly dismissedState = signal(readDismissed());

  private timer: ReturnType<typeof setTimeout> | null = null;

  /** De versie, en of en hoe de app zoekt; `null` tot hij geladen is. */
  readonly status = this.statusState.asReadonly();
  /** De nieuwere release die het laatst gevonden is, of `null`. */
  readonly release = this.releaseState.asReadonly();
  /** Of de app nu zoekt. */
  readonly checking = this.checkingState.asReadonly();
  /** Of er sinds het starten met succes gezocht is, ook als er niets was. */
  readonly checked = this.checkedState.asReadonly();
  /** Of de installer nu opgehaald wordt; daarna sluit de app. */
  readonly installing = this.installingState.asReadonly();
  /** Waarom installeren of de releasepagina openen niet lukte, voor de update-dialoog; of `null`. */
  readonly error = this.errorState.asReadonly();
  /** De release om te melden in de statusbalk: gevonden en niet met Later weggeklikt. */
  readonly offer = computed(() => {
    const release = this.releaseState();

    return release !== null && release.version !== this.dismissedState() ? release : null;
  });

  /** Laadt de status en zoekt, als dat aan staat, na een halve minuut en daarna elke dag. */
  async start(): Promise<void> {

    await this.loadStatus();
    this.schedule(FIRST_CHECK_MS);
  }

  /** Stopt het vanzelf zoeken. */
  stop(): void {

    if (this.timer !== null) {
      clearTimeout(this.timer);
      this.timer = null;
    }
  }

  /** Laadt de versie en de instelling (opnieuw). */
  async loadStatus(): Promise<void> {

    try {
      this.statusState.set(await this.backend.updateStatus());
    } catch {
      // Zonder status zoekt de app niet; de rest werkt gewoon.
    }
  }

  /** Zet het vanzelf zoeken aan of uit. */
  async setAutomatic(automatic: boolean): Promise<void> {

    try {
      await this.backend.setAutomaticUpdates(automatic);
      this.statusState.update((status) => (status === null ? status : { ...status, automatic }));
      this.schedule(FIRST_CHECK_MS);
    } catch (error) {
      this.toasts.failure(error);
    }
  }

  /**
   * Zoekt de nieuwste release. Met `manual` (de knop bij Instellingen) komt een fout als toast en komt
   * een eerder weggeklikte versie terug.
   */
  async check(manual = false): Promise<void> {

    if (this.checkingState()) {
      return;
    }

    this.checkingState.set(true);

    if (manual) {
      this.dismiss(null);
    }

    try {
      this.releaseState.set(await this.backend.checkForUpdate());
      this.checkedState.set(true);
    } catch (error) {
      if (manual) {
        this.toasts.failure(error);
      }
    } finally {
      this.checkingState.set(false);
    }
  }

  /** Haalt de installer op en start hem; de app sluit daarna vanzelf. */
  async install(): Promise<void> {

    this.errorState.set(null);
    this.installingState.set(true);

    try {
      await this.backend.installUpdate();
    } catch (error) {
      this.errorState.set(toAppError(error));
      this.installingState.set(false);
    }
  }

  /** Meldt deze versie niet meer in de statusbalk; `null` haalt dat weer weg. */
  dismiss(version: string | null = this.releaseState()?.version ?? null): void {

    this.dismissedState.set(version);

    try {
      if (version === null) {
        localStorage.removeItem(DISMISSED_KEY);
      } else {
        localStorage.setItem(DISMISSED_KEY, version);
      }
    } catch {
      // Zonder opslag komt de melding na een herstart terug.
    }
  }

  /** Opent de releasepagina in de browser. */
  async openReleasePage(): Promise<void> {

    const release = this.releaseState();

    if (release !== null) {
      try {
        await this.backend.openUrl(release.url);
      } catch (error) {
        this.errorState.set(toAppError(error));
      }
    }
  }

  private schedule(delay: number): void {

    this.stop();

    const status = this.statusState();

    if (status === null || !status.supported || !status.automatic) {
      return;
    }

    this.timer = setTimeout(() => {
      void this.check().then(() => this.schedule(CHECK_INTERVAL_MS));
    }, delay);
  }
}

function readDismissed(): string | null {

  try {
    return localStorage.getItem(DISMISSED_KEY);
  } catch {
    return null;
  }
}
