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

/** De korte naam van een volledige ref: `refs/heads/x` wordt `x`, `refs/remotes/origin/x` wordt `origin/x`. */
export function shortName(ref: string): string {

  return ref.replace(/^refs\/(heads|remotes)\//, '');
}

/**
 * Welke branches de graph in Historie verbergt en welke hij links vastpint, per repository bewaard in de instellingen.
 * Verbergen betekent dat de branch geen startpunt van git log is: een commit die ook op een zichtbare branch zit, blijft
 * staan. De branch waar HEAD op staat is altijd zichtbaar.
 *
 * Show only this verbergt niet elke andere branch een voor een: dat zijn er in een grote repository meer dan de backend aanneemt.
 * Het bewaart de paar branches die zichtbaar blijven (`only`); alle andere zijn dan verborgen.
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
  /** De branches die als enige zichtbaar zijn (Show only this); leeg: alle branches, behalve de verborgen. */
  readonly only = computed(() => this.history.query().onlyRefs);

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
    const only = this.only();
    const hidden = only.length > 0
      ? existing.filter((ref) => !only.includes(ref))
      : this.hidden().filter((ref) => existing.length === 0 || existing.includes(ref));
    const followed = new Set(hidden.flatMap((ref) => this.upstreamOf(ref) ?? []));

    return hidden.filter((ref) => !followed.has(ref)).length;
  });

  /** De namen van de branches die na Show only this zichtbaar zijn, zonder de remote branch van een lokale die er al bij staat. */
  readonly onlyNames = computed(() => {
    const only = this.only();
    const followed = new Set(only.flatMap((ref) => this.upstreamOf(ref) ?? []));

    return only.filter((ref) => !followed.has(ref)).map(shortName);
  });

  /** De namen van de vastgepinde branches, de eerste het meest links. */
  readonly pinnedNames = computed(() => this.pinned().map(shortName));

  /** Of een branch links vastgepind is. */
  isPinned(ref: string): boolean {

    return this.pinned().includes(ref);
  }

  /**
   * Verbergt een branch; een vastgepinde branch is dan ook niet meer vast. Een lokale branch gaat samen met de remote branch die
   * hij volgt: blijft die staan, dan blijven de commits en het label in beeld. Na Show only this haalt het hem uit de zichtbare.
   */
  hide(ref: string): void {

    const gone = this.withUpstream([ref]);
    const only = this.only();

    const hidden = only.length > 0 ? this.hidden() : [...this.hidden().filter((other) => !gone.includes(other)), ...gone];

    this.apply(hidden, this.pinned().filter((pinned) => pinned !== ref), only.filter((shown) => !gone.includes(shown)));
  }

  /** Toont alleen deze branch, met de remote branch die hij volgt, en de huidige branch; alle andere zijn verborgen. */
  showOnly(ref: string): void {

    const current = this.branches.local().find((branch) => branch.current);
    const only = this.withUpstream([ref, ...(current === undefined ? [] : [`refs/heads/${current.name}`])]);

    this.apply([], this.pinned().filter((pinned) => only.includes(pinned)), only);
  }

  /** Pint een branch links vast, of maakt hem weer los. */
  togglePin(ref: string): void {

    this.apply(
      this.hidden().filter((hidden) => hidden !== ref),
      this.isPinned(ref) ? this.pinned().filter((pinned) => pinned !== ref) : [...this.pinned(), ref],
      this.only(),
    );
  }

  /** Toont alle branches weer; wat vastgepind is, blijft. */
  showAll(): void {

    this.apply([], this.pinned(), []);
  }

  /** Maakt alle branches los; wat verborgen is of alleen getoond wordt, blijft. */
  unpinAll(): void {

    this.apply(this.hidden(), [], this.only());
  }

  /** De refs met, per lokale branch, de remote branch die hij volgt; zonder dubbelen. */
  private withUpstream(refs: string[]): string[] {

    return [
      ...new Set(
        refs.flatMap((ref) => {
          const upstream = this.upstreamOf(ref);

          return upstream === null ? [ref] : [ref, upstream];
        }),
      ),
    ];
  }

  /** De volledige naam van de remote branch die een lokale branch volgt; `null` als er geen is of het geen lokale branch is. */
  private upstreamOf(ref: string): string | null {

    const name = ref.startsWith('refs/heads/') ? ref.slice('refs/heads/'.length) : null;
    const upstream = name === null ? undefined : this.branches.local().find((branch) => branch.name === name)?.upstream;

    return upstream ? `refs/remotes/${upstream}` : null;
  }

  private apply(hidden: string[], pinned: string[], only: string[]): void {

    const root = this.root();

    this.history.setQuery({ hiddenRefs: hidden, pinnedRefs: pinned, onlyRefs: only });

    if (root !== null) {
      // Een keuze die niet bleef staan, geldt alleen deze sessie.
      void this.backend.setGraphView(root, { hidden, pinned, only }).catch(() => undefined);
    }
  }
}
