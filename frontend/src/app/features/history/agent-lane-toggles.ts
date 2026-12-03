import { ChangeDetectionStrategy, Component, inject } from '@angular/core';

import { AgentLanePreferences } from './agent-lane-preferences';
import { AgentLaneStore } from './agent-lane-store';
import { ChangedText } from '../../shared/ui/field-events';

/**
 * De twee keuzes voor agents onder Filters in Historie: de branches van agents kleuren, en alleen de
 * commits van agents. Zonder agent-branches in de repository staan ze er niet.
 */
@Component({
  selector: 'app-agent-lane-toggles',
  imports: [ChangedText],
  template: `
    @if (lanes.available()) {
      <span class="caps">Agents</span>
      <label class="check" title="Color the branches of agents and label their tips with the agent and its state">
        <input type="checkbox" [checked]="preferences.lanes()" (change)="preferences.toggleLanes()" />
        Color the branches of agents
      </label>
      <label class="check" title="Show only the commits on the branches of agents; the graph is hidden then">
        <input type="checkbox" [checked]="preferences.only()" (change)="preferences.toggleOnly()" />
        Only commits of agents
      </label>
      @if (lanes.chains().length > 0) {
        <label class="chain" title="Show only the commits of one chain of agents that build on each other">
          Only one chain
          <select (appChange)="preferences.setChain($event)">
            <option value="" [selected]="lanes.chain() === null">All agents</option>
            @for (chain of lanes.chains(); track chain.root) {
              <option [value]="chain.root" [selected]="lanes.chain()?.root === chain.root">{{ chain.root }} + {{ chain.members.length - 1 }} more</option>
            }
          </select>
        </label>
      }
    }
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
    }

    :host:empty {
      display: none;
    }

    .caps {
      color: var(--color-text-muted);
      font-size: 11px;
      font-weight: 600;
      letter-spacing: 0.06em;
      text-transform: uppercase;
    }

    .chain {
      display: flex;
      align-items: center;
      gap: var(--space-2);
    }

    .check {
      display: flex;
      align-items: center;
      gap: var(--space-2);
      cursor: pointer;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AgentLaneToggles {

  protected readonly preferences = inject(AgentLanePreferences);
  protected readonly lanes = inject(AgentLaneStore);
}
