import { ChangeDetectionStrategy, Component, inject } from '@angular/core';

import { AgentLanePreferences } from './agent-lane-preferences';
import { AgentLaneStore } from './agent-lane-store';
import { ChangedText } from '../../shared/ui/field-events';

/**
 * De keuzes voor agents onder Filters in Historie (canvas D43), als schakelaars: alleen de commits van agents, één keten,
 * en de branches van agents kleuren (een weergave en geen filter, dus Clear all laat hem staan). Zonder agent-branches in
 * de repository staan ze er niet.
 */
@Component({
  selector: 'app-agent-lane-toggles',
  imports: [ChangedText],
  template: `
    @if (lanes.available()) {
      <h4 class="caps">Agents</h4>
      <label class="toggle" title="Show only the commits on the branches of agents; the graph is hidden then">
        <span class="toggle__text">
          Only commits of agents
          <span class="toggle__hint">Hides the graph</span>
        </span>
        <span class="switch">
          <input type="checkbox" role="switch" class="switch__input" [checked]="preferences.only()" (change)="preferences.toggleOnly()" />
          <span class="switch__track" aria-hidden="true"></span>
        </span>
      </label>
      @if (lanes.chains().length > 0) {
        <label class="toggle" title="Show only the commits of one chain of agents that build on each other">
          <span class="toggle__text">Only one chain</span>
          <select class="toggle__select" (appChange)="preferences.setChain($event)">
            <option value="" [selected]="lanes.chain() === null">All agents</option>
            @for (chain of lanes.chains(); track chain.root) {
              <option [value]="chain.root" [selected]="lanes.chain()?.root === chain.root">{{ chain.root }} + {{ chain.members.length - 1 }} more</option>
            }
          </select>
        </label>
      }
      <label class="toggle" title="Color the branches of agents and label their tips with the agent and its state">
        <span class="toggle__text">
          Color the branches of agents
          <span class="toggle__hint">A view setting; Clear all leaves it</span>
        </span>
        <span class="switch">
          <input type="checkbox" role="switch" class="switch__input" [checked]="preferences.lanes()" (change)="preferences.toggleLanes()" />
          <span class="switch__track" aria-hidden="true"></span>
        </span>
      </label>
    }
  `,
  styles: `
    @use '../../../styles/text';

    :host {
      display: flex;
      flex-direction: column;
      gap: 6px;
    }

    :host:empty {
      display: none;
    }

    .caps {
      @extend %caps;

      margin: 0 0 2px;
    }

    .toggle {
      display: flex;
      align-items: center;
      gap: var(--space-3);
      padding: 4px 0;
      font-size: 12.5px;
      cursor: pointer;
    }

    .toggle__text {
      display: flex;
      flex: 1;
      flex-direction: column;
    }

    .toggle__hint {
      color: var(--color-text-muted);
      font-size: 11.5px;
    }

    .toggle__select {
      max-width: 200px;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AgentLaneToggles {

  protected readonly preferences = inject(AgentLanePreferences);
  protected readonly lanes = inject(AgentLaneStore);
}
