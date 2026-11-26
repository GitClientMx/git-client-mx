import { DestroyRef, Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { Backend, PromptCounts, PromptLabel, PromptLibrary, PromptRecord, PromptSuggestion } from '../wails/backend';
import { ActionState } from './action-state';
import { Latest } from './latest';
import { RepositoryStore } from './repository-store';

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

  private readonly state = signal<PromptLibrary | null>(null);
  private readonly action = new ActionState();
  private readonly request = new Latest();
  private readonly root = computed(() => this.repositories.repository()?.root ?? null);

  /** De opdrachten, de nieuwste eerst. */
  readonly records = computed<PromptRecord[]>(() => this.state()?.records ?? []);
  /** De aantallen per uitkomst. */
  readonly counts = computed<PromptCounts>(() => this.state()?.counts ?? EMPTY);
  /** Hoeveel opdrachten een uitkomst hebben (gemerged of afgewezen). */
  readonly finished = computed(() => this.state()?.finished ?? 0);
  /** Vanaf hoeveel afgeronde opdrachten de aantallen iets zeggen. */
  readonly minSample = computed(() => this.state()?.minSample ?? 0);
  /** Of er genoeg afgeronde opdrachten zijn; zo niet, dan zegt de lijst "too little data". */
  readonly enough = computed(() => this.state()?.enough ?? false);
  /** Het overzicht per soort taak (label), de meest gebruikte eerst. */
  readonly labels = computed<PromptLabel[]>(() => this.state()?.labels ?? []);
  /** Per label de suggestie voor New agent; alleen labels met genoeg gegevens staan erin. */
  readonly suggestions = computed<PromptSuggestion[]>(() => this.state()?.suggestions ?? []);
  readonly busy = this.action.busy;
  readonly error = this.action.error;

  constructor() {

    let lastRoot = untracked(this.root);

    effect(() => {
      const root = this.root();

      if (root !== lastRoot) {
        lastRoot = root;
        untracked(() => {
          this.request.invalidate();
          this.state.set(null);
          this.action.clear();
          void this.load();
        });
      }
    });

    const stop = this.backend.onMergeQueue(() => void this.load());

    inject(DestroyRef).onDestroy(stop);

    if (lastRoot !== null) {
      void this.load();
    }
  }

  /** Leest de bibliotheek opnieuw; een fout laat de oude lijst staan. */
  async load(): Promise<void> {

    const root = this.root();

    if (root === null) {
      return;
    }

    const isCurrent = this.request.next();

    try {
      const library = await this.backend.promptLibrary(root);

      if (isCurrent()) {
        this.state.set(library);
      }
    } catch {
      // De bibliotheek is bijzaak; zonder lijst toont de pagina hem gewoon niet.
    }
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
