import { DestroyRef, Injectable, computed, inject } from '@angular/core';

import { Backend, PromptCounts, PromptLabel, PromptLibrary, PromptRecord, PromptSuggestion } from '../wails/backend';
import { ActionState } from './action-state';
import { RepositoryStore } from './repository-store';
import { onRepositoryChange } from './on-repository-change';
import { Resource } from './resource';

/** De bibliotheek voordat er iets geladen is. */
const EMPTY: PromptCounts = { open: 0, clean: 0, repaired: 0, rejected: 0, outside: 0 };

/**
 * De promptbibliotheek (`PromptService` in Go): per repository de opdracht van elke agent-branch met
 * het model en de uitkomst. Het bewaren en tellen doet Go; hier staat alleen wat de pagina toont.
 * Een merge of afwijzing meldt de wachtrij, en dan lezen we opnieuw.
 */
@Injectable({ providedIn: 'root' })
export class PromptStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  private readonly library = new Resource<PromptLibrary | null>(null);
  private readonly action = new ActionState();
  private readonly root = computed(() => this.repositories.repository()?.root ?? null);

  /** De opdrachten, de nieuwste eerst. */
  readonly records = computed<PromptRecord[]>(() => this.library.value()?.records ?? []);
  /** De aantallen per uitkomst. */
  readonly counts = computed<PromptCounts>(() => this.library.value()?.counts ?? EMPTY);
  /** Hoeveel opdrachten een uitkomst hebben (gemerged of afgewezen). */
  readonly finished = computed(() => this.library.value()?.finished ?? 0);
  /** Vanaf hoeveel afgeronde opdrachten de aantallen iets zeggen. */
  readonly minSample = computed(() => this.library.value()?.minSample ?? 0);
  /** Of er genoeg afgeronde opdrachten zijn; zo niet, dan zegt de lijst "too little data". */
  readonly enough = computed(() => this.library.value()?.enough ?? false);
  /** Het overzicht per soort taak (label), de meest gebruikte eerst. */
  readonly labels = computed<PromptLabel[]>(() => this.library.value()?.labels ?? []);
  /** Per label de suggestie voor New agent; alleen labels met genoeg gegevens staan erin. */
  readonly suggestions = computed<PromptSuggestion[]>(() => this.library.value()?.suggestions ?? []);
  readonly busy = this.action.busy;
  readonly error = this.action.error;

  constructor() {

    onRepositoryChange(this.root, () => {
      this.library.reset();
      this.action.reset();
      void this.load();
    }, { whenOpen: () => void this.load() });

    const stop = this.backend.onMergeQueue(() => void this.load());

    inject(DestroyRef).onDestroy(stop);
  }

  /** Leest de bibliotheek opnieuw; een fout laat de oude lijst staan. */
  async load(): Promise<void> {

    const root = this.root();

    if (root === null) {
      return;
    }

    // De bibliotheek is bijzaak: een fout wordt niet getoond.
    await this.library.load(() => this.backend.promptLibrary(root));
  }

  /** Geeft een opdracht een ander label; leeg haalt het weg. */
  async setLabel(record: PromptRecord, label: string): Promise<boolean> {

    const root = this.root();

    if (root === null || this.action.busy()) {
      return false;
    }

    const result = await this.action.run(() => this.backend.setPromptLabel(root, record.id, label), { after: () => this.load() });

    return result.ok;
  }

  /** Stelt de drempel in (1 tot 100); 0 zet hem terug op de standaard. */
  async setMinSample(n: number): Promise<boolean> {

    const root = this.root();

    if (root === null || this.action.busy()) {
      return false;
    }

    const result = await this.action.run(() => this.backend.setPromptMinSample(root, n), { after: () => this.load() });

    return result.ok;
  }

  /** Zet een branch die niet via de app ontstond in de bibliotheek, met een label (mag leeg zijn). */
  async addBranch(branch: string, label: string): Promise<boolean> {

    const root = this.root();

    if (root === null || this.action.busy()) {
      return false;
    }

    const result = await this.action.run(() => this.backend.addPromptBranch(root, branch, label), { after: () => this.load() });

    return result.ok;
  }

  /** Haalt één opdracht uit de bibliotheek. */
  async remove(record: PromptRecord): Promise<boolean> {

    const root = this.root();

    if (root === null || this.action.busy()) {
      return false;
    }

    const result = await this.action.run(() => this.backend.removePrompt(root, record.id), { after: () => this.load() });

    return result.ok;
  }

  dismissError(): void {

    this.action.clear();
  }
}
