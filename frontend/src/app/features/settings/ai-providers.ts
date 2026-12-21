import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, effect, inject, signal, untracked } from '@angular/core';

import { ActionState } from '../../core/state/action-state';
import { AssistantStore, describeProblem } from '../../core/state/assistant-store';
import { ToastStore } from '../../core/state/toast-store';
import { Backend } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { confirm } from '../../shared/ui/confirm-dialog';
import { ChangedChecked, InputText } from '../../shared/ui/field-events';

/** Het eindpunt van Ollama; ook de standaard van de backend (assistant.DefaultLocalEndpoint). */
export const DEFAULT_LOCAL_ENDPOINT = 'http://127.0.0.1:11434';

const ANTHROPIC_KEY_URL = 'https://console.anthropic.com/settings/keys';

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

/** Eén aanbieder in de lijst: Claude, een aanbieder in de cloud of het lokale model, allemaal even zwaar. */
export interface ProviderRow {
  id: string;
  name: string;
  /** Wie hem levert, als dat iets anders zegt dan de naam: "Anthropic" bij Claude. */
  maker: string;
  host: string;
  keyUrl: string;
  connected: boolean;
  /** Waar hij nu voor gekozen is: "heavy work", "commit messages", … */
  uses: readonly string[];
}

/** Hoe een functie in een zin heet, voor "Used for …". */
const USE_NAMES: Readonly<Record<string, string>> = {
  commit_message: 'commit messages',
  branch_title: 'branch titles',
  task_label: 'task labels',
};

/**
 * Bij Instellingen, tabblad AI assistance: de aanbieders, naast elkaar en zonder voorkeur. Per aanbieder een regel met
 * of hij verbonden is en waar hij voor gekozen is; uitklappen geeft de sleutel (bij het lokale model het eindpunt en de
 * modelnaam). Wie wat doet, staat op de kaart ernaast (AiRouting). Elke sleutel gaat alleen naar zijn eigen aanbieder.
 */
