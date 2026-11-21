import { ChangeDetectionStrategy, Component, computed, effect, inject, signal, untracked } from '@angular/core';

import { AssistantStore } from '../../core/state/assistant-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { describeError } from '../../core/wails/error-messages';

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
 * Bij Instellingen, tabblad Claude: wie de kleine dingen doet (nu het commitbericht). Claude is de standaard;
 * een lokaal model (Ollama, llama.cpp-server, LM Studio) houdt de code op deze computer. Een eindpunt dat niet
 * op deze computer staat, vraagt een uitdrukkelijke bevestiging.
 */
@Component({
  selector: 'app-small-things-settings',
  template: `
    <h3 class="small__title">Small things</h3>
    <p class="small__intro">
      Writing a commit message is small work. You can let a model on this computer do it, so the diff does not leave it. Heavy work (resolving
      conflicts, review, questions) always goes to Claude.
    </p>

    <fieldset class="small__choice" [disabled]="busy()">
      <legend class="small__legend">Commit messages are written by</legend>
      <label><input type="radio" name="small-provider" value="claude" [checked]="provider() === 'claude'" (change)="provider.set('claude')" /> Claude</label>
      <label><input type="radio" name="small-provider" value="local" [checked]="provider() === 'local'" (change)="provider.set('local')" /> A local model</label>
    </fieldset>

    @if (provider() === 'local') {
      <div class="small__fields">
        <label class="small__field">
          Endpoint
          <input class="mono" type="text" spellcheck="false" [value]="endpoint()" [disabled]="busy()" (input)="onEndpoint($event)" />
        </label>
        <label class="small__field">
          Model name
          <input class="mono" type="text" spellcheck="false" placeholder="qwen2.5-coder" [value]="model()" [disabled]="busy()" (input)="onModel($event)" />
        </label>
      </div>

      <p class="small__hint">
        The endpoint must speak the OpenAI format (POST /v1/chat/completions), as Ollama, llama.cpp-server and LM Studio do. Redirects are never
        followed and the Claude key is never sent.
      </p>

      @if (remote()) {
        <div class="small__warning" role="alert">
          <p>
            <strong>This address is not on this computer.</strong> The staged diff and the commit subjects would be sent to
            <span class="mono">{{ host() }}</span>, to another machine, and the app cannot tell who runs it.
          </p>
          <label>
            <input type="checkbox" [checked]="confirmRemote()" [disabled]="busy()" (change)="onConfirmRemote($event)" />
            I understand, and I trust <span class="mono">{{ host() }}</span> with my code
          </label>
        </div>
      }

      <p class="small__note">
        A small local model often writes worse messages than Claude. Every suggestion says which model wrote it, so you can check it.
      </p>
    }

    <p class="small__destination" [class.small__destination--remote]="provider() === 'local' && remote()" aria-live="polite">
      @if (provider() === 'local') {
        Where the text goes: <span class="mono">{{ host() }}</span> ({{ remote() ? 'another machine' : 'this computer' }}).
      } @else {
        Where the text goes: api.anthropic.com (Claude).
      }
    </p>

    <div class="small__actions">
      <button type="button" class="button button--small" [disabled]="!canSave()" (click)="save()">{{ busy() ? 'Saving…' : 'Save' }}</button>
      @if (saved()) {
        <span class="small__hint" aria-live="polite">Saved.</span>
      }
    </div>

    @if (errorMessage(); as message) {
      <p class="small__error" role="alert">{{ message }}</p>
    }
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
    }

    .small__title {
      margin: var(--space-3) 0 0;
    }

    .small__choice {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
      border: 0;
      padding: 0;
    }

    .small__fields {
      display: flex;
      flex-wrap: wrap;
      gap: var(--space-3);
    }

    .small__field {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
    }

    .small__intro,
    .small__hint,
    .small__note {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    .small__warning {
      padding: var(--space-2) var(--space-3);
      border: 1px solid var(--color-warning);
      border-radius: var(--radius-sm);
    }

    .small__destination--remote {
      color: var(--color-warning);
    }

    .small__error {
      color: var(--color-danger);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SmallThingsSettings {

  private readonly assistant = inject(AssistantStore);

  protected readonly provider = signal('claude');
  protected readonly endpoint = signal(DEFAULT_LOCAL_ENDPOINT);
  protected readonly model = signal('');
  protected readonly confirmRemote = signal(false);
  protected readonly busy = signal(false);
  protected readonly saved = signal(false);
  protected readonly error = signal<AppError | null>(null);

  private loaded = false;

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

    return this.provider() !== 'local' || (this.model().trim() !== '' && (!this.remote() || this.confirmRemote()));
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
        this.endpoint.set(things.endpoint);
        this.model.set(things.model);
        this.confirmRemote.set(things.remoteConfirmed);
      });
    });
  }

  protected onEndpoint(event: Event): void {

    this.endpoint.set((event.target as HTMLInputElement).value);
    // Een bevestiging hoort bij één eindpunt.
    this.confirmRemote.set(false);
    this.saved.set(false);
  }

  protected onModel(event: Event): void {

    this.model.set((event.target as HTMLInputElement).value);
    this.saved.set(false);
  }

  protected onConfirmRemote(event: Event): void {

    this.confirmRemote.set((event.target as HTMLInputElement).checked);
    this.saved.set(false);
  }

  protected async save(): Promise<void> {

    this.busy.set(true);
    this.saved.set(false);
    this.error.set(null);

    try {
      await this.assistant.saveSmallThings(this.provider(), this.endpoint(), this.model(), this.confirmRemote());
      this.saved.set(true);
    } catch (error) {
      this.error.set(toAppError(error));
    } finally {
      this.busy.set(false);
    }
  }
}
