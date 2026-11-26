import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { PromptStore } from '../../core/state/prompt-store';
import { PromptRecord } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { inputValue, plural } from '../../shared/format';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { Icon } from '../../shared/ui/icon';
import {
  labelOptions,
  labelSummary,
  modelSummary,
  normalizeLabel,
  outcomeFilterName,
  outcomeOf,
  outcomeText,
  PromptOutcome,
  promptParts,
} from './prompt-library-text';
import { WorktreeActions } from './worktree-actions';

/** Zoveel opdrachten toont de lijst; de rest op verzoek. */
const SHOWN = 8;

/** De filters, in de volgorde van de knoppen. */
const FILTERS: readonly (PromptOutcome | 'all')[] = ['all', 'clean', 'repaired', 'outside', 'rejected', 'open'];

/**
 * De promptbibliotheek (docs/nice/leerlus.md, 63 en 64): de opdrachten van de agents van deze repository,
 * met hoe het ervan afliep, het aantal herstelrondes en het model. Alleen tellen en tonen: er staat
 * nergens welke opdracht "de beste" is, en onder een kleine drempel zegt de lijst dat er te weinig
 * gegevens zijn. Een opdracht is met één klik het begin van een nieuwe agent; `{plaats}`-velden blijven
 * staan, gemarkeerd, om in te vullen.
 */
@Component({
  selector: 'app-prompt-library',
  imports: [DatePipe, ErrorBanner, Icon],
  templateUrl: './prompt-library.html',
  styleUrl: './prompt-library.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PromptLibrary {

  protected readonly prompts = inject(PromptStore);
  private readonly actions = inject(WorktreeActions);

  protected readonly describe = describeError;
  protected readonly plural = plural;
  protected readonly filterName = outcomeFilterName;
  protected readonly outcomeText = outcomeText;
  protected readonly parts = promptParts;
  protected readonly labelSummary = labelSummary;
  protected readonly modelSummary = modelSummary;
  protected readonly options = computed(() => labelOptions(this.prompts.labels()));
  protected readonly filters = FILTERS;
  protected readonly filter = signal<PromptOutcome | 'all'>('all');
  protected readonly all = signal(false);

  /** De opdrachten die het filter laat zien. */
  private readonly matching = computed(() => {
    const filter = this.filter();

    return this.prompts.records().filter((record) => filter === 'all' || outcomeOf(record) === filter);
  });
  protected readonly shown = computed(() => (this.all() ? this.matching() : this.matching().slice(0, SHOWN)));
  protected readonly hidden = computed(() => this.matching().length - this.shown().length);

  /** De stapjes tot er genoeg is om te vergelijken: gevuld wat al afliep. */
  protected readonly progress = computed(() =>
    Array.from({ length: this.prompts.minSample() }, (_, i) => i < this.prompts.finished()),
  );

  /** Bewaart de drempel die de gebruiker typte; leeg of 0 zet hem terug op de standaard. */
  protected changeMinSample(event: Event): void {

    const n = Number.parseInt(inputValue(event), 10);

    void this.prompts.setMinSample(Number.isFinite(n) ? n : 0);
  }

  /** Zet de branch uit het veld in de bibliotheek, met het label; de velden worden daarna leeg. */
  protected async addBranch(branch: HTMLInputElement, label: HTMLInputElement): Promise<void> {

    if (branch.value.trim() === '') {
      return;
    }

    if (await this.prompts.addBranch(branch.value.trim(), normalizeLabel(label.value))) {
      branch.value = '';
      label.value = '';
    }
  }

  /** Het aantal bij een filter. */
  protected count(filter: PromptOutcome | 'all'): number {

    const counts = this.prompts.counts();

    return filter === 'all' ? this.prompts.records().length : counts[filter];
  }

  protected setFilter(filter: PromptOutcome | 'all'): void {

    this.filter.set(filter);
    this.all.set(false);
  }

  protected outcomeClass(record: PromptRecord): string {

    return `prompt-library__outcome--${outcomeOf(record)}`;
  }

  /** Opent New agent met de opdracht (en het label) al ingevuld; de naam kiest de gebruiker. */
  protected useAsTemplate(record: PromptRecord): void {

    void this.actions.newAgent(null, { name: '', task: record.task, label: record.label });
  }

  /** Bewaart het label dat de gebruiker in het veld van de opdracht typte of koos, als het veranderde. */
  protected changeLabel(record: PromptRecord, event: Event): void {

    const label = normalizeLabel(inputValue(event));

    if (label !== record.label) {
      void this.prompts.setLabel(record, label);
    }
  }
}
