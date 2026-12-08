import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { ActionState } from '../../core/state/action-state';
import { AssistantStore, describeProblem } from '../../core/state/assistant-store';
import { ToastStore } from '../../core/state/toast-store';
import { MCPActions } from '../../core/wails/backend';
import { inputChecked, inputValue } from '../../shared/format';
import { confirm } from '../../shared/ui/confirm-dialog';
import { InputText } from '../../shared/ui/field-events';
import { ACTIONS, ASSISTANT_GROUPS, ASSISTANT_ONLY_ACTIONS, actionOf } from './mcp-actions';
import { SmallThingsSettings } from './small-things-settings';
import { TranscriptSettings } from './transcript-settings';

/**
 * Het tabblad Claude bij Instellingen (canvas D40), in twee kolommen: links de sleutel, het model en wie de kleine dingen doet,
 * rechts wat Claude in een plan mag voorstellen, als schakelaars in de groepen van het MCP-tabblad.
 */
@Component({
  selector: 'app-claude-settings',
  imports: [InputText, SmallThingsSettings, TranscriptSettings],
  templateUrl: './claude-settings.html',
  styleUrls: ['./settings-card.scss', './claude-settings.scss'],
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ClaudeSettings {

  private readonly dialog = inject(Dialog);
  private readonly toasts = inject(ToastStore);
  protected readonly assistant = inject(AssistantStore);

  protected readonly actionOf = actionOf;
  protected readonly assistantActions = [...ACTIONS, ...ASSISTANT_ONLY_ACTIONS];
  protected readonly assistantGroups = ASSISTANT_GROUPS;

  private readonly keyAction = new ActionState();

  protected readonly key = signal('');
  /** Of de sleutel vervangen wordt: dan staat het lege veld er in plaats van de gemaskeerde sleutel. */
  protected readonly replacing = signal(false);
  protected readonly keyBusy = this.keyAction.busy;
  /** Hoeveel acties Claude mag voorstellen, voor het label boven de lijst. */
  protected readonly assistantOn = computed(() => {
    const actions = this.assistant.status()?.actions;

    return actions === undefined ? 0 : this.assistantActions.filter((action) => actions[action.key]).length;
  });
  /** Een afgewezen sleutel (de rest komt als toast, zie `runKey`); het detail zegt waarom: "badKey: …", "offline: …". */
  protected readonly keyErrorMessage = computed(() => {
    const error = this.keyAction.error();

    if (error === null) {
      return null;
    }

    const [problem] = error.detail.split(':', 1);

    return problem === 'badKey' ? 'Anthropic did not accept the key. Check that you copied all of it.' : describeProblem(problem);
  });

  protected onKey(value: string): void {

    this.key.set(value);
  }

  protected async saveKey(event: Event): Promise<void> {

    event.preventDefault();

    if (this.key().trim() === '') {
      return;
    }

    await this.runKey(async () => {
      await this.assistant.saveKey(this.key());
      this.key.set('');
      this.replacing.set(false);
      this.toasts.success('Checked and saved the key.');
    });
  }

  protected cancelReplace(): void {

    this.key.set('');
    this.replacing.set(false);
  }

  protected async removeKey(): Promise<void> {

    const ok = await confirm(this.dialog, {
      title: 'Delete key?',
      message: 'Claude can no longer help until you connect a key again. The key itself stays valid at Anthropic.',
      confirm: 'Delete',
      danger: true,
    });

    if (ok) {
      await this.runKey(() => this.assistant.removeKey());
    }
  }

  protected async onModel(event: Event): Promise<void> {

    const model = inputValue(event);

    await this.runKey(() => this.assistant.saveModel(model));
  }

  /** Hoeveel acties van een groep Claude mag voorstellen. */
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

    await this.runKey(() => this.assistant.saveActions(actions));
  }

  protected async toggleAssistantAction(key: keyof MCPActions, event: Event): Promise<void> {

    const status = this.assistant.status();

    if (status === null) {
      return;
    }

    const actions = { ...status.actions, [key]: inputChecked(event) };

    await this.runKey(() => this.assistant.saveActions(actions));
  }

  /** Een afgewezen sleutel komt onder het veld; al het andere als toast. */
  private async runKey(action: () => Promise<void>): Promise<void> {

    await this.keyAction.run(action, {
      report: (error) => {
        if (error.code === 'assistant_key_rejected') {
          return true;
        }

        this.toasts.failure(error);

        return false;
      },
    });
  }
}
