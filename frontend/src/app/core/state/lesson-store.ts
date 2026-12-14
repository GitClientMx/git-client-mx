import { DestroyRef, Injectable, computed, inject, signal } from '@angular/core';

import { Backend, ChangeKind, LessonCandidate, LessonEvent, LessonList, RuleEffect, RuleSuggestion } from '../wails/backend';
import { plural } from '../../shared/format';
import { ActionState } from './action-state';
import { ChangesStore } from './changes-store';
import { SentGate, sendGated } from './prompt-gate';
import { RepositoryStore } from './repository-store';
import { ToastStore } from './toast-store';
import { onRepositoryChange } from './on-repository-change';
import { Resource } from './resource';

/** Het bericht van de commit die de regels in CLAUDE.md zet. */
export const RULES_COMMIT_MESSAGE = 'Add rules from rejected agent work to CLAUDE.md';

/** Wat er nu gestaged is naast het bestand van de regels, en op welke branch een commit zou komen. */
export interface RulesTarget {
  /** De andere gestagede bestanden: die zouden mee in dezelfde commit gaan. */
  others: string[];
  branch: string;
}

/**
 * De leerlus (`LessonService` in Go): wat de gebruiker afwees of corrigeerde aan het werk van een
 * agent, per repository, met de kandidaat-regels die daaruit komen. Het groeperen doet Go met vaste
 * patronen. Alleen `suggest` vraagt Claude, op verzoek, en geeft een diff terug. Pas als de gebruiker
 * erom vraagt, zet `applySuggestion` die diff in CLAUDE.md (met een snapshot vooraf, zoals elke patch)
 * en commit hem desgewenst, alleen dat bestand.
 */
@Injectable({ providedIn: 'root' })
export class LessonStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly changes = inject(ChangesStore);
  private readonly toasts = inject(ToastStore);

  private readonly list = new Resource<LessonList | null>(null);
  private readonly suggestionState = signal<RuleSuggestion | null>(null);
  private readonly action = ActionState.toasting(this.toasts);
  private readonly root = computed(() => this.repositories.repository()?.root ?? null);

  /** De gebeurtenissen, de nieuwste eerst. */
  readonly events = computed<LessonEvent[]>(() => this.list.value()?.events ?? []);
  /** De groepen met dezelfde smell of hetzelfde bestand. */
  readonly candidates = computed<LessonCandidate[]>(() => this.list.value()?.candidates ?? []);
  /** De regels die uit de leerlus in CLAUDE.md kwamen, met wat daarna terugkwam; de nieuwste eerst. */
  readonly rules = computed<RuleEffect[]>(() => this.list.value()?.rules ?? []);
  /** Of een groep genoeg gebeurtenissen heeft om Claude naar regels te vragen. */
  readonly canSuggest = computed(() => this.candidates().some((candidate) => candidate.enough));
  /** Het laatste voorstel van Claude; `null` zolang er geen is, of na `dismissSuggestion`. */
  readonly suggestion = this.suggestionState.asReadonly();
  /** Of Claude bezig is of een gebeurtenis wordt weggehaald. */
  readonly busy = this.action.busy;

  constructor() {

    onRepositoryChange(this.root, () => {
      this.list.reset();
      this.suggestionState.set(null);
      this.action.reset();
      void this.load();
    }, { whenOpen: () => void this.load() });

    // Een afwijzing haalt de branch uit de rij en meldt dat; dan is er ook een gebeurtenis bij.
    const stop = this.backend.onMergeQueue(() => void this.load());

    inject(DestroyRef).onDestroy(stop);
  }

  /** Leest de gebeurtenissen opnieuw; een fout laat de oude lijst staan. */
  async load(): Promise<void> {

    const root = this.root();

    if (root === null) {
      return;
    }

    // De leerlus is bijzaak: een fout wordt niet getoond.
    await this.list.load(() => this.backend.lessons(root));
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
  async suggest(gate?: SentGate): Promise<boolean> {

    const root = this.root();

    if (root === null || this.action.busy()) {
      return false;
    }

    // Vraagt de repository om bevestiging vooraf (nice 72), dan toont `gate` eerst wat er naar Claude gaat.
    const result = await this.action.run(() => sendGated(this.backend, root, gate, {
      preview: () => this.backend.previewRules(root),
      send: (id, excluded) => this.backend.sendRules(root, id, excluded),
      direct: () => this.backend.suggestRules(root),
    }));

    if (result.ok && result.value !== null) {
      this.suggestionState.set(result.value);
    }

    return result.ok && result.value !== null;
  }

  dismissSuggestion(): void {

    this.suggestionState.set(null);
  }

  /** Wat er naast het bestand van het voorstel gestaged is, en de branch: een commit van alleen dat bestand kan pas als er niets anders klaarstaat. */
  async rulesTarget(): Promise<RulesTarget | null> {

    const root = this.root();
    const suggestion = this.suggestionState();

    if (root === null || suggestion === null) {
      return null;
    }

    const status = await this.backend.status(root);
    const others = status.files.filter((file) => file.staged !== ChangeKind.ChangeNone && file.path !== suggestion.file).map((file) => file.path);

    return { others, branch: status.head.branch };
  }

  /**
   * Zet de regels van het voorstel in CLAUDE.md: de diff gaat erop als patch, met een snapshot vooraf en een regel in Undo. Faalt
   * hij (het bestand veranderde sinds het voorstel), dan zegt een toast dat. Met `commit` staget hij daarna alleen dat bestand en
   * commit het; de aanroeper zorgt dat er verder niets gestaged is (`rulesTarget`).
   */
  async applySuggestion(commit: boolean): Promise<boolean> {

    const root = this.root();
    const suggestion = this.suggestionState();

    if (root === null || suggestion === null || suggestion.diff === '' || this.action.busy()) {
      return false;
    }

    const rules = plural(suggestion.rules.length, 'rule');
    const result = await this.action.run(async () => {
      await this.backend.applyPatch(root, { text: suggestion.diff, file: '' }, { threeWay: false, commit: false });

      if (commit) {
        await this.backend.stage(root, [suggestion.file]);
        await this.backend.commit(root, RULES_COMMIT_MESSAGE, false);
      }
    }, { after: () => this.changes.refresh() });

    if (result.ok) {
      this.suggestionState.set(null);
      // Pas na het toevoegen: alleen een regel die echt in CLAUDE.md staat, wordt gemeten. Een fout hier laat de regels staan en meldt zich als toast.
      await this.action.run(
        () => this.backend.adoptRules(root, suggestion.rules.map(({ rule, sources }) => ({ rule, sources }))),
        { after: () => this.load() },
      );
      this.toasts.success(commit ? `Added ${rules} to ${suggestion.file} and committed it.` : `Added ${rules} to ${suggestion.file}. Review and commit it in Changes.`);
    }

    return result.ok;
  }

}
