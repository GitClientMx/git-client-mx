import { ChangeDetectionStrategy, Component, computed, effect, inject, output, signal, untracked } from '@angular/core';

import { ActionState } from '../../core/state/action-state';
import { RepositoryStore } from '../../core/state/repository-store';
import { ToastStore } from '../../core/state/toast-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, ForgeAccount } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { ChangedText, InputText } from '../../shared/ui/field-events';
import { Icon } from '../../shared/ui/icon';

/** De keuzes voor de forge van een host. Leeg is: de app herkent hem zelf. */
const KINDS: { value: string; label: string }[] = [
  { value: '', label: 'Automatic' },
  { value: 'github', label: 'GitHub' },
  { value: 'gitlab', label: 'GitLab' },
  { value: 'forgejo', label: 'Forgejo or Gitea' },
];

const KIND_NAMES: Record<string, string> = {
  github: 'GitHub',
  gitlab: 'GitLab',
  forgejo: 'Forgejo or Gitea',
  bitbucket: 'Bitbucket',
  azure: 'Azure DevOps',
  none: 'Not a forge the app knows',
};

/**
 * Bij Instellingen, onder de logins: per forge-host een eigen token en, als de app de forge niet
 * zelf herkent, de keuze welke het is. Zo een token gaat voor op de logins van git en werkt ook voor
 * een SSH-remote; het wordt versleuteld bewaard op dit Windows-account en nooit teruggetoond.
 */
