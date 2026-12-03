import { CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { PromptStore } from '../../core/state/prompt-store';
import { PromptRecord } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { plural } from '../../shared/format';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { Icon } from '../../shared/ui/icon';
import {
  labelLine,
  labelOptions,
  librarySentence,
  modelLine,
  normalizeLabel,
  outcomeFilterName,
  outcomeOf,
  outcomeText,
  outcomeTitle,
  PromptOutcome,
  promptParts,
} from './prompt-library-text';
import { ChangedText } from '../../shared/ui/field-events';
import { AgentLaunchActions } from './agent-launch-actions';

/** Zoveel opdrachten toont de lijst; de rest op verzoek. */
const SHOWN = 8;

/** De filters, in de volgorde van de knoppen. */
const FILTERS: readonly (PromptOutcome | 'all')[] = ['all', 'clean', 'repaired', 'outside', 'rejected', 'open'];

/**
 * De promptbibliotheek (docs/ONTWIKKELEN.md, 63 en 64; canvas D32): de opdrachten van de agents van deze repository,
 * met hoe het ervan afliep, het aantal herstelrondes en het model. Bovenaan één zin en in drie stappen hoe het werkt
 * (bewaren, een soort geven, zien wat werkt); links de opdrachten als kaarten, rechts per soort hoe vaak hij schoon
 * landde of hoe ver hij nog van de drempel is. Alleen tellen en tonen: er staat nergens welke opdracht "de beste" is.
 * Een opdracht is met één klik het begin van een nieuwe agent; `{plaats}`-velden blijven staan, gemarkeerd, om in te vullen.
 */
@Component({
  selector: 'app-prompt-library',
  imports: [CdkMenu, CdkMenuItem, CdkMenuTrigger, DatePipe, ErrorBanner, Icon, ChangedText],
  templateUrl: './prompt-library.html',
  styleUrl: './prompt-library.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PromptLibrary {

  protected readonly prompts = inject(PromptStore);
  private readonly agentLaunch = inject(AgentLaunchActions);

  protected readonly describe = describeError;
  protected readonly plural = plural;
  protected readonly filterName = outcomeFilterName;
  protected readonly outcomeText = outcomeText;
  protected readonly outcomeTitle = outcomeTitle;
  protected readonly parts = promptParts;
  protected readonly labelLine = labelLine;
  protected readonly modelLine = modelLine;
  protected readonly sentence = computed(() => librarySentence(this.prompts.records().length, this.prompts.counts(), this.prompts.labels()));
  /** Hoeveel opdrachten nog geen soort hebben. */
  protected readonly unlabelled = computed(() => this.prompts.records().filter((record) => record.label === '').length);
  /** Het formulier voor een branch van buiten de app staat open. */
  protected readonly adding = signal(false);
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

  /** De stipjes van een soort tot de drempel: gevuld wat al afliep. */
  protected dots(finished: number): boolean[] {

    return Array.from({ length: this.prompts.minSample() }, (_, index) => index < finished);
  }

  /** Bewaart de drempel die de gebruiker typte; leeg of 0 zet hem terug op de standaard. */
  protected changeMinSample(value: string): void {

    const n = Number.parseInt(value, 10);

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
      this.adding.set(false);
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

    void this.agentLaunch.newAgent(null, { name: '', task: record.task, label: record.label });
  }

  /** Bewaart het label dat de gebruiker in het veld van de opdracht typte of koos, als het veranderde. */
  protected changeLabel(record: PromptRecord, value: string): void {

    const label = normalizeLabel(value);

    if (label !== record.label) {
      void this.prompts.setLabel(record, label);
    }
  }
}
