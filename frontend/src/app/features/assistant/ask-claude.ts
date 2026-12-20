import { ChangeDetectionStrategy, Component, computed, inject, input } from '@angular/core';

import { AssistantStore } from '../../core/state/assistant-store';
import { AppError } from '../../core/wails/app-error';
import { Trouble } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { Icon } from '../../shared/ui/icon';

const QUESTION = 'I ran into this. Find out what is going on and suggest how we can fix it.';

/**
 * De knop bij een fout of een vastgelopen bewerking die het paneel AI assistance opent, met een
 * nieuw gesprek dat de fout al kent. De knop noemt wie het zware werk doet: "Let Mistral fix this".
 */
@Component({
  selector: 'app-ask-claude',
  imports: [Icon],
  template: `
    <button type="button" class="button button--small ask-claude" [title]="title()" (click)="ask()">
      <app-icon name="sparkles" [size]="14" />
      {{ text() }}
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
  /** Een eigen tekst; {name} wordt de naam van de aanbieder. */
  readonly label = input('Let {name} fix this');
  readonly question = input(QUESTION);

  protected readonly text = computed(() => this.label().replace('{name}', this.assistant.heavyLabel()));
  protected readonly title = computed(() =>
    this.assistant.heavyReady()
      ? `${this.assistant.heavyLabel()} finds out what is wrong and proposes a plan; you approve it.`
      : 'Connect an Anthropic API key, or choose another provider for heavy work, in Settings first.',
  );

  protected ask(): void {

    const error = this.error();
    const trouble = this.trouble() ?? (error === null ? { title: '', code: '', detail: '' } : { title: describeError(error), code: error.code, detail: error.detail });

    void this.assistant.solve(trouble, this.question());
  }
}
