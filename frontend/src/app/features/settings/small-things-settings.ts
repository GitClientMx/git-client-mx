import { ChangeDetectionStrategy, Component, computed, effect, inject, signal, untracked } from '@angular/core';

import { ActionState } from '../../core/state/action-state';
import { AssistantStore } from '../../core/state/assistant-store';
import { ToastStore } from '../../core/state/toast-store';
import { describeError } from '../../core/wails/error-messages';
import { ChangedChecked, InputText } from '../../shared/ui/field-events';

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

/**
 * Bij Instellingen, tabblad Claude: wie de kleine dingen doet (het commitbericht, de titel van een branch, het label van een taak),
 * per functie te kiezen, als eigen kaart (canvas D40). Claude is de standaard;
 * een lokaal model (Ollama, llama.cpp-server, LM Studio) houdt de code op deze computer. Een eindpunt dat niet
 * op deze computer staat, vraagt een uitdrukkelijke bevestiging.
 */
@Component({
  selector: 'app-small-things-settings',
  imports: [InputText, ChangedChecked],
  template: `
    <div class="small__head">
      <h2 class="small__title" id="small-title">Small things</h2>
      <span class="small__what">commit messages, branch titles, task labels</span>
    </div>
    <div class="small__body">
      <p class="small__intro">
        Let a model on this computer write them, so the text stays here. Heavy work (resolving conflicts, review, questions) always goes to Claude.
      </p>
      <div class="small__functions">
        @for (fn of functions(); track fn.name) {
          <div class="small__function">
            <span class="small__name" [id]="'small-fn-' + fn.name">{{ fn.label }}</span>
            <span class="view-switch" role="radiogroup" [attr.aria-labelledby]="'small-fn-' + fn.name" [attr.data-function]="fn.name">
              <button
                type="button"
                role="radio"
                class="view-switch__option view-switch__option--text"
                value="claude"
                [attr.aria-checked]="fn.provider === 'claude'"
                [disabled]="busy()"
                (click)="onFunction(fn.name, 'claude')"
              >
                Claude
              </button>
              <button
                type="button"
                role="radio"
                class="view-switch__option view-switch__option--text"
                value="local"
                [attr.aria-checked]="fn.provider === 'local'"
                [disabled]="busy()"
                (click)="onFunction(fn.name, 'local')"
              >
                Local model
              </button>
            </span>
          </div>
        }
      </div>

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

      @if (errorMessage(); as message) {
        <p class="small__error" role="alert">{{ message }}</p>
      }
    </div>
    <div class="small__actions">
      <p class="small__destination" aria-live="polite">
        Text goes to
        @if (!usesLocal()) {
          <span class="small__chip small__chip--claude">api.anthropic.com</span> Claude
        } @else if (remote()) {
          <span class="small__chip small__chip--remote mono">{{ host() }}</span> another machine
        } @else {
          <span class="small__chip small__chip--local mono">{{ host() }}</span> this computer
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
  private readonly toasts = inject(ToastStore);

  protected readonly provider = signal('claude');
  /** De functies die iets anders doen dan de standaard, op naam; een functie die er niet in staat, volgt de standaard. */
  protected readonly choices = signal<Record<string, string>>({});
  protected readonly keyInput = signal('');
  protected readonly endpoint = signal(DEFAULT_LOCAL_ENDPOINT);
  protected readonly model = signal('');
  protected readonly confirmRemote = signal(false);
  private readonly action = new ActionState();

  protected readonly busy = this.action.busy;
  protected readonly error = this.action.error;

  private loaded = false;

  protected readonly functions = computed(() =>
    (this.assistant.smallThings()?.functions ?? []).map((fn) => ({ ...fn, provider: this.choices()[fn.name] ?? this.provider() })),
  );
  /** Of een functie naar het lokale model gaat: dan zijn eindpunt en model nodig. */
  protected readonly usesLocal = computed(() => this.provider() === 'local' || Object.values(this.choices()).includes('local'));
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

    return !this.usesLocal() || (this.model().trim() !== '' && (!this.remote() || this.confirmRemote()));
  });
  protected readonly errorMessage = computed(() => {
    const error = this.error();

    if (error === null) {
      return null;
    }

    return error.code === 'assistant_local_endpoint' ? `${describeError(error)} ${error.detail}` : describeError(error);
  });

  constructor() {

    // De bewaarde keuze vult het formulier één keer, zodra de status er is.
    effect(() => {
      const things = this.assistant.smallThings();

      if (things === null || this.loaded) {
        return;
      }

      untracked(() => {
        this.loaded = true;
        this.provider.set(things.provider);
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

    // Er is geen aparte keuze voor de standaard meer (canvas D40): die is het lokale model als alle functies dat gebruiken, anders Claude.
    const functions = this.functions();
    const provider = functions.length > 0 && functions.every((fn) => fn.provider === 'local') ? 'local' : 'claude';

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
