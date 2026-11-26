import { ChangeDetectionStrategy, Component, computed, effect, inject, signal, untracked } from '@angular/core';

import { ActionState } from '../../core/state/action-state';
import { RepositoryStore } from '../../core/state/repository-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, IdentityInfo, IdentityScope } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { scopeText, validEmail } from './credential-text';
import { inputValue } from '../../shared/format';

/**
 * Bij Instellingen: de naam en het e-mailadres in commits, globaal en eventueel anders in de
 * repository die open is.
 */
@Component({
  selector: 'app-identity-settings',
  template: `
    <p class="hint">
      Every commit records a name and an email address. GitHub, Codeberg and other hosts link your commits to your account by the email
      address.
    </p>

    @if (info(); as current) {
      @if (current.effective.name === '' || current.effective.email === '') {
        <p class="notice" role="status">Git does not have a name and email address yet, so committing fails until you set them.</p>
      }

      <form class="row" aria-label="Global identity" (submit)="saveGlobal($event)">
        <label class="field">
          Name
          <input class="field__input" autocomplete="name" spellcheck="false" [value]="name()" [disabled]="busy()" (input)="name.set(value($event))" />
        </label>
        <label class="field">
          Email address
          <input
            class="field__input"
            type="email"
            autocomplete="email"
            spellcheck="false"
            [value]="email()"
            [attr.aria-invalid]="email() !== '' && !validEmail(email())"
            [disabled]="busy()"
            (input)="email.set(value($event))"
          />
        </label>
        <button type="submit" class="button button--primary" [disabled]="busy() || !globalDirty() || !globalValid()">Save</button>
      </form>
      <p class="hint">For all repositories, in your global git config.</p>

      @if (repositories.repository(); as repository) {
        <h3 class="subtitle">In {{ repository.name }}</h3>
        <label class="check">
          <input type="checkbox" [checked]="own()" [disabled]="busy()" (change)="onOwn($event)" />
          Use a different name and email address in this repository
        </label>

        @if (own()) {
          <form class="row" aria-label="Identity in this repository" (submit)="saveLocal($event)">
            <label class="field">
              Name
              <input class="field__input" spellcheck="false" [value]="localName()" [disabled]="busy()" (input)="localName.set(value($event))" />
            </label>
            <label class="field">
              Email address
              <input
                class="field__input"
                type="email"
                spellcheck="false"
                [value]="localEmail()"
                [attr.aria-invalid]="localEmail() !== '' && !validEmail(localEmail())"
                [disabled]="busy()"
                (input)="localEmail.set(value($event))"
              />
            </label>
            <button type="submit" class="button button--primary" [disabled]="busy() || !localDirty() || !localValid()">Save</button>
          </form>
        }

        @if (current.effective.name !== '' && current.effective.email !== '') {
          <p class="hint">
            Commits in {{ repository.name }} get <strong>{{ current.effective.name }} &lt;{{ current.effective.email }}&gt;</strong>, from
            {{ source() }}.
          </p>
        }
      }

      <p aria-live="polite">
        @if (errorMessage(); as message) {
          <span class="error">{{ message }}</span>
        } @else if (saved()) {
          <span class="saved">Saved.</span>
        }
      </p>
    } @else if (errorMessage(); as message) {
      <p class="error" role="alert">{{ message }}</p>
    } @else {
      <p class="hint">Loading…</p>
    }
  `,
  styleUrl: './credentials.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class IdentitySettings {

  private readonly backend = inject(Backend);
  protected readonly repositories = inject(RepositoryStore);
  protected readonly validEmail = validEmail;

  protected readonly info = signal<IdentityInfo | null>(null);
  protected readonly name = signal('');
  protected readonly email = signal('');
  /** Of de repository een eigen naam en adres heeft (of krijgt). */
  protected readonly own = signal(false);
  protected readonly localName = signal('');
  protected readonly localEmail = signal('');
  private readonly action = new ActionState();
  /** Waarom lezen niet lukte; los van de fout van opslaan, want lezen loopt buiten een actie. */
  private readonly loadError = signal<AppError | null>(null);

  protected readonly busy = this.action.busy;
  protected readonly error = computed(() => this.action.error() ?? this.loadError());
  protected readonly saved = signal(false);

  protected readonly errorMessage = errorText(this.error, true);
  protected readonly globalValid = computed(() => this.name().trim() !== '' && validEmail(this.email()));
  protected readonly globalDirty = computed(() => {
    const global = this.info()?.global;

    return global !== undefined && (global.name !== this.name().trim() || global.email !== this.email().trim());
  });
  protected readonly localValid = computed(() => this.localName().trim() !== '' && validEmail(this.localEmail()));
  protected readonly localDirty = computed(() => {
    const local = this.info()?.local;

    return local !== undefined && (local.name !== this.localName().trim() || local.email !== this.localEmail().trim());
  });
  /** Waar de identiteit in de repository vandaan komt. */
  protected readonly source = computed(() => scopeText(this.info()?.nameScope ?? ''));

  constructor() {

    // Bij een andere repository (of geen) opnieuw lezen.
    effect(() => {
      const root = this.repositories.repository()?.root ?? '';

      untracked(() => void this.load(root));
    });
  }

  protected readonly value = inputValue;

  protected async saveGlobal(event: Event): Promise<void> {

    event.preventDefault();

    if (this.globalValid()) {
      await this.save(IdentityScope.IdentityGlobal, this.name(), this.email());
    }
  }

  protected async saveLocal(event: Event): Promise<void> {

    event.preventDefault();

    if (this.localValid()) {
      await this.save(IdentityScope.IdentityLocal, this.localName(), this.localEmail());
    }
  }

  /** Aanzetten toont de velden; uitzetten haalt een eigen identiteit meteen weg, zodat de globale weer geldt. */
  protected async onOwn(event: Event): Promise<void> {

    const checked = (event.target as HTMLInputElement).checked;
    const info = this.info();

    this.own.set(checked);

    if (checked && info !== null && info.local.name === '' && info.local.email === '') {
      this.localName.set(info.effective.name);
      this.localEmail.set(info.effective.email);
    }

    if (!checked && info !== null && (info.local.name !== '' || info.local.email !== '')) {
      await this.save(IdentityScope.IdentityLocal, '', '');
    }
  }

  private async load(root: string): Promise<void> {

    this.loadError.set(null);
    this.action.clear();
    this.saved.set(false);

    try {
      this.apply(await this.backend.identity(root));
    } catch (error) {
      this.loadError.set(toAppError(error));
    }
  }

  private async save(scope: IdentityScope, name: string, email: string): Promise<void> {

    const root = this.repositories.repository()?.root ?? '';

    this.loadError.set(null);
    this.saved.set(false);

    await this.action.run(async () => {
      // Na een globale wijziging ook de repository opnieuw lezen: wat daar geldt, kan mee veranderen.
      await this.backend.setIdentity(root, scope, name.trim(), email.trim());
      this.apply(await this.backend.identity(root));
      this.saved.set(true);
    });
  }

  private apply(info: IdentityInfo): void {

    this.info.set(info);
    this.name.set(info.global.name);
    this.email.set(info.global.email);
    this.own.set(info.local.name !== '' || info.local.email !== '');
    this.localName.set(info.local.name);
    this.localEmail.set(info.local.email);
  }
}
