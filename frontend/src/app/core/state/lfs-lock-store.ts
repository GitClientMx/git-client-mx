import { Injectable, computed, inject, signal } from '@angular/core';

import { ActionState } from './action-state';
import { Latest } from './latest';
import { AppError, toAppError } from '../wails/app-error';
import { Backend, LFSLockable, LFSLockInfo, LFSLocks } from '../wails/backend';
import { ChangesStore } from './changes-store';

/**
 * Hoe het ontgrendelen afliep. `uncommitted`: het bestand heeft wijzigingen; de weergave vraagt of het
 * toch moet. `refused`: de server weigerde en zegt niet van wie sloten zijn; het slot is waarschijnlijk
 * van een ander, en de weergave vraagt of het toch moet.
 */
export type UnlockOutcome = 'done' | 'uncommitted' | 'refused' | 'failed';

/**
 * De sloten (Git LFS locks) op de server van de remote van een repository.
 *
 * Elke keer dat de lijst gevraagd wordt, praat git-lfs met de server over het netwerk, en dat duurt
 * op Windows een paar seconden; een server die een login wil, laat zelfs een dialoog zien. Daarom
 * laadt de store niet vanzelf: de weergave activeert hem (`activate`) met de repository, en alleen
 * als die Git LFS gebruikt en git-lfs er is. Daarna ververst hij na een actie of met `refresh`, niet
 * bij elke verandering van de status. Een fout (geen server, geen locks, niet ingelogd) is een
 * melding bij de lijst en geen lege lijst: de uitvoer van git-lfs zelf is bij zo'n fout ook leeg.
 */
@Injectable({ providedIn: 'root' })
export class LfsLockStore {

  private readonly backend = inject(Backend);
  private readonly changes = inject(ChangesStore);

  private readonly state = signal<LFSLocks | null>(null);
  private readonly errorState = signal<AppError | null>(null);
  private readonly loadingState = signal(false);
  private readonly action = new ActionState();
  private readonly request = new Latest();
  private readonly lockableState = signal<LFSLockable | null>(null);
  private readonly lockableRequest = new Latest();
  /** De repository waarvan de sloten hier staan. */
  private root: string | null = null;

  /** De sloten, op pad. */
  readonly locks = computed<LFSLockInfo[]>(() => this.state()?.locks ?? []);
  /**
   * Lockable bestanden die alleen-lezen staan en waar niemand een slot op heeft: die kun je niet
   * bewerken voor je ze vastlegt. Het slot van een ander staat in `locks`, niet hier.
   */
  readonly lockable = computed<string[]>(() => {
    const locked = new Set(this.locks().map((lock) => lock.path));

    return (this.lockableState()?.files ?? []).filter((file) => !locked.has(file));
  });
  /** De lijst met lockable bestanden is niet volledig: er zijn meer LFS-bestanden dan de app bekijkt. */
  readonly lockableTruncated = computed(() => this.lockableState()?.truncated ?? false);
  /** De server zegt welke sloten van de gebruiker zelf zijn; anders is "van jou" niet te tonen. */
  readonly ownershipKnown = computed(() => this.state()?.ownershipKnown ?? false);
  /** De lijst is minstens één keer opgehaald. */
  readonly loaded = computed(() => this.state() !== null);
  readonly loading = this.loadingState.asReadonly();
  /** Waarom de lijst niet te lezen was. */
  readonly error = this.errorState.asReadonly();
  /** Of een slot leggen of opheffen loopt. */
  readonly busy = this.action.busy;
  /** Waarom het laatste slot leggen of opheffen mislukte. */
  readonly actionError = this.action.error;

  /**
   * Laadt de sloten van `root`, als dat daarvoor nog niet gebeurd is. Een andere repository begint
   * met een lege lijst: de sloten van de vorige blijven nooit staan.
   */
  activate(root: string | null): void {

    if (root === this.root) {
      return;
    }

    this.root = root;
    this.request.invalidate();
    this.lockableRequest.invalidate();
    this.lockableState.set(null);
    this.state.set(null);
    this.errorState.set(null);
    this.loadingState.set(false);
    this.action.clear();

    if (root !== null) {
      void this.refresh();
    }
  }

  /** Vraagt de sloten (opnieuw) aan de server. */
  async refresh(): Promise<void> {

    const root = this.root;
    const isCurrent = this.request.next();

    if (root === null) {
      return;
    }

    this.loadingState.set(true);
    void this.loadLockable(root);

    try {
      const locks = await this.backend.lfsLocks(root);

      if (isCurrent()) {
        this.state.set(locks);
        this.errorState.set(null);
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

  /**
   * Haalt de LFS-bestanden van de huidige commit op en zet ze in de werkmap (`git lfs pull`). Daarna
   * staan er andere bestanden in de werkmap, dus de status ververst. Een fout staat in `actionError`.
   */
  async pull(): Promise<boolean> {

    const root = this.root;

    if (root === null) {
      return false;
    }

    const result = await this.action.run(() => this.backend.lfsPull(root), { after: () => this.changes.refresh() });

    return result.ok;
  }

  /**
   * Stuurt de LFS-objecten van de huidige branch naar de LFS-server (`git lfs push`). Er verandert
   * niets in de werkmap. Een fout staat in `actionError`.
   */
  async push(): Promise<boolean> {

    const root = this.root;

    if (root === null) {
      return false;
    }

    const result = await this.action.run(() => this.backend.lfsPush(root));

    return result.ok;
  }

  /** Legt een slot op een bestand (een pad in de repository). */
  async lock(path: string): Promise<boolean> {

    const root = this.root;

    if (root === null) {
      return false;
    }

    const result = await this.action.run(() => this.backend.lfsLock(root, path), { after: () => this.refresh() });

    return result.ok;
  }

  /**
   * Heft een slot op. Zonder `force` weigert git-lfs een bestand met ongecommitte wijzigingen: dat is
   * geen fout om te melden maar een vraag voor de gebruiker (`uncommitted`).
   */
  async unlock(lock: LFSLockInfo, force: boolean): Promise<UnlockOutcome> {

    const root = this.root;

    if (root === null) {
      return 'failed';
    }

    const result = await this.action.run(() => this.backend.lfsUnlock(root, lock.id, force), {
      report: (error) => error.code !== 'lfs_unlock_uncommitted' && error.code !== 'lfs_unlock_refused',
      after: () => this.refresh(),
    });

    if (result.ok) {
      return 'done';
    }

    switch (result.error.code) {
      case 'lfs_unlock_uncommitted':
        return 'uncommitted';
      case 'lfs_unlock_refused':
        return 'refused';
      default:
        return 'failed';
    }
  }

  /** De lockable bestanden die alleen-lezen staan: goedkoop en lokaal. Een fout is hier geen melding. */
  private async loadLockable(root: string): Promise<void> {

    const isCurrent = this.lockableRequest.next();

    try {
      const lockable = await this.backend.lfsLockable(root);

      if (isCurrent()) {
        this.lockableState.set(lockable);
      }
    } catch {
      if (isCurrent()) {
        this.lockableState.set(null);
      }
    }
  }
}
