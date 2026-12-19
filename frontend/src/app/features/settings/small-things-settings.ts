import { ChangeDetectionStrategy, Component, computed, effect, inject, signal, untracked } from '@angular/core';

import { ActionState } from '../../core/state/action-state';
import { Backend, type CloudStatus } from '../../core/wails/backend';
import { AssistantStore } from '../../core/state/assistant-store';
import { ToastStore } from '../../core/state/toast-store';
import { describeError } from '../../core/wails/error-messages';
import { ChangedChecked, ChangedText, InputText } from '../../shared/ui/field-events';

/** Het eindpunt van Ollama; ook de standaard van de backend (assistant.DefaultLocalEndpoint). */
export const DEFAULT_LOCAL_ENDPOINT = 'http://127.0.0.1:11434';

/**
 * Of een eindpunt op deze computer staat: localhost of een loopback-adres. Dit is alleen voor de waarschuwing
 * tijdens het typen; de backend (assistant.NormalizeEndpoint) beslist.
 */
export function isLocalEndpoint(endpoint: string): boolean {

  let host: string;

  try {
    host = new URL(endpoint.trim() === '' ? DEFAULT_LOCAL_ENDPOINT : endpoint.trim()).hostname.toLowerCase().replace(/\.$/, '');
  } catch {
    return false;
  }

  host = host.replace(/^\[|\]$/g, '');

  return host === 'localhost' || host.endsWith('.localhost') || host === '::1' || /^127(\.\d{1,3}){3}$/.test(host);
}

/** Korte namen voor de knoppen per functie; de volledige naam staat op het paneel van de aanbieder. */
const SHORT_NAMES: Readonly<Record<string, string>> = { gemini: 'Gemini' };

/**
 * Bij Instellingen, tabblad Claude: wie de kleine dingen doet (het commitbericht, de titel van een branch, het label van een taak),
 * per functie te kiezen, als eigen kaart (canvas D40). Claude is de standaard;
 * een lokaal model (Ollama, llama.cpp-server, LM Studio) houdt de code op deze computer. Een eindpunt dat niet
 * op deze computer staat, vraagt een uitdrukkelijke bevestiging. Een aanbieder in de cloud (Mistral, Gemini, OpenAI) is
 * voor wie geen Claude heeft: per aanbieder een sleutel, die de backend meteen controleert, en een model uit de lijst
 * van de aanbieder zelf.
 */
