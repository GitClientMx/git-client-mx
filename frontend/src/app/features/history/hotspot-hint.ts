import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';

import { HotspotStore } from '../../core/state/hotspot-store';
import { Hotspot, RiskLevel } from '../../core/wails/backend';
import { plural } from '../../shared/format';
import { Latest } from '../../core/state/latest';
import { riskExplanation, riskLabel } from './hotspot-sort';

/**
 * Een klein label bij een diff: staat het gekozen bestand hoog of middelhoog in de hotspots, dan zegt het
 * dat ("Hotspot: high"), en het telt de hotspots in de hele wijziging ("2 hotspots in this change"). Het
 * is een risk hint uit vaste regels (zie HotspotService), geen oordeel; de tooltip noemt de redenen.
 * Zonder hotspots, of als de telling niet lukt, blijft het onzichtbaar: de diff werkt er niet van af.
 */
@Component({
  selector: 'app-hotspot-hint',
  template: `
    @if (selected(); as file) {
      <span class="hint" [class.hint--high]="file.risk === risks.RiskHigh" [title]="explanation(file)">Hotspot: {{ label(file) }}</span>
    }
    @if (total() > 0) {
      <span class="hint hint--total" title="Files in this change that changed often, by many people or in many fixes (risk hint, fixed rules)">
        {{ totalText() }}
      </span>
    }
  `,
  styleUrl: './hotspot-hint.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class HotspotHint {

  private readonly store = inject(HotspotStore);
  private readonly request = new Latest();
  private readonly found = signal<Hotspot[]>([]);

  /** Alle bestanden van de wijziging. */
  readonly paths = input.required<readonly string[]>();
  /** Het bestand dat nu in de diff staat. */
  readonly path = input<string | null>(null);

  protected readonly risks = RiskLevel;
  protected readonly total = computed(() => this.found().length);
  protected readonly totalText = computed(() => `${plural(this.total(), 'hotspot')} in this change`);
  protected readonly selected = computed(() => this.found().find((file) => file.path === this.path()) ?? null);

  constructor() {

    effect(() => {
      const paths = this.paths();

      untracked(() => void this.load(paths));
    });
  }

  protected label(file: Hotspot): string {

    return riskLabel(file.risk).toLowerCase();
  }

  protected explanation(file: Hotspot): string {

    return riskExplanation(file);
  }

  private async load(paths: readonly string[]): Promise<void> {

    const isCurrent = this.request.next();
    const result = await this.store.forPaths([...paths]);

    if (isCurrent()) {
      this.found.set(result?.files ?? []);
    }
  }
}

