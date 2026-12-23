import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, inject, output } from '@angular/core';

import { InputText } from '../../shared/ui/field-events';
import { Icon } from '../../shared/ui/icon';
import { AgentNotes } from './agent-notes';
import { McpEndpoint } from './mcp-endpoint';
import { ACTION_GROUPS, ACTIONS, actionOf } from './mcp-actions';
import { clientHint, clientLabel, configKinds } from './mcp-clients';

/**
 * Het tabblad MCP endpoint van Settings (canvas D30): aan of uit en de poort op één regel, de clients als kaarten met waar ze
 * bevestigen, de acties in groepen met schakelaars en hoe vaak ze gevraagd werden, en de notities van agents. De stand staat
 * in `McpEndpoint`, die Settings aanbiedt.
 */
@Component({
  selector: 'app-mcp-settings',
  imports: [AgentNotes, DatePipe, Icon, InputText],
  templateUrl: './mcp-settings.html',
  styleUrls: ['./settings-card.scss', './mcp-settings.scss'],
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class McpSettings {

  protected readonly endpoint = inject(McpEndpoint);
  /** De link naar het tabblad Audit log. */
  readonly openAudit = output();

  protected readonly actions = ACTIONS;
  protected readonly actionGroups = ACTION_GROUPS;
  protected readonly actionOf = actionOf;
  protected readonly clientHint = clientHint;
  protected readonly clientLabel = clientLabel;
  protected readonly configKinds = configKinds;
}
