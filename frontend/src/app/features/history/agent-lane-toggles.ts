import { ChangeDetectionStrategy, Component, inject } from '@angular/core';

import { AgentLanePreferences } from './agent-lane-preferences';
import { AgentLaneStore } from './agent-lane-store';

/**
 * De twee knoppen voor agent-lanes in de toolbar van Historie: de lanes aan of uit, en alleen de commits
 * van agents. Zonder agent-branches in de repository staan ze er niet, zodat de toolbar blijft zoals hij was.
 */
@Component({
  selector: 'app-agent-lane-toggles',
  template: `
    @if (lanes.available()) {
      <button
        type="button"
        class="button button--small"
        [attr.aria-pressed]="preferences.lanes()"
        title="Color the branches of agents and label their tips with the agent and its state"
        (click)="preferences.toggleLanes()"
      >
        Agent lanes
      </button>
      <button
        type="button"
        class="button button--small"
        [attr.aria-pressed]="preferences.only()"
        title="Show only the commits on the branches of agents; the graph is hidden then"
        (click)="preferences.toggleOnly()"
      >
        Only agents
      </button>
    }
  `,
  styles: `
    :host {
      display: contents;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AgentLaneToggles {

  protected readonly preferences = inject(AgentLanePreferences);
  protected readonly lanes = inject(AgentLaneStore);
}
