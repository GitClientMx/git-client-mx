import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';
import { ActionState } from '../../core/state/action-state';
import { AssistantStore } from '../../core/state/assistant-store';
import { ToastStore } from '../../core/state/toast-store';
import { MCPActions } from '../../core/wails/backend';
import { inputChecked } from '../../shared/format';
import { AiProviders } from './ai-providers';
import { AiRouting } from './ai-routing';
import { ACTIONS, ASSISTANT_GROUPS, ASSISTANT_ONLY_ACTIONS, actionOf } from './mcp-actions';
import { TranscriptSettings } from './transcript-settings';

/**
 * Het tabblad AI assistance bij Instellingen, in twee kolommen: links de aanbieders, allemaal gelijk, en wie wat doet;
 * rechts wat de AI in een plan mag voorstellen, als schakelaars in de groepen van het MCP-tabblad.
 */
@Component({
  selector: 'app-ai-settings',
  imports: [AiProviders, AiRouting, TranscriptSettings],
  templateUrl: './ai-settings.html',
  styleUrls: ['./settings-card.scss', './ai-settings-shared.scss', './ai-settings.scss'],
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AiSettings {

  private readonly toasts = inject(ToastStore);
  protected readonly assistant = inject(AssistantStore);

  protected readonly actionOf = actionOf;
  protected readonly assistantActions = [...ACTIONS, ...ASSISTANT_ONLY_ACTIONS];
  protected readonly assistantGroups = ASSISTANT_GROUPS;

  private readonly action = ActionState.toasting(this.toasts);

  protected readonly busy = this.action.busy;
  /** Hoeveel acties de AI mag voorstellen, voor het label boven de lijst. */
  protected readonly assistantOn = computed(() => {
    const actions = this.assistant.status()?.actions;

    return actions === undefined ? 0 : this.assistantActions.filter((action) => actions[action.key]).length;
  });

  /** Hoeveel acties van een groep de AI mag voorstellen. */
  protected groupOn(keys: readonly (keyof MCPActions)[]): number {

    const actions = this.assistant.status()?.actions;

    return actions === undefined ? 0 : keys.filter((key) => actions[key]).length;
  }

  /** Zet een hele groep aan of uit, in één keer bewaard. */
  protected async setAssistantGroup(keys: readonly (keyof MCPActions)[], on: boolean): Promise<void> {

    const status = this.assistant.status();

    if (status === null) {
      return;
    }

    const actions = { ...status.actions };

    for (const key of keys) {
      actions[key] = on;
    }

    await this.action.run(() => this.assistant.saveActions(actions));
  }

  protected async toggleAssistantAction(key: keyof MCPActions, event: Event): Promise<void> {

    const status = this.assistant.status();

    if (status === null) {
      return;
    }

    const actions = { ...status.actions, [key]: inputChecked(event) };

    await this.action.run(() => this.assistant.saveActions(actions));
  }
}
