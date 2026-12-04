import { Injectable, signal } from '@angular/core';

/** Een bestand dat in de editor openstaat om te bewerken. */
export interface FileDraft {
  /** Wat er nu in de editor staat. */
  text: string;
  /** Wat er op schijf stond bij het openen of na het laatste opslaan, en de versie die daarbij hoort. */
  saved: string;
  version: string;
}

/**
 * De bestanden die in Browse files bewerkt worden, per repository en pad. Ze staan hier en niet in de pagina: wie wegklikt en
 * terugkomt, vindt zijn niet-opgeslagen tekst terug. Ze zijn weg als de app sluit.
 */
@Injectable({ providedIn: 'root' })
export class FileDrafts {

  private readonly drafts = signal<ReadonlyMap<string, FileDraft>>(new Map());

  get(root: string, path: string): FileDraft | null {

    return this.drafts().get(key(root, path)) ?? null;
  }

  set(root: string, path: string, draft: FileDraft): void {

    this.drafts.update((drafts) => new Map(drafts).set(key(root, path), draft));
  }

  remove(root: string, path: string): void {

    this.drafts.update((drafts) => {
      const kept = new Map(drafts);

      kept.delete(key(root, path));

      return kept;
    });
  }
}

function key(root: string, path: string): string {

  return `${root}\n${path}`;
}
