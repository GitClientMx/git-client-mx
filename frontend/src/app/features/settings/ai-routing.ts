import { ChangeDetectionStrategy, Component, computed, effect, inject, signal, untracked } from '@angular/core';

import { ActionState } from '../../core/state/action-state';
import { AgentModelStore } from '../../core/state/agent-model-store';
import { AssistantStore } from '../../core/state/assistant-store';
import { type CloudStatus } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { ChangedText } from '../../shared/ui/field-events';

/** Het model dat Claude voor de kleine dingen gebruikt (assistant.commitMessageModel); daar is geen keuze. */
const CLAUDE_SMALL_MODEL = 'Claude Haiku 5.5';

/** Een keuze in een lijst met aanbieders; een die niet verbonden is, staat erbij maar kan niet gekozen worden. */
interface ProviderOption {
  value: string;
  label: string;
  ready: boolean;
}

/** Waar tekst heen gaat, voor de regel onderaan. */
interface Destination {
  host: string;
  who: string;
  tone: 'cloud' | 'local' | 'remote';
}

/**
 * Bij Instellingen, tabblad AI assistance: wie wat doet. Per taak een regel met de aanbieder en zijn model: het zware
 * werk (gesprekken, review, conflicten, de geschiedenis), de drie kleine dingen en de agent die een nieuwe worktree
 * start. Een keuze geldt meteen; een aanbieder die nog niet verbonden is, staat in de lijst maar is niet te kiezen (dat
 * gebeurt op de kaart Providers). Het zware werk gaat pas naar een aanbieder in de cloud als er een model gekozen is.
 */
