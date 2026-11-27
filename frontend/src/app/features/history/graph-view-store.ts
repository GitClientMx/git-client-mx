import { Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { BranchStore } from '../../core/state/branch-store';
import { HistoryStore } from '../../core/state/history-store';
import { Latest } from '../../core/state/latest';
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

  private readonly hiddenState = signal<string[]>([]);
  private readonly pinnedState = signal<string[]>([]);
  private readonly request = new Latest();

  private readonly root = computed(() => this.repositories.repository()?.root ?? null);

  /** De volledige namen van de verborgen branches. */
  readonly hidden = this.hiddenState.asReadonly();
  /** De volledige namen van de vastgepinde branches, de eerste het meest links. */
  readonly pinned = this.pinnedState.asReadonly();

  /** Alle branches die nu bestaan, als volledige namen; leeg zolang de lijst niet geladen is. */
  private readonly existing = computed(() => [
    ...this.branches.local().map((branch) => `refs/heads/${branch.name}`),
    ...this.branches.remote().map((branch) => `refs/remotes/${branch.name}`),
  ]);

  /** Hoeveel branches er verborgen zijn; een verborgen branch die niet meer bestaat, telt niet mee. */
  readonly hiddenCount = computed(() => {
    const existing = this.existing();

    return existing.length === 0 ? this.hiddenState().length : this.hiddenState().filter((ref) => existing.includes(ref)).length;
  });

  constructor() {

    effect(() => {
      const root = this.root();

      untracked(() => void this.load(root));
    });
  }

  /** Of een branch verborgen is. */
  isHidden(ref: string): boolean {

    return this.hiddenState().includes(ref);
  }

  /** Of een branch links vastgepind is. */
  isPinned(ref: string): boolean {

    return this.pinnedState().includes(ref);
  }

  /** Verbergt een branch; een vastgepinde branch is dan ook niet meer vast. */
  hide(ref: string): void {

    this.apply([...this.hiddenState().filter((hidden) => hidden !== ref), ref], this.pinnedState().filter((pinned) => pinned !== ref));
  }

  /** Verbergt elke andere branch; de huidige blijft zichtbaar. */
  showOnly(ref: string): void {

    const current = this.branches.local().find((branch) => branch.current);
    const keep = new Set([ref, current === undefined ? '' : `refs/heads/${current.name}`]);
    const hidden = this.existing().filter((other) => !keep.has(other));

    this.apply(hidden, this.pinnedState().filter((pinned) => !hidden.includes(pinned)));
  }

  /** Pint een branch links vast, of maakt hem weer los. */
  togglePin(ref: string): void {

    this.apply(
      this.hiddenState().filter((hidden) => hidden !== ref),
      this.isPinned(ref) ? this.pinnedState().filter((pinned) => pinned !== ref) : [...this.pinnedState(), ref],
    );
  }

  /** Toont alle branches weer; wat vastgepind is, blijft. */
  showAll(): void {

    this.apply([], this.pinnedState());
  }

  private apply(hidden: string[], pinned: string[]): void {

    const root = this.root();

    // Een keuze gaat voor een bewaarde keuze die nog onderweg is.
    this.request.next();
    this.hiddenState.set(hidden);
    this.pinnedState.set(pinned);
    this.history.setQuery({ hiddenRefs: hidden, pinnedRefs: pinned });

    if (root !== null) {
      // Een keuze die niet bleef staan, geldt alleen deze sessie.
      void this.backend.setGraphView(root, { hidden, pinned }).catch(() => undefined);
    }
  }

  private async load(root: string | null): Promise<void> {

    const isCurrent = this.request.next();

    this.hiddenState.set([]);
    this.pinnedState.set([]);

    if (root === null) {
      return;
    }

    try {
      const view = await this.backend.graphView(root);

      if (isCurrent()) {
        this.hiddenState.set(view.hidden);
        this.pinnedState.set(view.pinned);
        this.history.setQuery({ hiddenRefs: view.hidden, pinnedRefs: view.pinned });
      }
    } catch {
      // Zonder bewaarde keuze toont de graph alles.
    }
  }
}
