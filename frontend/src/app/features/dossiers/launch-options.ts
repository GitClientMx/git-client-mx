import { ChangeDetectionStrategy, Component, inject, input, model } from '@angular/core';

import { AgentModelStore } from '../../core/state/agent-model-store';
import { MAX_ATTEMPTS } from '../worktrees/agent-rules';
import { AgentStart } from '../worktrees/new-agent-dialog';

/**
 * Hoe een agent start: het aantal pogingen, waar hij draait, welk programma en welk model. Dezelfde rij onder de
 * opdracht in Dossiers en onder een issue; het programma en het model onthoudt `AgentModelStore` voor de hele app.
 *
 * ```html
 * <span id="run">Run</span>
 * <app-launch-options labelledBy="run" [(attempts)]="attempts" [(start)]="start" />
 * ```
 */
@Component({
  selector: 'app-launch-options',
  template: `
    <span class="view-switch options__attempts" role="radiogroup" [attr.aria-labelledby]="labelledBy()">
      @for (count of counts; track count) {
        <button type="button" role="radio" class="view-switch__option view-switch__option--text" [attr.aria-checked]="attempts() === count" (click)="attempts.set(count)">
          {{ count }}
        </button>
      }
    </span>
    <span class="options__unit">{{ attempts() === 1 ? 'attempt' : 'attempts' }}</span>
    <select class="options__select" aria-label="Where the agent runs" [value]="start()" (change)="setStart($event)">
      <option value="app" [selected]="start() === 'app'">In the app</option>
      <option value="terminal" [selected]="start() === 'terminal'">In a terminal window</option>
      <option value="none" [selected]="start() === 'none'">Do not start it</option>
    </select>
    <select class="options__select" aria-label="Agent" title="The program that works in the worktree" [value]="agents.cli()" (change)="setCli($event)">
      @for (agent of agents.agents(); track agent.id) {
        <option [value]="agent.id" [selected]="agents.cli() === agent.id">{{ agent.name }}{{ agent.installed ? '' : ' (not installed)' }}</option>
      }
    </select>
    <select
      class="options__select options__select--model"
      [attr.aria-label]="'Model for ' + agents.agent().name"
      title="The model the agent runs on; Default leaves the choice to the agent"
      [value]="agents.model()"
      (change)="setModel($event)"
    >
      @for (option of agents.models(); track option.value) {
        <option [value]="option.value" [selected]="agents.model() === option.value">{{ option.value === '' ? 'Default model' : option.title }}</option>
      }
    </select>
  `,
  styles: `
    :host {
      display: contents;
    }

    // De pogingen: de schakelaar is 2 + 24 + 2 = 28 hoog.
    .options__attempts .view-switch__option {
      width: 28px;
    }

    .options__unit {
      margin-left: -6px;
      color: var(--color-text-muted);
      font-size: 12px;
    }

    .options__select {
      width: 168px;
      height: 28px;
      padding: 0 8px;
      border: 1px solid var(--color-border);
      border-radius: 8px;
      background: var(--color-bg);
      color: var(--color-text);
      font: inherit;
      font-size: 12.5px;

      &--model {
        width: 128px;
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class LaunchOptions {

  /** Het id van het label "Run" ervoor, voor schermlezers. */
  readonly labelledBy = input.required<string>();
  readonly attempts = model.required<number>();
  readonly start = model.required<AgentStart>();

  protected readonly agents = inject(AgentModelStore);
  protected readonly counts = Array.from({ length: MAX_ATTEMPTS }, (_, index) => index + 1);

  protected setStart(event: Event): void {

    this.start.set((event.target as HTMLSelectElement).value as AgentStart);
  }

  protected setCli(event: Event): void {

    this.agents.setCli((event.target as HTMLSelectElement).value);
  }

  protected setModel(event: Event): void {

    this.agents.set((event.target as HTMLSelectElement).value);
  }
}