@Component({
  selector: 'app-ai-routing',
  imports: [ChangedText],
  template: `
    <div class="card__head">
      <h2 class="card__title" id="routing-title">Who does what</h2>
    </div>
    <p class="card__hint">Each task can go to a different provider. A choice applies at once; nothing ever falls back to another provider.</p>

    <div class="routes">
      <div class="route" data-route="heavy">
        <span class="route__what">
          <span class="route__name" id="route-heavy">Heavy work</span>
          <span class="route__hint">Conversations, Check, review, conflicts, history</span>
        </span>
        <select class="fields__input" aria-label="Heavy work: provider" [disabled]="busy()" (appChange)="onHeavy($event)">
          @for (option of heavyOptions(); track option.value) {
            <option [value]="option.value" [selected]="option.value === heavyProvider()" [disabled]="!option.ready && option.value !== heavyProvider()">
              {{ option.label }}
            </option>
          }
        </select>
        @if (heavyCloud(); as cloud) {
          @if (cloud.hasKey) {
            <select class="fields__input mono" aria-label="Heavy work: model" [disabled]="busy()" (appChange)="onHeavyModel(cloud.id, $event)">
              @if (heavyModel() === '') {
                <option value="" selected>Choose a model</option>
              }
              @for (name of modelsOf(cloud, heavyModel()); track name) {
                <option [value]="name" [selected]="name === heavyModel()">{{ name }}</option>
              }
            </select>
          } @else {
            <span class="route__note">Connect {{ cloud.name }} first</span>
          }
        } @else if (claudeModels().length > 0) {
          <select class="fields__input" aria-label="Heavy work: model" [disabled]="busy() || !claudeReady()" (appChange)="onClaudeModel($event)">
            @for (model of claudeModels(); track model.id) {
              <option [value]="model.id" [selected]="model.id === claudeModel()">{{ model.name }}</option>
            }
          </select>
        }
      </div>
      @if (heavyCloud() !== null && heavyModel() === '') {
        <p class="route__pending" data-heavy-pending>
          Choose the strongest model {{ heavyCloud()?.name }} offers: heavy work reads diffs, runs git commands and plans steps. Until then it stays
          with {{ savedHeavyName() }}.
        </p>
      }

      @for (fn of functions(); track fn.name) {
        <div class="route" [attr.data-route]="fn.name">
          <span class="route__what">
            <span class="route__name">{{ fn.label }}</span>
          </span>
          <select class="fields__input" [attr.aria-label]="fn.label + ': provider'" [disabled]="busy()" (appChange)="onFunction(fn.name, $event)">
            @for (option of smallOptions(); track option.value) {
              <option [value]="option.value" [selected]="option.value === fn.provider" [disabled]="!option.ready && option.value !== fn.provider">
                {{ option.label }}
              </option>
            }
          </select>
          @switch (fn.provider) {
            @case ('claude') {
              <span class="route__note">{{ claudeSmallModel }}</span>
            }
            @case ('local') {
              <span class="route__note mono">{{ localModel() || 'Set up under Providers' }}</span>
            }
            @default {
              @if (cloudOf(fn.provider); as cloud) {
                @if (cloud.hasKey) {
                  <select
                    class="fields__input mono"
                    [class.fields__input--missing]="cloud.model === ''"
                    [attr.aria-label]="fn.label + ': model'"
                    [disabled]="busy()"
                    (appChange)="onCloudModel(cloud.id, $event)"
                  >
                    @if (cloud.model === '') {
                      <option value="" selected>Choose a model</option>
                    }
                    @for (name of modelsOf(cloud); track name) {
                      <option [value]="name" [selected]="name === cloud.model">{{ name }}</option>
                    }
                  </select>
                } @else {
                  <span class="route__note">Connect {{ cloud.name }} first</span>
                }
              }
            }
          }
        </div>
      }

      <div class="route" data-route="agent">
        <span class="route__what">
          <span class="route__name">Agents in worktrees</span>
          <span class="route__hint">New agent, the start field and starting from an issue</span>
        </span>
        <select class="fields__input" aria-label="Agents in worktrees: agent" (appChange)="agents.setCli($event)">
          @for (agent of agents.agents(); track agent.id) {
            <option [value]="agent.id" [selected]="agent.id === agents.cli()">{{ agent.name }}{{ agent.installed ? '' : ' (not installed)' }}</option>
          }
        </select>
        <select class="fields__input" aria-label="Agents in worktrees: model" (appChange)="agents.set($event)">
          @for (model of agents.models(); track model.value) {
            <option [value]="model.value" [selected]="model.value === agents.model()">{{ model.title }}</option>
          }
        </select>
      </div>
    </div>
    <p class="card__hint">
      The agent runs in a terminal with its own login. The task queue, routines and agents that the AI or an MCP client starts always use Claude Code.
      Small things on Claude use {{ claudeSmallModel }}; at another provider, one model per provider does all three.
    </p>

    @if (errorMessage(); as message) {
      <p class="routes__error" role="alert">{{ message }}</p>
    }

    <p class="routes__destination" aria-live="polite">
      Text goes to
      @for (destination of destinations(); track destination.host) {
        <span class="chip mono" [class]="'chip--' + destination.tone">{{ destination.host }}</span> {{ destination.who }}
      } @empty {
        nowhere yet
      }
    </p>
  `,
  host: { class: 'card', role: 'region', 'aria-labelledby': 'routing-title' },
  styleUrls: ['./settings-card.scss', './ai-settings-shared.scss'],
  styles: `
    .routes {
      display: flex;
      flex-direction: column;
      margin-top: var(--space-1);

      &__error {
        margin: 0;
        color: var(--color-danger);
      }

      &__destination {
        display: flex;
        flex-wrap: wrap;
        align-items: center;
        gap: 6px;
        margin: var(--space-1) -18px -16px;
        padding: 10px 18px;
        border-top: 1px solid var(--color-border);
        border-radius: 0 0 10px 10px;
        background: var(--color-bg-sunken);
        color: var(--color-text-muted);
        font-size: 12px;
      }
    }

    .route {
      display: grid;
      grid-template-columns: minmax(0, 1fr) 150px 160px;
      gap: 10px;
      align-items: center;
      min-height: 46px;
      padding: 6px 0;
      border-top: 1px solid var(--color-border);

      &__what {
        display: flex;
        flex-direction: column;
        min-width: 0;
      }

      &__name {
        font-size: 13px;
      }

      &__hint {
        color: var(--color-text-muted);
        font-size: 12px;
      }

      &__note {
        overflow: hidden;
        color: var(--color-text-muted);
        font-size: 12px;
        text-overflow: ellipsis;
        white-space: nowrap;
      }

      &__note {
        padding: 0 10px;
      }

      &__pending {
        margin: 0 0 8px;
        padding: 8px 10px;
        border-radius: 7px;
        background: color-mix(in srgb, var(--color-warning) 14%, transparent);
        font-size: 12px;
      }
    }

    .fields__input--missing {
      border-color: var(--color-warning);
    }

    .chip {
      display: inline-flex;
      align-items: center;
      height: 20px;
      padding: 0 7px;
      border-radius: 5px;
      font-size: 11.5px;
      font-weight: 500;

      &--cloud {
        background: color-mix(in srgb, var(--color-accent) 12%, transparent);
        color: var(--color-accent);
      }

      &--local {
        background: color-mix(in srgb, var(--color-success) 14%, transparent);
        color: var(--color-success);
      }

      &--remote {
        background: color-mix(in srgb, var(--color-warning) 14%, transparent);
        color: var(--color-warning);
      }
    }

    @container (max-width: 560px) {
      .route {
        grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);

        &__what {
          grid-column: 1 / -1;
        }
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AiRouting {

  private readonly assistant = inject(AssistantStore);
  protected readonly agents = inject(AgentModelStore);
  private readonly action = new ActionState();

  protected readonly busy = this.action.busy;
  protected readonly claudeSmallModel = CLAUDE_SMALL_MODEL;
  /** De modellen per aanbieder in de cloud, zoals de aanbieder ze gaf. */
  private readonly cloudModels = signal<Record<string, readonly string[]>>({});
  /** Een aanbieder in de cloud die gekozen is voor het zware werk, maar nog zonder model: nog niet bewaard. */
  private readonly pendingHeavy = signal<string | null>(null);

  private readonly things = this.assistant.smallThings;
  protected readonly functions = computed(() => this.things()?.functions ?? []);
  private readonly clouds = computed(() => this.things()?.clouds ?? []);
  protected readonly claudeReady = computed(() => this.assistant.status()?.hasKey ?? false);
  protected readonly claudeModels = computed(() => this.assistant.status()?.models ?? []);
  protected readonly claudeModel = computed(() => this.assistant.status()?.model ?? '');
  protected readonly localModel = computed(() => this.things()?.model ?? '');

  private readonly cloudOptions = computed<ProviderOption[]>(() =>
    this.clouds().map((cloud) => ({ value: cloud.id, label: cloud.name, ready: cloud.hasKey })),
  );
  /** Het zware werk: Claude en de aanbieders in de cloud; een lokaal model is daar te klein voor. Op naam, zonder voorkeur. */
  protected readonly heavyOptions = computed(() =>
    this.label([{ value: 'claude', label: 'Claude', ready: this.claudeReady() }, ...this.cloudOptions()].sort((a, b) => a.label.localeCompare(b.label))),
  );
  /** De kleine dingen: daarbij ook het model op deze computer, onderaan. */
  protected readonly smallOptions = computed(() => [
    ...this.heavyOptions(),
    ...this.label([{ value: 'local', label: 'Model on this computer', ready: this.localModel() !== '' }]),
  ]);

  protected readonly heavyProvider = computed(() => this.pendingHeavy() ?? (this.assistant.heavy().provider || 'claude'));
  protected readonly heavyCloud = computed(() => this.cloudOf(this.heavyProvider()));
  /** Het bewaarde model van het zware werk, als de keuze in beeld de bewaarde is. */
  protected readonly heavyModel = computed(() => (this.assistant.heavy().provider === this.heavyProvider() ? this.assistant.heavy().model : ''));
  protected readonly savedHeavyName = this.assistant.heavyName;

  /** Waar de tekst heen gaat, zoals het nu bewaard is: één chip per adres. */
  protected readonly destinations = computed<Destination[]>(() => {
    const things = this.things();
    const used = new Set([this.assistant.heavy().provider || 'claude', ...this.functions().map((fn) => fn.provider)]);
    const list: Destination[] = [];

    for (const provider of used) {
      const cloud = this.cloudOf(provider);

      if (provider === 'claude') {
        list.push({ host: 'api.anthropic.com', who: 'Claude', tone: 'cloud' });
      } else if (provider === 'local' && things !== null) {
        list.push(things.remote ? { host: things.host, who: 'another machine', tone: 'remote' } : { host: things.host, who: 'this computer', tone: 'local' });
      } else if (cloud !== null) {
        list.push({ host: cloud.host, who: cloud.name, tone: 'cloud' });
      }
    }

    return list;
  });

  protected readonly errorMessage = computed(() => {
    const error = this.action.error();

    return error === null ? null : describeError(error);
  });

  constructor() {

    // Een aanbieder met een sleutel krijgt zijn modellen één keer, zodra er een taak naartoe gaat.
    effect(() => {
      const used = new Set([this.heavyProvider(), ...this.functions().map((fn) => fn.provider)]);

      for (const cloud of this.clouds()) {
        if (cloud.hasKey && used.has(cloud.id) && untracked(() => this.cloudModels()[cloud.id]) === undefined) {
          untracked(() => void this.loadModels(cloud.id));
        }
      }
    });
  }

  protected cloudOf(provider: string): CloudStatus | null {

    return this.clouds().find((cloud) => cloud.id === provider) ?? null;
  }

  /** De modellen van een aanbieder; het gekozen model staat er altijd bij, ook als de lijst er nog niet is. */
  protected modelsOf(cloud: CloudStatus, chosen = cloud.model): readonly string[] {

    const models = this.cloudModels()[cloud.id] ?? [];

    return chosen === '' || models.includes(chosen) ? models : [chosen, ...models];
  }

  /** Claude geldt meteen; een aanbieder in de cloud pas als er ook een model gekozen is (of hij al het zware werk deed). */
  protected async onHeavy(provider: string): Promise<void> {

    const saved = this.assistant.heavy().provider || 'claude';

    this.pendingHeavy.set(provider === saved ? null : provider);

    if (provider === 'claude' && saved !== 'claude') {
      await this.action.run(() => this.assistant.saveHeavy('claude', ''));
      this.pendingHeavy.set(null);
    }
  }

  protected async onHeavyModel(provider: string, model: string): Promise<void> {

    if (model === '') {
      return;
    }

    const result = await this.action.run(() => this.assistant.saveHeavy(provider, model));

    if (result.ok) {
      this.pendingHeavy.set(null);
    }
  }

  protected async onClaudeModel(model: string): Promise<void> {

    await this.action.run(() => this.assistant.saveModel(model));
  }

  /** Een functie krijgt zijn eigen aanbieder, ook als dat de standaard is: zo wisselt hij niet ongemerkt mee. */
  protected async onFunction(name: string, provider: string): Promise<void> {

    await this.action.run(() => this.assistant.saveSmallFunction(name, provider));
  }

  protected async onCloudModel(provider: string, model: string): Promise<void> {

    if (model !== '') {
      await this.action.run(() => this.assistant.saveCloudModel(provider, model));
    }
  }

  /** Zet "(not connected)" achter een aanbieder die nog niet te kiezen is. */
  private label(options: readonly ProviderOption[]): ProviderOption[] {

    return options.map((option) => ({ ...option, label: option.ready ? option.label : `${option.label} (not connected)` }));
  }

  private async loadModels(provider: string): Promise<void> {

    this.cloudModels.update((all) => ({ ...all, [provider]: [] }));

    const result = await this.action.run(() => this.assistant.cloudModels(provider));

    if (result.ok) {
      this.cloudModels.update((all) => ({ ...all, [provider]: result.value }));
    }
  }
}