@Component({
  selector: 'app-ai-providers',
  imports: [InputText, ChangedChecked],
  template: `
    <div class="card__head">
      <h2 class="card__title" id="providers-title">Providers</h2>
      <span class="pill" aria-live="polite">{{ connectedCount() }} of {{ rows().length }} connected</span>
    </div>
    <p class="card__hint">Connect the ones you use; none comes first. Then choose below who does what. A key is checked first, kept encrypted and only sent to its own provider.</p>

    <ul class="providers">
      @for (row of rows(); track row.id) {
        <li class="provider" [class.provider--open]="open() === row.id" [attr.data-provider]="row.id">
          <div class="provider__head">
            <span class="provider__dot" [class.provider__dot--on]="row.connected" aria-hidden="true"></span>
            <span class="provider__who">
              <span class="provider__name">{{ row.name }}</span>
              <span class="provider__host">{{ row.maker }}{{ row.maker === '' ? '' : ' · ' }}<span class="mono">{{ row.host }}</span></span>
            </span>
            <span class="provider__state" [class.provider__state--missing]="row.uses.length > 0 && !row.connected">
              @if (row.uses.length > 0 && !row.connected) {
                Not connected, but chosen for {{ row.uses.join(', ') }}
              } @else if (row.uses.length > 0) {
                Used for {{ row.uses.join(', ') }}
              } @else if (row.connected) {
                Connected, not used
              } @else {
                Not connected
              }
            </span>
            <button
              type="button"
              class="button button--small"
              [attr.aria-expanded]="open() === row.id"
              [attr.aria-label]="(row.connected ? 'Manage ' : 'Connect ') + row.name"
              (click)="toggle(row.id)"
            >
              {{ open() === row.id ? 'Close' : row.connected ? 'Manage' : 'Connect' }}
            </button>
          </div>

          @if (open() === row.id) {
            <div class="provider__body" role="group" [attr.aria-label]="row.name">
              @switch (row.id) {
                @case ('claude') {
                  <div class="fields">
                    <span class="fields__label" id="claude-key-label">API key</span>
                    @if (row.connected && !replacing()) {
                      <div class="fields__row">
                        <span class="fields__masked mono" aria-labelledby="claude-key-label">sk-ant-••••••••••••••••</span>
                        <button type="button" class="quiet" [disabled]="busy()" (click)="replacing.set(true)">Replace</button>
                        <button type="button" class="quiet quiet--danger" [disabled]="busy()" (click)="removeClaudeKey()">Delete</button>
                      </div>
                    } @else {
                      <form class="fields__row" (submit)="saveClaudeKey($event)">
                        <input
                          class="fields__input mono"
                          type="password"
                          autocomplete="off"
                          spellcheck="false"
                          placeholder="sk-ant-…"
                          aria-labelledby="claude-key-label"
                          [value]="keys()['claude'] ?? ''"
                          [disabled]="busy()"
                          (appInput)="onKey('claude', $event)"
                        />
                        <button type="submit" class="button button--small button--primary" [disabled]="busy() || (keys()['claude'] ?? '').trim() === ''">
                          {{ busy() ? 'Checking…' : 'Save' }}
                        </button>
                        @if (row.connected) {
                          <button type="button" class="quiet" [disabled]="busy()" (click)="cancelReplace()">Cancel</button>
                        } @else {
                          <button type="button" class="quiet" (click)="openKeyPage(row.keyUrl)">Get a key</button>
                        }
                      </form>
                    }
                  </div>
                  <p class="card__hint">Conversations and small things cost tokens on your own Anthropic account.</p>
                }
                @case ('local') {
                  <div class="fields">
                    <label class="fields__label" for="local-endpoint">Endpoint</label>
                    <input id="local-endpoint" class="fields__input mono" type="text" spellcheck="false" [value]="endpoint()" [disabled]="busy()" (appInput)="onEndpoint($event)" />
                    <label class="fields__label" for="local-model">Model name</label>
                    <input
                      id="local-model"
                      class="fields__input mono"
                      type="text"
                      spellcheck="false"
                      placeholder="qwen2.5-coder"
                      [value]="model()"
                      [disabled]="busy()"
                      (appInput)="model.set($event)"
                    />
                    <label class="fields__label" for="local-key">Key <span class="fields__optional">(optional)</span></label>
                    <div class="fields__row">
                      <input
                        id="local-key"
                        class="fields__input mono"
                        type="password"
                        autocomplete="off"
                        spellcheck="false"
                        placeholder="{{ localHasKey() ? 'A key is saved' : 'Only if the server asks for one' }}"
                        [value]="keys()['local'] ?? ''"
                        [disabled]="busy()"
                        (appInput)="onKey('local', $event)"
                      />
                      <button type="button" class="quiet" [disabled]="busy() || (keys()['local'] ?? '').trim() === ''" (click)="saveLocalKey()">Save key</button>
                      @if (localHasKey()) {
                        <button type="button" class="quiet" [disabled]="busy()" (click)="removeLocalKey()">Remove key</button>
                      }
                    </div>
                  </div>
                  @if (remote()) {
                    <div class="warning" role="alert">
                      <p>
                        <strong>{{ host() }} is not on this computer.</strong> The staged diff, task texts and commit subjects would go to another machine,
                        and the app cannot tell who runs it.
                      </p>
                      <label class="warning__trust">
                        <input type="checkbox" [checked]="confirmRemote()" [disabled]="busy()" (appChecked)="onConfirmRemote($event)" />
                        I trust <span class="mono">{{ host() }}</span> with my code
                      </label>
                    </div>
                  }
                  <div class="provider__actions">
                    <p class="card__hint">
                      Any server that speaks the OpenAI format: Ollama, llama.cpp-server, LM Studio. Only for small things; the key goes only to this
                      address, and redirects are never followed.
                    </p>
                    <button type="button" class="button button--small" [class.button--primary]="canSaveLocal()" [disabled]="!canSaveLocal()" (click)="saveLocal()">
                      {{ busy() ? 'Saving…' : 'Save' }}
                    </button>
                  </div>
                }
                @default {
                  <div class="fields">
                    <label class="fields__label" [for]="'key-' + row.id">API key</label>
                    <div class="fields__row">
                      <input
                        class="fields__input mono"
                        type="password"
                        autocomplete="off"
                        spellcheck="false"
                        [id]="'key-' + row.id"
                        [placeholder]="row.connected ? 'A key is saved' : 'Paste the API key'"
                        [value]="keys()[row.id] ?? ''"
                        [disabled]="busy()"
                        (appInput)="onKey(row.id, $event)"
                      />
                      <button
                        type="button"
                        class="button button--small"
                        [class.button--primary]="(keys()[row.id] ?? '').trim() !== ''"
                        [disabled]="busy() || (keys()[row.id] ?? '').trim() === ''"
                        (click)="saveCloudKey(row.id)"
                      >
                        {{ busy() ? 'Checking…' : 'Save' }}
                      </button>
                      @if (row.connected) {
                        <button type="button" class="quiet quiet--danger" [disabled]="busy()" (click)="removeCloudKey(row.id)">Remove</button>
                      } @else {
                        <button type="button" class="quiet" (click)="openKeyPage(row.keyUrl)">Get a key</button>
                      }
                    </div>
                  </div>
                  <p class="card__hint">A valid key is not enough on its own: the account also needs an active API plan or budget, or every answer is refused.</p>
                }
              }
              @if (errorMessage(); as message) {
                <p class="provider__error" role="alert">{{ message }}</p>
              }
            </div>
          }
        </li>
      }
    </ul>
  `,
  host: { class: 'card', role: 'region', 'aria-labelledby': 'providers-title' },
  styleUrls: ['./settings-card.scss', './ai-settings-shared.scss'],
  styles: `
    .providers {
      display: flex;
      flex-direction: column;
      margin: var(--space-1) 0 0;
      padding: 0;
      list-style: none;
    }

    .provider {
      border-top: 1px solid var(--color-border);

      &__head {
        display: flex;
        align-items: center;
        gap: 10px;
        min-height: 46px;
      }

      &__dot {
        flex: none;
        width: 8px;
        height: 8px;
        border: 1.5px solid var(--color-text-muted);
        border-radius: 50%;

        &--on {
          border-color: var(--color-success);
          background: var(--color-success);
        }
      }

      &__who {
        display: flex;
        flex-direction: column;
        min-width: 0;
      }

      &__name {
        font-size: 13px;
        font-weight: 600;
      }

      &__host {
        overflow: hidden;
        color: var(--color-text-muted);
        font-size: 11.5px;
        text-overflow: ellipsis;
        white-space: nowrap;
      }

      &__state {
        flex: 1;
        min-width: 0;
        color: var(--color-text-muted);
        font-size: 12px;
        text-align: right;

        &--missing {
          color: var(--color-warning);
        }
      }

      &__body {
        display: flex;
        flex-direction: column;
        gap: 10px;
        margin-bottom: 12px;
        padding: 12px 14px;
        border: 1px solid var(--color-border);
        border-radius: 9px;
        background: var(--color-bg-sunken);
      }

      &__actions {
        display: flex;
        align-items: flex-end;
        gap: var(--space-2);

        .card__hint {
          flex: 1;
        }
      }

      &__error {
        margin: 0;
        color: var(--color-danger);
      }
    }

    .warning {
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

      &__trust {
        display: flex;
        align-items: center;
        gap: var(--space-2);
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AiProviders {

  private readonly assistant = inject(AssistantStore);
  private readonly backend = inject(Backend);
  private readonly dialog = inject(Dialog);
  private readonly toasts = inject(ToastStore);
  private readonly action = new ActionState();

  protected readonly busy = this.action.busy;
  /** Welke aanbieder uitgeklapt is; één tegelijk, zodat de lijst een lijst blijft. */
  protected readonly open = signal<string | null>(null);
  /** Wat de gebruiker per aanbieder als sleutel typt; leeg zodra hij bewaard is. */
  protected readonly keys = signal<Record<string, string>>({});
  /** Of de sleutel van Claude vervangen wordt: dan staat het lege veld er in plaats van de gemaskeerde sleutel. */
  protected readonly replacing = signal(false);
  protected readonly endpoint = signal(DEFAULT_LOCAL_ENDPOINT);
  protected readonly model = signal('');
  protected readonly confirmRemote = signal(false);

  private loaded = false;

  protected readonly rows = computed<readonly ProviderRow[]>(() => {
    const status = this.assistant.status();
    const things = status?.smallThings;

    if (status === null || things === undefined) {
      return [];
    }

    const heavy = this.assistant.heavy().provider || 'claude';
    const uses = (id: string): string[] => [
      ...(heavy === id ? ['heavy work'] : []),
      ...things.functions.filter((fn) => fn.provider === id).map((fn) => USE_NAMES[fn.name] ?? fn.label.toLowerCase()),
    ];
    const named: ProviderRow[] = [
      { id: 'claude', name: 'Claude', maker: 'Anthropic', host: 'api.anthropic.com', keyUrl: ANTHROPIC_KEY_URL, connected: status.hasKey, uses: uses('claude') },
      ...things.clouds.map((cloud) => ({ id: cloud.id, name: cloud.name, maker: '', host: cloud.host, keyUrl: cloud.keyUrl, connected: cloud.hasKey, uses: uses(cloud.id) })),
    ];

    // Op naam, zodat de volgorde niets over een voorkeur zegt; het lokale model staat apart onderaan.
    named.sort((a, b) => a.name.localeCompare(b.name));

    return [...named, { id: 'local', name: 'Model on this computer', maker: '', host: things.host, keyUrl: '', connected: things.model !== '', uses: uses('local') }];
  });
  protected readonly connectedCount = computed(() => this.rows().filter((row) => row.connected).length);
  protected readonly localHasKey = computed(() => this.assistant.smallThings()?.hasKey ?? false);
  protected readonly remote = computed(() => !isLocalEndpoint(this.endpoint()));
  /** Waar de tekst heen gaat, zoals de gebruiker het typte. */
  protected readonly host = computed(() => {
    try {
      return new URL(this.endpoint().trim() === '' ? DEFAULT_LOCAL_ENDPOINT : this.endpoint().trim()).host;
    } catch {
      return this.endpoint();
    }
  });
  protected readonly canSaveLocal = computed(() => !this.busy() && this.model().trim() !== '' && (!this.remote() || this.confirmRemote()));
  protected readonly errorMessage = computed(() => {
    const error = this.action.error();

    if (error === null) {
      return null;
    }

    if (error.code === 'assistant_key_rejected') {
      const [problem] = error.detail.split(':', 1);

      return problem === 'badKey' ? 'Anthropic did not accept the key. Check that you copied all of it.' : describeProblem(problem);
    }

    return error.code === 'assistant_local_endpoint' ? `${describeError(error)} ${error.detail}` : describeError(error);
  });

  constructor() {

    // Het bewaarde lokale eindpunt vult het formulier één keer, zodra de status er is.
    effect(() => {
      const things = this.assistant.smallThings();

      if (things === null || this.loaded) {
        return;
      }

      untracked(() => {
        this.loaded = true;
        this.endpoint.set(things.endpoint);
        this.model.set(things.model);
        this.confirmRemote.set(things.remoteConfirmed);
      });
    });
  }

  protected toggle(id: string): void {

    this.open.update((current) => (current === id ? null : id));
    this.replacing.set(false);
    this.action.clear();
  }

  protected onKey(provider: string, value: string): void {

    this.keys.update((keys) => ({ ...keys, [provider]: value }));
  }

  protected async saveClaudeKey(event: Event): Promise<void> {

    event.preventDefault();

    const result = await this.action.run(() => this.assistant.saveKey(this.keys()['claude'] ?? ''));

    if (result.ok) {
      this.clearKey('claude');
      this.replacing.set(false);
      this.toasts.success('Checked and saved the key.');
    }
  }

  protected cancelReplace(): void {

    this.clearKey('claude');
    this.replacing.set(false);
  }

  protected async removeClaudeKey(): Promise<void> {

    const ok = await confirm(this.dialog, {
      title: 'Delete key?',
      message: 'Whatever you chose Claude for stops working until you connect a key again. The key itself stays valid at Anthropic.',
      confirm: 'Delete',
      danger: true,
    });

    if (ok) {
      await this.action.run(() => this.assistant.removeKey());
    }
  }

  /** Controleert en bewaart de sleutel; het veld wordt meteen leeg, de sleutel blijft in de kluis. */
  protected async saveCloudKey(provider: string): Promise<void> {

    const result = await this.action.run(() => this.assistant.saveCloudKey(provider, this.keys()[provider] ?? ''));

    if (result.ok) {
      this.clearKey(provider);
      this.toasts.success('Checked and saved the key.');
    }
  }

  protected async removeCloudKey(provider: string): Promise<void> {

    await this.action.run(() => this.assistant.saveCloudKey(provider, ''));
  }

  /** Bewaart de sleutel voor het opgeslagen eindpunt; het veld wordt meteen leeg, de sleutel blijft in de kluis. */
  protected async saveLocalKey(): Promise<void> {

    const result = await this.action.run(() => this.assistant.saveLocalKey(this.keys()['local'] ?? ''));

    if (result.ok) {
      this.clearKey('local');
    }
  }

  protected async removeLocalKey(): Promise<void> {

    await this.action.run(() => this.assistant.saveLocalKey(''));
  }

  protected onEndpoint(value: string): void {

    this.endpoint.set(value);
    // Een bevestiging hoort bij één eindpunt.
    this.confirmRemote.set(false);
  }

  protected onConfirmRemote(checked: boolean): void {

    this.confirmRemote.set(checked);
  }

  /** Bewaart eindpunt en model; wie de kleine dingen standaard doet, blijft zoals hij was. */
  protected async saveLocal(): Promise<void> {

    const provider = this.assistant.smallThings()?.provider ?? 'claude';
    const result = await this.action.run(() => this.assistant.saveSmallThings(provider, this.endpoint(), this.model(), this.confirmRemote()));

    if (result.ok) {
      this.toasts.success('Saved the model on this computer.');
    }
  }

  protected openKeyPage(url: string): void {

    void this.backend.openUrl(url).catch(() => undefined);
  }

  private clearKey(provider: string): void {

    this.keys.update((keys) => ({ ...keys, [provider]: '' }));
  }
}
