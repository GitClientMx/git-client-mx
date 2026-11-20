import { DestroyRef, Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { Backend, CIState, CiStatuses } from '../wails/backend';
import { RepositoryStore } from './repository-store';

/** Zo lang nadat de commits in beeld veranderden, vraagt de store pas: niet bij elke scrollstap. */
export const CI_ASK_DELAY = 250;

/** Zo vaak vraagt de store opnieuw zolang er in beeld CI loopt. */
export const CI_POLL_INTERVAL = 20_000;

/**
 * De CI-status van commits in de geopende repository, van de forge achter de remote. Alleen voor
 * wat in beeld is: de lijst meldt met `show` welke commits dat zijn. Wat de store eenmaal weet,
 * blijft staan tot de repository wisselt; de backend houdt zelf een cache bij, zodat terugscrollen
 * de forge niet opnieuw vraagt.
 *
 * Geen status is geen fout: zonder forge, verbinding of toegang staat er gewoon niets.
 */
@Injectable({ providedIn: 'root' })
export class CiStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  private readonly statusesState = signal<CiStatuses>({});
  private readonly root = computed(() => this.repositories.repository()?.root ?? null);

  /** De laatst bekende status per commit-hash; een commit zonder status staat er niet in. */
  readonly statuses = this.statusesState.asReadonly();

  /** De commits die nu in beeld zijn. */
  private visible: string[] = [];
  private timer: ReturnType<typeof setTimeout> | undefined;
  private asking = false;
  /** Er kwam een nieuwe vraag terwijl de vorige nog liep. */
  private again = false;
  /** Verhoogd bij een andere repository; een antwoord voor een eerdere telt dan niet. */
  private generation = 0;

  constructor() {

    let lastRoot = untracked(this.root);

    effect(() => {
      const root = this.root();

      if (root !== lastRoot) {
        lastRoot = root;
        untracked(() => this.reset());
      }
    });

    inject(DestroyRef).onDestroy(() => clearTimeout(this.timer));
  }

  /** Deze commits zijn nu in beeld; de store vraagt hun status even later. */
  show(hashes: string[]): void {

    this.visible = hashes;
    this.schedule(CI_ASK_DELAY);
  }

  /** Opent de pagina op de forge met de CI van deze commit, in de browser. Zonder pagina gebeurt er niets. */
  async open(hash: string): Promise<void> {

    const root = this.root();

    if (root === null) {
      return;
    }

    try {
      const url = await this.backend.ciCommitUrl(root, hash);

      if (url !== '') {
        await this.backend.openUrl(url);
      }
    } catch {
      // Stil, zoals de status zelf: een klik die niets opent is geen reden voor een foutbalk.
    }
  }

  private schedule(delay: number): void {

    clearTimeout(this.timer);
    this.timer = setTimeout(() => void this.ask(), delay);
  }

  private async ask(): Promise<void> {

    if (this.asking) {
      this.again = true;

      return;
    }

    const root = this.root();
    const hashes = this.visible;
    const generation = this.generation;

    if (root === null || hashes.length === 0) {
      return;
    }

    this.asking = true;

    try {
      const answer = await this.backend.ciStatuses(root, hashes);

      if (generation === this.generation) {
        this.merge(hashes, answer);
      }
    } catch {
      // Stil: zonder status toont de lijst niets, en een foutbalk zou alleen storen.
    } finally {
      if (generation === this.generation) {
        this.asking = false;
      }
    }

    if (generation !== this.generation) {
      return;
    }

    if (this.again) {
      this.again = false;
      this.schedule(0);
    } else if (this.visible.some((hash) => this.statusesState()[hash] === CIState.CIRunning)) {
      this.schedule(CI_POLL_INTERVAL);
    }
  }

  /** Zet het antwoord op de gevraagde commits; wie er niet in staat, heeft (nu) geen status. */
  private merge(hashes: string[], answer: CiStatuses): void {

    const current = this.statusesState();
    const changed = hashes.some((hash) => current[hash] !== answer[hash]);

    if (!changed) {
      return;
    }

    const next = { ...current };

    for (const hash of hashes) {
      const state = answer[hash];

      if (state === undefined || state === CIState.CINone) {
        delete next[hash];
      } else {
        next[hash] = state;
      }
    }

    this.statusesState.set(next);
  }

  private reset(): void {

    this.generation++;
    clearTimeout(this.timer);
    this.visible = [];
    this.asking = false;
    this.again = false;
    this.statusesState.set({});
  }
}
