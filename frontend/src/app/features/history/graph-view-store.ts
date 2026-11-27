import { Injectable, computed, inject } from '@angular/core';

import { BranchStore } from '../../core/state/branch-store';
import { HistoryStore } from '../../core/state/history-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { Backend, RefKind } from '../../core/wails/backend';

/** De volledige naam van een lokale of remote branch, zoals de backend hem verwacht; anders `null` (een tag of losse HEAD). */
export function branchRef(name: string, kind: RefKind): string | null {

  switch (kind) {
    case RefKind.RefBranch:
      return `refs/heads/${name}`;
    case RefKind.RefRemote:
      return `refs/remotes/${name}`;
    default:
      return null;
  }
}

/**
 * Welke branches de graph in Historie verbergt en welke hij links vastpint, per repository bewaard in de instellingen.
 * Verbergen betekent dat de branch geen startpunt van git log is: een commit die ook op een zichtbare branch zit, blijft
 * staan. De branch waar HEAD op staat is altijd zichtbaar.
 */
@Injectable({ providedIn: 'root' })
export class GraphViewStore {

  private readonly backend = inject(Backend);
  private readonly history = inject(HistoryStore);
  private readonly branches = inject(BranchStore);
  private readonly repositories = inject(RepositoryStore);

  private readonly root = computed(() => this.repositories.repository()?.root ?? null);

  /** De volledige namen van de verborgen branches; de bewaarde keuze laadt HistoryStore voor de eerste lading. */
  readonly hidden = computed(() => this.history.query().hiddenRefs);
  /** De volledige namen van de vastgepinde branches, de eerste het meest links. */
  readonly pinned = computed(() => this.history.query().pinnedRefs);

  /** Alle branches die nu bestaan, als volledige namen; leeg zolang de lijst niet geladen is. */
  private readonly existing = computed(() => [
    ...this.branches.local().map((branch) => `refs/heads/${branch.name}`),
    ...this.branches.remote().map((branch) => `refs/remotes/${branch.name}`),
  ]);

  /**
   * Hoeveel branches er verborgen zijn. Een verborgen branch die niet meer bestaat, telt niet mee, en de remote branch die een
   * verborgen lokale branch volgt telt niet apart: die gaat er samen mee weg.
   */
  readonly hiddenCount = computed(() => {
    const existing = this.existing();
    const hidden = existing.length === 0 ? this.hidden() : this.hidden().filter((ref) => existing.includes(ref));
    const followed = new Set(hidden.map((ref) => this.upstreamOf(ref)));

    return hidden.filter((ref) => !followed.has(ref)).length;
  });

  /** Of een branch verborgen is. */
  isHidden(ref: string): boolean {

    return this.hidden().includes(ref);
  }

  /** Of een branch links vastgepind is. */
  isPinned(ref: string): boolean {

    return this.pinned().includes(ref);
  }

  /**
   * Verbergt een branch; een vastgepinde branch is dan ook niet meer vast. Een lokale branch gaat samen met de remote branch die
   * hij volgt: blijft die staan, dan blijven de commits en het label in beeld.
   */
  hide(ref: string): void {

    const gone = [ref, this.upstreamOf(ref)].filter((name): name is string => name !== null);

    this.apply([...this.hidden().filter((hidden) => !gone.includes(hidden)), ...gone], this.pinned().filter((pinned) => pinned !== ref));
  }

  /** Verbergt elke andere branch; de huidige blijft zichtbaar. */
  showOnly(ref: string): void {

    const current = this.branches.local().find((branch) => branch.current);
    const keep = new Set([ref, this.upstreamOf(ref), current === undefined ? '' : `refs/heads/${current.name}`, this.upstreamOf(current === undefined ? '' : `refs/heads/${current.name}`)]);
    const hidden = this.existing().filter((other) => !keep.has(other));

    this.apply(hidden, this.pinned().filter((pinned) => !hidden.includes(pinned)));
  }

  /** Pint een branch links vast, of maakt hem weer los. */
  togglePin(ref: string): void {

    this.apply(
      this.hidden().filter((hidden) => hidden !== ref),
      this.isPinned(ref) ? this.pinned().filter((pinned) => pinned !== ref) : [...this.pinned(), ref],
    );
  }

  /** Toont alle branches weer; wat vastgepind is, blijft. */
  showAll(): void {

    this.apply([], this.pinned());
  }

  /** De volledige naam van de remote branch die een lokale branch volgt; `null` als er geen is of het geen lokale branch is. */
  private upstreamOf(ref: string): string | null {

    const name = ref.startsWith('refs/heads/') ? ref.slice('refs/heads/'.length) : null;
    const upstream = name === null ? undefined : this.branches.local().find((branch) => branch.name === name)?.upstream;

    return upstream ? `refs/remotes/${upstream}` : null;
  }

  private apply(hidden: string[], pinned: string[]): void {

    const root = this.root();

    this.history.setQuery({ hiddenRefs: hidden, pinnedRefs: pinned });

    if (root !== null) {
      // Een keuze die niet bleef staan, geldt alleen deze sessie.
      void this.backend.setGraphView(root, { hidden, pinned }).catch(() => undefined);
    }
  }
}
