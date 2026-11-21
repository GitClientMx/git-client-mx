import { DestroyRef, Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { Backend, LessonCandidate, LessonEvent, LessonList, RuleSuggestion } from '../wails/backend';
import { ActionState } from './action-state';
import { Latest } from './latest';
import { RepositoryStore } from './repository-store';

/**
 * De leerlus (`LessonService` in Go): wat de gebruiker afwees of corrigeerde aan het werk van een
 * agent, per repository, met de kandidaat-regels die daaruit komen. Het groeperen doet Go met vaste
 * patronen. Alleen `suggest` vraagt Claude, op verzoek, en geeft een diff terug; de app schrijft
 * nooit zelf naar CLAUDE.md.
 */
@Injectable({ providedIn: 'root' })
export class LessonStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  private readonly listState = signal<LessonList | null>(null);
  private readonly suggestionState = signal<RuleSuggestion | null>(null);
  private readonly action = new ActionState();
  private readonly request = new Latest();
  private readonly root = computed(() => this.repositories.repository()?.root ?? null);

  /** De gebeurtenissen, de nieuwste eerst. */
  readonly events = computed<LessonEvent[]>(() => this.listState()?.events ?? []);
  /** De groepen met dezelfde smell of hetzelfde bestand. */
  readonly candidates = computed<LessonCandidate[]>(() => this.listState()?.candidates ?? []);
  /** Of een groep genoeg gebeurtenissen heeft om Claude naar regels te vragen. */
  readonly canSuggest = computed(() => this.candidates().some((candidate) => candidate.enough));
  /** Het laatste voorstel van Claude; `null` zolang er geen is, of na `dismissSuggestion`. */
  readonly suggestion = this.suggestionState.asReadonly();
  /** Of Claude bezig is of een gebeurtenis wordt weggehaald. */
  readonly busy = this.action.busy;
  /** Waarom de laatste actie mislukte. */
  readonly error = this.action.error;

  constructor() {

    let lastRoot = untracked(this.root);

    effect(() => {
      const root = this.root();

      if (root !== lastRoot) {
        lastRoot = root;
        untracked(() => {
          this.request.invalidate();
          this.listState.set(null);
          this.suggestionState.set(null);
          this.action.clear();
          void this.load();
        });
      }
    });

    // Een afwijzing haalt de branch uit de rij en meldt dat; dan is er ook een gebeurtenis bij.
    const stop = this.backend.onMergeQueue(() => void this.load());

    inject(DestroyRef).onDestroy(stop);

    if (lastRoot !== null) {
      void this.load();
    }
  }

  /** Leest de gebeurtenissen opnieuw; een fout laat de oude lijst staan. */
  async load(): Promise<void> {

    const root = this.root();

    if (root === null) {
      return;
    }

    const isCurrent = this.request.next();

    try {
      const list = await this.backend.lessons(root);

      if (isCurrent()) {
        this.listState.set(list);
      }
    } catch {
      // De leerlus is bijzaak; zonder lijst toont de pagina hem gewoon niet.
    }
  }

  /** Haalt één gebeurtenis weg. */
  async remove(event: LessonEvent): Promise<boolean> {

    const root = this.root();

    if (root === null || this.action.busy()) {
      return false;
    }

    const result = await this.action.run(() => this.backend.removeLesson(root, event.id), { after: () => this.load() });

    return result.ok;
  }

  /** Vraagt Claude om regels voor CLAUDE.md; het voorstel komt in `suggestion`. */
  async suggest(): Promise<boolean> {

    const root = this.root();

    if (root === null || this.action.busy()) {
      return false;
    }

    const result = await this.action.run(() => this.backend.suggestRules(root));

    if (result.ok) {
      this.suggestionState.set(result.value);
    }

    return result.ok;
  }

  dismissSuggestion(): void {

    this.suggestionState.set(null);
  }

  dismissError(): void {

    this.action.clear();
  }
}
