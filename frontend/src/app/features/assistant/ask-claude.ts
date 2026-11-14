import { ChangeDetectionStrategy, Component, computed, inject, input } from '@angular/core';

import { AssistantStore } from '../../core/state/assistant-store';
import { AppError } from '../../core/wails/app-error';
import { Trouble } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { Icon } from '../../shared/ui/icon';

const QUESTION = 'Ik liep hier tegenaan. Zoek uit wat er aan de hand is en stel voor hoe we het oplossen.';

/**
 * De knop bij een fout of een vastgelopen bewerking die het paneel van Claude opent, met een
 * nieuw gesprek dat de fout al kent.
 */
@Component({
  selector: 'app-ask-claude',
  imports: [Icon],
  template: `
    <button type="button" class="button button--small ask-claude" [title]="title()" (click)="ask()">
      <app-icon name="sparkles" [size]="14" />
      {{ label() }}
    </button>
  `,
  styles: `
    :host {
      display: inline-flex;
    }

    .ask-claude {
      display: inline-flex;
      align-items: center;
      gap: var(--space-1);
      white-space: nowrap;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AskClaude {

  private readonly assistant = inject(AssistantStore);

  /** De fout waar het om gaat; of anders `trouble`. */
  readonly error = input<AppError | null>(null);
  readonly trouble = input<Trouble | null>(null);
  readonly label = input('Laat Claude dit oplossen');
  readonly question = input(QUESTION);

  protected readonly title = computed(() =>
    this.assistant.hasKey() ? 'Claude zoekt uit wat er mis is en stelt een plan voor; jij keurt het goed.' : 'Koppel eerst een API-sleutel van Anthropic bij Instellingen.',
  );

  protected ask(): void {

    const error = this.error();
    const trouble = this.trouble() ?? (error === null ? { title: '', code: '', detail: '' } : { title: describeError(error), code: error.code, detail: error.detail });

    void this.assistant.solve(trouble, this.question());
  }
}