@Component({
  selector: 'app-small-things-settings',
  imports: [InputText, ChangedChecked, ChangedText],
  template: `
    <div class="small__head">
      <h2 class="small__title" id="small-title">Small things</h2>
      <span class="small__what">commit messages, branch titles, task labels</span>
    </div>
    <div class="small__body">
      <p class="small__intro">
        Let a model on this computer write them, so the text stays here, or another AI provider if you have no Claude. Heavy work
        (conversations, review, conflicts, questions about the history) can go to Claude or to one other provider.
      </p>
      <div class="small__functions">
        @for (fn of functions(); track fn.name) {
          <div class="small__function">
            <span class="small__name" [id]="'small-fn-' + fn.name">{{ fn.label }}</span>
            <span class="view-switch" role="radiogroup" [attr.aria-labelledby]="'small-fn-' + fn.name" [attr.data-function]="fn.name">
              @for (option of options(); track option.value) {
                <button
                  type="button"
                  role="radio"
                  class="view-switch__option view-switch__option--text"
                  [value]="option.value"
                  [attr.aria-checked]="fn.provider === option.value"
                  [disabled]="busy()"
                  (click)="onFunction(fn.name, option.value)"
                >
                  {{ option.label }}
                </button>
              }
            </span>
          </div>
        }
        <div class="small__function">
          <span class="small__name" id="small-heavy">Heavy work</span>
          <span class="view-switch" role="radiogroup" aria-labelledby="small-heavy" data-heavy>
            @for (option of heavyOptions(); track option.value) {
              <button
                type="button"
                role="radio"
                class="view-switch__option view-switch__option--text"
                [value]="option.value"
                [attr.aria-checked]="heavyProvider() === option.value"
                [disabled]="busy()"
                (click)="onHeavy(option.value)"
              >
                {{ option.label }}
              </button>
            }
          </span>
        </div>
      </div>

      @if (heavyChoice(); as cloud) {
        <div class="small__local" role="group" aria-label="Heavy work" data-heavy-model>
          <div class="small__fields">
            <label class="small__label" for="heavy-model">Model</label>
            @if (cloud.hasKey) {
              <select id="heavy-model" class="small__input mono" [disabled]="busy()" (appChange)="onHeavyModel(cloud.id, $event)">
                @if (heavyModel() === '') {
                  <option value="" selected>Choose a model</option>
                }
                @for (name of modelsOf(cloud, heavyModel()); track name) {
                  <option [value]="name" [selected]="name === heavyModel()">{{ name }}</option>
                }
              </select>
            } @else {
              <span class="small__hint">Save a key for {{ cloud.name }} below first.</span>
            }
          </div>
          <p class="small__hint">
            Heavy work reads diffs, runs git commands and plans steps: choose the strongest model {{ cloud.name }} offers. It works without
            Claude, but plans and tool use are often less reliable. Nothing falls back to Claude.
            @if (heavyModel() === '') {
              <strong>Until a model is chosen, heavy work stays with {{ savedHeavyName() }}.</strong>
            }
          </p>
        </div>
      }

      @if (usesLocal()) {
        <div class="small__local" role="group" aria-label="Local model">
          <p class="small__caps">Local model <span>· speaks the OpenAI format (Ollama, llama.cpp-server, LM Studio)</span></p>
          <div class="small__fields">
            <label class="small__label" for="small-endpoint">Endpoint</label>
            <input id="small-endpoint" class="small__input mono" type="text" spellcheck="false" [value]="endpoint()" [disabled]="busy()" (appInput)="onEndpoint($event)" />
            <label class="small__label" for="small-model">Model name</label>
            <input
              id="small-model"
              class="small__input mono"
              type="text"
              spellcheck="false"
              placeholder="qwen2.5-coder"
              [value]="model()"
              [disabled]="busy()"
              (appInput)="onModel($event)"
            />
            <label class="small__label" for="small-key">Key <span class="small__optional">(optional)</span></label>
            <div class="small__key">
              <input
                id="small-key"
                class="small__input mono"
                type="password"
                autocomplete="off"
                spellcheck="false"
                placeholder="{{ hasKey() ? 'A key is saved' : 'Only if the server asks for one' }}"
                [value]="keyInput()"
                [disabled]="busy()"
                (appInput)="onKey($event)"
              />
              <button type="button" class="quiet" [disabled]="busy() || keyInput().trim() === ''" (click)="saveKey()">Save key</button>
              @if (hasKey()) {
                <button type="button" class="quiet" [disabled]="busy()" (click)="removeKey()">Remove key</button>
              }
            </div>
          </div>
          <p class="small__hint">
            The key is kept encrypted and is sent only to the saved address, as a Bearer token; save the endpoint first. Redirects are never
            followed and the Claude key is never sent.
          </p>
          @if (remote()) {
            <div class="small__warning" role="alert">
              <p>
                <strong>{{ host() }} is not on this computer.</strong> The staged diff, task texts and commit subjects would go to another
                machine, and the app cannot tell who runs it.
              </p>
              <label class="small__trust">
                <input type="checkbox" [checked]="confirmRemote()" [disabled]="busy()" (appChecked)="onConfirmRemote($event)" />
                I trust <span class="mono">{{ host() }}</span> with my code
              </label>
            </div>
          }
          <p class="small__hint">A small local model often writes worse messages than Claude. Every suggestion says which model wrote it.</p>
        </div>
      }

      @for (cloud of panelClouds(); track cloud.id) {
        <div class="small__local" role="group" [attr.aria-label]="cloud.name" [attr.data-cloud]="cloud.id">
          <p class="small__caps">{{ cloud.name }} <span>· text goes to {{ cloud.host }}</span></p>
          <div class="small__fields">
            <label class="small__label" [for]="'cloud-key-' + cloud.id">Key</label>
            <div class="small__key">
              <input
                class="small__input mono"
                type="password"
                autocomplete="off"
                spellcheck="false"
                [id]="'cloud-key-' + cloud.id"
                [placeholder]="cloud.hasKey ? 'A key is saved' : 'Paste the API key'"
                [value]="cloudKeys()[cloud.id] ?? ''"
                [disabled]="busy()"
                (appInput)="onCloudKey(cloud.id, $event)"
              />
              <button type="button" class="quiet" [disabled]="busy() || (cloudKeys()[cloud.id] ?? '').trim() === ''" (click)="saveCloudKey(cloud.id)">
                Save key
              </button>
              @if (cloud.hasKey) {
                <button type="button" class="quiet" [disabled]="busy()" (click)="removeCloudKey(cloud.id)">Remove key</button>
              } @else {
                <button type="button" class="quiet" (click)="openKeyPage(cloud.keyUrl)">Get a key</button>
              }
            </div>
            @if (usedClouds().includes(cloud)) {
              <label class="small__label" [for]="'cloud-model-' + cloud.id">Model for small things</label>
              @if (cloud.hasKey) {
                <select class="small__input mono" [id]="'cloud-model-' + cloud.id" [disabled]="busy()" (appChange)="onCloudModel(cloud.id, $event)">
                  @if (cloud.model === '') {
                    <option value="" selected>Choose a model</option>
                  }
                  @for (name of modelsOf(cloud); track name) {
                    <option [value]="name" [selected]="name === cloud.model">{{ name }}</option>
                  }
                </select>
              } @else {
                <span class="small__hint">Save a key first; the models come from {{ cloud.name }} itself.</span>
              }
            }
          </div>
          <p class="small__hint">
            The key is checked with {{ cloud.name }} before it is saved, kept encrypted, and sent only to {{ cloud.host }}. The Claude key is
            never sent there. A valid key is not enough on its own: the account also needs an active API plan or budget, or every answer
            is refused.
          </p>
        </div>
      }

      @if (errorMessage(); as message) {
        <p class="small__error" role="alert">{{ message }}</p>
      }
    </div>
    <div class="small__actions">
      <p class="small__destination" aria-live="polite">
        Text goes to
        @if (usesClaude()) {
          <span class="small__chip small__chip--claude">api.anthropic.com</span> Claude
        }
        @if (usesLocal()) {
          @if (remote()) {
            <span class="small__chip small__chip--remote mono">{{ host() }}</span> another machine
          } @else {
            <span class="small__chip small__chip--local mono">{{ host() }}</span> this computer
          }
        }
        @for (cloud of usedClouds(); track cloud.id) {
          <span class="small__chip small__chip--claude mono">{{ cloud.host }}</span> {{ cloud.name }}
        }
      </p>
      <button type="button" class="button button--small" [class.button--primary]="canSave()" [disabled]="!canSave()" (click)="save()">
        {{ busy() ? 'Saving…' : 'Save' }}
      </button>
    </div>
  `,
  host: { class: 'small', role: 'region', 'aria-labelledby': 'small-title' },
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      min-width: 0;
      border: 1px solid var(--color-border);
      border-radius: 10px;
      background: var(--color-bg);
    }

    .small__head {
      display: flex;
      flex-wrap: wrap;
      align-items: baseline;
      gap: var(--space-2);
      padding: 16px 18px 0;
    }

    .small__title {
      margin: 0;
      font-size: 14px;
      font-weight: 600;
    }

    .small__what,
    .small__intro,
    .small__hint,
    .small__optional {
      color: var(--color-text-muted);
      font-size: 12px;
    }

    .small__intro,
    .small__hint {
      margin: 0;
    }

    .small__body {
      display: flex;
      flex-direction: column;
      gap: var(--space-3);
      padding: 8px 18px 16px;
    }

    .small__function {
      display: flex;
      align-items: center;
      gap: var(--space-2);
      min-height: 38px;
    }

    .small__function + .small__function {
      box-shadow: inset 0 1px 0 var(--color-border);
    }

    .small__name {
      flex: 1;
      font-size: 13px;
    }

    .small__local {
      display: flex;
      flex-direction: column;
      gap: 10px;
      padding: 12px 14px;
      border: 1px solid var(--color-border);
      border-radius: 9px;
      background: var(--color-bg-sunken);
    }

    .small__caps {
      margin: 0;
      overflow: hidden;
      color: var(--color-text-muted);
      font-size: 11px;
      font-weight: 600;
      letter-spacing: 0.06em;
      text-overflow: ellipsis;
      text-transform: uppercase;
      white-space: nowrap;

      span {
        font-weight: 500;
        letter-spacing: 0;
        text-transform: none;
        opacity: 0.8;
      }
    }

    .small__fields {
      display: grid;
      grid-template-columns: 90px minmax(0, 1fr);
      gap: 8px 12px;
      align-items: center;
    }

    .small__label {
      color: var(--color-text-muted);
      font-size: 12px;
    }

    .small__key {
      display: flex;
      align-items: center;
      gap: 6px;
      min-width: 0;
    }

    .small__input {
      flex: 1;
      min-width: 0;
      height: 30px;
      padding: 0 10px;
      border: 1px solid var(--color-border);
      border-radius: 7px;
      background: var(--color-bg);
      color: var(--color-text);
      font-size: 12.5px;
    }

    .small__warning {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
      padding: 10px 12px;
      border: 1px solid color-mix(in srgb, var(--color-warning) 45%, transparent);
      border-radius: 8px;
      background: color-mix(in srgb, var(--color-warning) 14%, transparent);
      font-size: 12px;

      p {
        margin: 0;
      }
    }

    .small__trust {
      display: flex;
      align-items: center;
      gap: var(--space-2);
    }

    .small__actions {
      display: flex;
      align-items: center;
      gap: var(--space-2);
      padding: 10px 18px;
      border-top: 1px solid var(--color-border);
      border-radius: 0 0 10px 10px;
      background: var(--color-bg-sunken);
    }

    .small__destination {
      display: flex;
      flex: 1;
      flex-wrap: wrap;
      align-items: center;
      gap: 6px;
      min-width: 0;
      margin: 0;
      color: var(--color-text-muted);
      font-size: 12px;
    }

    .small__chip {
      display: inline-flex;
      align-items: center;
      height: 20px;
      padding: 0 7px;
      border-radius: 5px;
      font-size: 11.5px;
      font-weight: 500;
    }

    .small__chip--claude {
      background: color-mix(in srgb, var(--color-accent) 12%, transparent);
      color: var(--color-accent);
    }

    .small__chip--local {
      background: color-mix(in srgb, var(--color-success) 14%, transparent);
      color: var(--color-success);
    }

    .small__chip--remote {
      background: color-mix(in srgb, var(--color-warning) 14%, transparent);
      color: var(--color-warning);
    }

    .small__error {
      margin: 0;
      color: var(--color-danger);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SmallThingsSettings {

  private readonly assistant = inject(AssistantStore);
  private readonly backend = inject(Backend);
  private readonly toasts = inject(ToastStore);

  protected readonly provider = signal('claude');
  /** De functies die iets anders doen dan de standaard, op naam; een functie die er niet in staat, volgt de standaard. */
  protected readonly choices = signal<Record<string, string>>({});
  protected readonly keyInput = signal('');
  protected readonly endpoint = signal(DEFAULT_LOCAL_ENDPOINT);
  protected readonly model = signal('');
  protected readonly confirmRemote = signal(false);
  /** Wat de gebruiker per aanbieder in de cloud als sleutel typt; leeg zodra hij bewaard is. */
  protected readonly cloudKeys = signal<Record<string, string>>({});
  /** De modellen per aanbieder, zoals de aanbieder ze gaf. */
  protected readonly cloudModels = signal<Record<string, readonly string[]>>({});
  private readonly action = new ActionState();

  protected readonly busy = this.action.busy;
  protected readonly error = this.action.error;

  private loaded = false;

  protected readonly functions = computed(() =>
    (this.assistant.smallThings()?.functions ?? []).map((fn) => ({ ...fn, provider: this.choices()[fn.name] ?? this.provider() })),
  );
  protected readonly clouds = computed(() => this.assistant.smallThings()?.clouds ?? []);
  /** De keuzes per functie: Claude, het lokale model en de aanbieders in de cloud. */
  protected readonly options = computed(() => [
    { value: 'claude', label: 'Claude' },
    { value: 'local', label: 'Local model' },
    ...this.clouds().map((cloud) => ({ value: cloud.id, label: SHORT_NAMES[cloud.id] ?? cloud.name })),
  ]);
  private readonly used = computed(() => new Set(this.functions().map((fn) => fn.provider)));
  protected readonly usesClaude = computed(() => this.used().has('claude'));
  /** Of een functie naar het lokale model gaat: dan zijn eindpunt en model nodig. */
  protected readonly usesLocal = computed(() => this.used().has('local'));
  /** De aanbieders in de cloud waar een functie naartoe gaat: elk heeft een sleutel en een model nodig. */
  protected readonly usedClouds = computed(() => this.clouds().filter((cloud) => this.used().has(cloud.id)));
  /** Wie het zware werk doet, zoals de gebruiker het nu kiest; bewaard wordt het pas met een model (of bij Claude). */
  protected readonly heavyProvider = signal('claude');
  /** De keuzes voor het zware werk: Claude en de aanbieders in de cloud; een lokaal model is daar te klein voor. */
  protected readonly heavyOptions = computed(() => [
    { value: 'claude', label: 'Claude' },
    ...this.clouds().map((cloud) => ({ value: cloud.id, label: SHORT_NAMES[cloud.id] ?? cloud.name })),
  ]);
  /** De aanbieder in de cloud die nu voor het zware werk gekozen is, of null bij Claude. */
  protected readonly heavyChoice = computed(() => this.clouds().find((cloud) => cloud.id === this.heavyProvider()) ?? null);
  /** Het bewaarde model van het zware werk, als de keuze in beeld de bewaarde is. */
  protected readonly heavyModel = computed(() => (this.assistant.heavy().provider === this.heavyProvider() ? this.assistant.heavy().model : ''));
  protected readonly savedHeavyName = this.assistant.heavyName;
  /** De panelen met sleutel: wat een functie of het zware werk gebruikt. */
  protected readonly panelClouds = computed(() => this.clouds().filter((cloud) => this.used().has(cloud.id) || cloud.id === this.heavyProvider()));
  protected readonly hasKey = computed(() => this.assistant.smallThings()?.hasKey ?? false);
  protected readonly remote = computed(() => !isLocalEndpoint(this.endpoint()));
  /** Waar de tekst heen gaat, zoals de gebruiker het typte. */
  protected readonly host = computed(() => {
    try {
      return new URL(this.endpoint().trim() === '' ? DEFAULT_LOCAL_ENDPOINT : this.endpoint().trim()).host;
    } catch {
      return this.endpoint();
    }
  });
  protected readonly canSave = computed(() => {
    if (this.busy()) {
      return false;
    }

    const localReady = !this.usesLocal() || (this.model().trim() !== '' && (!this.remote() || this.confirmRemote()));

    return localReady && this.usedClouds().every((cloud) => cloud.hasKey && cloud.model !== '');
  });
  protected readonly errorMessage = computed(() => {
    const error = this.error();

    if (error === null) {
      return null;
    }

    return error.code === 'assistant_local_endpoint' ? `${describeError(error)} ${error.detail}` : describeError(error);
  });

  constructor() {

    // Een aanbieder met een sleutel krijgt zijn modellen één keer, zodra hij in beeld komt.
    effect(() => {
      for (const cloud of this.panelClouds()) {
        if (cloud.hasKey && untracked(() => this.cloudModels()[cloud.id]) === undefined) {
          untracked(() => void this.loadModels(cloud.id));
        }
      }
    });

    // De bewaarde keuze vult het formulier één keer, zodra de status er is.
    effect(() => {
      const things = this.assistant.smallThings();

      if (things === null || this.loaded) {
        return;
      }

      untracked(() => {
        this.loaded = true;
        this.provider.set(things.provider);
        this.heavyProvider.set(this.assistant.heavy().provider);
        this.choices.set(Object.fromEntries(things.functions.filter((fn) => fn.provider !== things.provider).map((fn) => [fn.name, fn.provider])));
        this.endpoint.set(things.endpoint);
        this.model.set(things.model);
        this.confirmRemote.set(things.remoteConfirmed);
      });
    });
  }

  protected onFunction(name: string, value: string): void {

    this.choices.update((current) => {
      const others = Object.fromEntries(Object.entries(current).filter(([other]) => other !== name));

      return value === this.provider() ? others : { ...others, [name]: value };
    });
  }

  protected onKey(value: string): void {

    this.keyInput.set(value);
  }

  /** Bewaart de sleutel voor het opgeslagen eindpunt; het veld wordt meteen leeg, de sleutel blijft in de kluis. */
  protected async saveKey(): Promise<void> {

    const result = await this.action.run(() => this.assistant.saveLocalKey(this.keyInput()));

    if (result.ok) {
      this.keyInput.set('');
    }
  }

  protected async removeKey(): Promise<void> {

    await this.action.run(() => this.assistant.saveLocalKey(''));
  }

  /** De modellen van een aanbieder; het gekozen model staat er altijd bij, ook als de lijst er nog niet is. */
  protected modelsOf(cloud: CloudStatus, chosen = cloud.model): readonly string[] {

    const models = this.cloudModels()[cloud.id] ?? [];

    return chosen === '' || models.includes(chosen) ? models : [chosen, ...models];
  }

  /** Claude geldt meteen; een aanbieder in de cloud pas als er ook een model gekozen is. */
  protected async onHeavy(provider: string): Promise<void> {

    this.heavyProvider.set(provider);

    if (provider === 'claude' && this.assistant.heavy().provider !== 'claude') {
      await this.action.run(() => this.assistant.saveHeavy('claude', ''));
    }
  }

  protected async onHeavyModel(provider: string, model: string): Promise<void> {

    if (model !== '') {
      await this.action.run(() => this.assistant.saveHeavy(provider, model));
    }
  }

  protected onCloudKey(provider: string, value: string): void {

    this.cloudKeys.update((keys) => ({ ...keys, [provider]: value }));
  }

  /** Controleert en bewaart de sleutel; het veld wordt meteen leeg, de sleutel blijft in de kluis. */
  protected async saveCloudKey(provider: string): Promise<void> {

    const result = await this.action.run(() => this.assistant.saveCloudKey(provider, this.cloudKeys()[provider] ?? ''));

    if (result.ok) {
      this.cloudKeys.update((keys) => ({ ...keys, [provider]: '' }));
      await this.loadModels(provider);
    }
  }

  protected async removeCloudKey(provider: string): Promise<void> {

    await this.action.run(() => this.assistant.saveCloudKey(provider, ''));
  }

  protected async onCloudModel(provider: string, model: string): Promise<void> {

    await this.action.run(() => this.assistant.saveCloudModel(provider, model));
  }

  protected openKeyPage(url: string): void {

    void this.backend.openUrl(url).catch(() => undefined);
  }

  private async loadModels(provider: string): Promise<void> {

    this.cloudModels.update((all) => ({ ...all, [provider]: [] }));

    const result = await this.action.run(() => this.assistant.cloudModels(provider));

    if (result.ok) {
      this.cloudModels.update((all) => ({ ...all, [provider]: result.value }));
    }
  }

  protected onEndpoint(value: string): void {

    this.endpoint.set(value);
    // Een bevestiging hoort bij één eindpunt.
    this.confirmRemote.set(false);
  }

  protected onModel(value: string): void {

    this.model.set(value);
  }

  protected onConfirmRemote(checked: boolean): void {

    this.confirmRemote.set(checked);
  }

  protected async save(): Promise<void> {

    // Er is geen aparte keuze voor de standaard meer (canvas D40): die is wie alle functies doet als dat er één is, anders Claude.
    const functions = this.functions();
    const first = functions[0]?.provider ?? 'claude';
    const provider = functions.every((fn) => fn.provider === first) ? first : 'claude';

    const result = await this.action.run(async () => {
      await this.assistant.saveSmallThings(provider, this.endpoint(), this.model(), this.confirmRemote());

      // Een functie die dezelfde keuze heeft als de standaard, volgt de standaard: dan wisselt hij mee als die wisselt.
      for (const fn of functions) {
        await this.assistant.saveSmallFunction(fn.name, fn.provider === provider ? '' : fn.provider);
      }
    });

    if (result.ok) {
      this.provider.set(provider);
      this.choices.set(Object.fromEntries(functions.filter((fn) => fn.provider !== provider).map((fn) => [fn.name, fn.provider])));
      this.toasts.success('Saved who does the small things.');
    }
  }
}