@Component({
  selector: 'app-forge-settings',
  imports: [InputText, ChangedText, Icon],
  template: `
    <p class="hint">
      The app asks the forge behind a remote for CI status, pull requests and more. For an HTTPS remote it uses the login git already has. Add a
      token here for an SSH remote, or to lift the limit of 60 requests per hour that GitHub sets without one. A token goes before the git
      login, is stored encrypted for this Windows account, and is never shown again.
    </p>
    <details class="more">
      <summary class="more__summary">Bitbucket and Azure DevOps always need a token</summary>
      <p class="hint">
        Bitbucket does not use the git login: add a token for bitbucket.org here. For an API token, type your Atlassian account email, a colon
        and the token. A repository or workspace access token goes in as it is.
      </p>
      <p class="hint">
        Azure DevOps does not use the git login either: add a personal access token for dev.azure.com. To list or create repositories, add it
        under dev.azure.com/your-organization.
      </p>
    </details>

    @if (accounts(); as list) {
      @if (list.length === 0) {
        <p class="hint">No hosts yet. Open a repository with a remote, or add a host below.</p>
      } @else {
        <div class="rows rows--forge rows--head" aria-hidden="true">
          <span>Host</span>
          <span>Forge</span>
          <span>Token</span>
        </div>
        <ul class="list list--rows" aria-label="Forge hosts">
          @for (account of list; track account.host) {
            <li class="list__item rows rows--forge">
              <div class="list__main">
                <span class="list__title mono">{{ account.host }}</span>
                <span class="list__meta">
                  {{ kindName(account) }} · {{ account.hasToken ? 'token stored' : 'no token' }}{{ account.inRepository ? ' · this repository' : '' }}
                </span>
              </div>
              <select
                class="field__input forge__kind"
                [attr.aria-label]="'Forge of ' + account.host"
                [disabled]="busy() || account.fixed"
                (appChange)="choose(account.host, $event)"
              >
                @for (kind of kinds; track kind.value) {
                  <option [value]="kind.value" [selected]="kind.value === selectedKind(account)">{{ kind.label }}</option>
                }
              </select>
              <div class="forge__token">
                <input
                  type="password"
                  class="field__input forge__input"
                  autocomplete="off"
                  spellcheck="false"
                  [placeholder]="account.kind === 'bitbucket' ? 'email:API token' : 'Paste a token'"
                  [attr.aria-label]="'Token for ' + account.host"
                  [value]="draft(account.host)"
                  (appInput)="type(account.host, $event)"
                />
                <button type="button" class="button button--small" [disabled]="busy() || draft(account.host) === ''" (click)="save(account.host)">
                  Save token
                </button>
                @if (account.hasToken) {
                  <button
                    type="button"
                    class="icon-button icon-button--danger"
                    title="Remove token"
                    [disabled]="busy()"
                    [attr.aria-label]="'Remove token for ' + account.host"
                    (click)="remove(account.host)"
                  >
                    <app-icon name="trash" [size]="13" />
                    <span class="visually-hidden">Remove token</span>
                  </button>
                }
              </div>
            </li>
          }
        </ul>
      }
    }

    <div class="row">
      <label class="field">
        Add a host
        <input
          id="forge-new-host"
          class="field__input"
          autocomplete="off"
          spellcheck="false"
          placeholder="git.example.org"
          [value]="newHost()"
          (appInput)="newHost.set($event)"
        />
      </label>
      <label class="field">
        Forge
        <select class="field__input" [disabled]="busy()" (appChange)="newKind.set($event)">
          @for (kind of kinds; track kind.value) {
            <option [value]="kind.value" [selected]="kind.value === newKind()">{{ kind.label }}</option>
          }
        </select>
      </label>
      <label class="field">
        Token (optional)
        <input
          id="forge-new-token"
          type="password"
          class="field__input"
          autocomplete="off"
          spellcheck="false"
          [value]="newToken()"
          (appInput)="newToken.set($event)"
        />
      </label>
      <button type="button" class="button" [disabled]="busy() || newHost().trim() === '' || (newKind() === '' && newToken() === '')" (click)="add()">
        Add host
      </button>
    </div>

    <p aria-live="polite">
      @if (errorMessage(); as message) {
        <span class="error" role="alert">{{ message }}</span>
      }
    </p>
  `,
  styleUrl: './credentials.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ForgeSettings {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly toasts = inject(ToastStore);

  protected readonly kinds = KINDS;

  protected readonly accounts = signal<ForgeAccount[] | null>(null);
  /** Hoeveel hosts er zijn en hoeveel met een token, voor de tegel boven de pagina. */
  readonly tokens = output<{ withToken: number; total: number }>();
  private readonly action = new ActionState();
  /** Waarom de lijst niet te laden was; los van de fout van een actie, want laden loopt ook buiten een actie. */
  private readonly loadError = signal<AppError | null>(null);

  protected readonly busy = this.action.busy;
  protected readonly error = computed(() => this.action.error() ?? this.loadError());
  protected readonly errorMessage = errorText(this.error, true);
  protected readonly newHost = signal('');
  protected readonly newKind = signal('');
  protected readonly newToken = signal('');
  /** Wat de gebruiker per host typte, nog niet bewaard. */
  private readonly drafts = signal<Record<string, string>>({});

  constructor() {

    // Bij een andere repository opnieuw: de lijst begint met de host van zijn remote.
    effect(() => {
      const root = this.repositories.repository()?.root ?? '';

      untracked(() => void this.load(root));
    });

    effect(() => {
      const accounts = this.accounts();

      if (accounts !== null) {
        this.tokens.emit({ withToken: accounts.filter((account) => account.hasToken).length, total: accounts.length });
      }
    });
  }

  protected kindName(account: ForgeAccount): string {

    return KIND_NAMES[account.kind] ?? 'Not recognised yet';
  }

  /** Wat de keuze toont: de forge van de host; "none" en niet herkend staan op Automatic. */
  protected selectedKind(account: ForgeAccount): string {

    return KINDS.some((kind) => kind.value === account.kind) ? account.kind : '';
  }

  protected draft(host: string): string {

    return this.drafts()[host] ?? '';
  }

  protected type(host: string, token: string): void {

    this.drafts.update((drafts) => ({ ...drafts, [host]: token }));
  }

  protected async choose(host: string, kind: string): Promise<void> {

    await this.act(() => this.backend.chooseForge(host, kind));
  }

  protected async save(host: string): Promise<void> {

    const token = this.draft(host);

    if (await this.act(() => this.backend.setForgeToken(host, token))) {
      this.type(host, '');
    }
  }

  protected async remove(host: string): Promise<void> {

    await this.act(() => this.backend.setForgeToken(host, ''));
  }

  protected async add(): Promise<void> {

    const host = this.newHost().trim();
    const kind = this.newKind();
    const token = this.newToken();

    const ok = await this.act(async () => {
      if (kind !== '') {
        await this.backend.chooseForge(host, kind);
      }

      if (token !== '') {
        await this.backend.setForgeToken(host, token);
      }
    });

    if (ok) {
      this.newHost.set('');
      this.newKind.set('');
      this.newToken.set('');
    }
  }

  private async act(task: () => Promise<void>): Promise<boolean> {

    this.loadError.set(null);

    const result = await this.action.run(async () => {
      await task();
      await this.load(this.repositories.repository()?.root ?? '');
      this.toasts.success('Saved the forge tokens.');
    });

    return result.ok;
  }

  private async load(root: string): Promise<void> {

    try {
      this.accounts.set(await this.backend.forgeAccounts(root));
    } catch (error) {
      this.loadError.set(toAppError(error));
    }
  }
}
