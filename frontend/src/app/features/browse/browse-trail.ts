import { computed, signal } from '@angular/core';

/** Een plek in de commit: een map, of een bestand (dan is `path` gevuld). */
export interface Place {
  dir: string;
  path: string;
}

/**
 * Waar Terug en Vooruit in Browse heen gaan: de plekken die je bezocht in een commit, en waar je nu bent. Elke nieuwe plek komt
 * achter de huidige (wat erna kwam vervalt, zoals in een browser); een andere sleutel (repository en commit) begint opnieuw.
 */
export class BrowseTrail {

  private readonly trail = signal<{ places: Place[]; index: number }>({ places: [], index: -1 });
  /** Van welke repository en commit het spoor is. */
  private key = '';

  readonly canGoBack = computed(() => this.trail().index > 0);
  readonly canGoForward = computed(() => this.trail().index < this.trail().places.length - 1);

  /** Zet een plek in het spoor, tenzij het spoor er al staat (na Terug of Vooruit). */
  visit(place: Place, key: string): void {

    if (key !== this.key) {
      this.key = key;
      this.trail.set({ places: [place], index: 0 });

      return;
    }

    this.trail.update(({ places, index }) => {
      const here = places[index];

      if (here !== undefined && here.dir === place.dir && here.path === place.path) {
        return { places, index };
      }

      const kept = places.slice(0, index + 1);

      return { places: [...kept, place], index: kept.length };
    });
  }

  /** Stapt `delta` plekken in het spoor en geeft de plek waar het dan staat; null als het spoor daar niet komt. */
  step(delta: number): Place | null {

    const { places, index } = this.trail();
    const target = places[index + delta];

    if (target === undefined) {
      return null;
    }

    this.trail.set({ places, index: index + delta });

    return target;
  }
}
