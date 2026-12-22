import { DestroyRef, Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { Poller } from './poller';
import { healthSections } from '../../features/health/health-report';
import { AutoHealth, Backend, Operation } from '../wails/backend';
import { RepositoryStore } from './repository-store';

/** Zo lang na het openen van een repository komt de controle; wie meteen wisselt of sluit, kost hij niets. */
export const HEALTH_DELAY_MS = 4_000;

/** Wat de controle bij het openen vond: de titels van de controles die om aandacht vragen. */
export interface HealthFinding {
  root: string;
  titles: string[];
}

/**
 * De gezondheidscontrole bij het openen van een repository, op de achtergrond. Hij loopt hooguit één
 * keer per repository per sessie (niet bij elke focus of tab-wissel), met een kleine vertraging, en
 * wordt afgebroken als de gebruiker wisselt of sluit. Een grote repository slaat de backend over.
 * Alleen een waarschuwing wordt een melding; is alles goed, of mislukt de controle, dan blijft het
 * stil: wie wil, opent Repository health zelf.
 */
@Injectable({ providedIn: 'root' })
export class HealthStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  private readonly findings = signal<HealthFinding[]>([]);
  /** De repositories die in deze sessie gecontroleerd zijn (of waar de controle mislukte). */
  private readonly checked = new Set<string>();
  private readonly timer = new Poller();
  private running: Operation<AutoHealth> | null = null;

  /** Wat er bij de actieve repository gevonden is, en nog niet weggeklikt; `null` als er niets is. */
  readonly finding = computed(() => {
    const root = this.repositories.root();

    return this.findings().find((finding) => finding.root === root) ?? null;
  });

  constructor() {

    // Alleen een andere repository breekt af; een commit tijdens de controle laat hem doorlopen.
    effect(() => {
      const root = this.repositories.root();

      untracked(() => this.schedule(root));
    });

    inject(DestroyRef).onDestroy(() => this.stop());
  }

  /** Haalt de melding voor `root` weg, bijvoorbeeld na Review of Dismiss. */
  dismiss(root: string): void {

    this.findings.update((list) => list.filter((finding) => finding.root !== root));
  }

  private schedule(root: string | null): void {

    this.stop();

    if (root === null || this.checked.has(root)) {
      return;
    }

    this.timer.once(HEALTH_DELAY_MS, () => this.run(root));
  }

  private async run(root: string): Promise<void> {

    const operation = this.backend.autoCheckHealth(root);

    this.running = operation;

    try {
      const auto = await operation.result;

      this.checked.add(root);

      if (auto.skipped) {
        return;
      }

      const titles = healthSections(auto.report)
        .filter((section) => section.tone === 'warning')
        .map((section) => section.title);

      if (titles.length > 0) {
        this.findings.update((list) => [...list.filter((finding) => finding.root !== root), { root, titles }]);
      }
    } catch {
      // Afgebroken (gewisseld of gesloten) telt niet: de volgende keer opnieuw. Elke andere fout blijft
      // stil, en de controle komt niet steeds terug.
      if (this.running === operation) {
        this.checked.add(root);
      }
    } finally {
      if (this.running === operation) {
        this.running = null;
      }
    }
  }

  private stop(): void {

    this.timer.stop();

    const running = this.running;

    this.running = null;
    running?.cancel();
  }
}
