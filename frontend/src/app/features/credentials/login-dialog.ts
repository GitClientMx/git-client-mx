import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, signal } from '@angular/core';

import { ActionState } from '../../core/state/action-state';
import { Backend, Operation } from '../../core/wails/backend';
import { describeErrorDetailed } from '../../core/wails/error-messages';
import { openDialog } from '../../shared/ui/open-dialog';
import { InputText } from '../../shared/ui/field-events';
import { SecretInput } from '../../shared/ui/secret-input';

/** Wat de dialoog voor een login nodig heeft. */
export interface LoginDialogData {
  /** Of de Git Credential Manager de helper is: die kan in de browser aanmelden. */
  manager: boolean;
  /** Een host om mee te beginnen, zoals na een geweigerde login. */
  url?: string;
}

/**
 * Een login toevoegen: met een wachtwoord of token meteen bewaren, of zonder laten aanmelden zoals
 * git dat bij een fetch doet. Bij de Git Credential Manager opent die dan zijn eigen venster.
 */
@Component({
  selector: 'app-login-dialog',
  imports: [InputText, SecretInput],
  template: `
    <form class="dialog" (submit)="submit($event)">
      <h2 id="login-title" class="dialog__title">Add login</h2>

      <label class="field">
        Address
        <input
          class="field__input mono"
          autocomplete="off"
          spellcheck="false"
          placeholder="https://github.com"
          cdkFocusInitial
          [value]="url()"
          [disabled]="busy()"
          (appInput)="url.set($event)"
        />
      </label>
      <label class="field">
        <span>Username @if (secret() === '') {<span class="field__optional">(optional)</span>}</span>
        <input class="field__input" autocomplete="off" spellcheck="false" [value]="username()" [disabled]="busy()" (appInput)="username.set($event)" />
      </label>
      <label class="field">
        <span>Password or token <span class="field__optional">(optional)</span></span>
        <input appSecret class="field__input" [value]="secret()" [disabled]="busy()" (appInput)="secret.set($event)" />
      </label>

      <p class="dialog__hint">
        @if (secret() !== '') {
          The login is stored by git's credential helper{{ data.manager ? ', in Windows Credential Manager' : '' }}. With two-factor
          authentication, use a personal access token instead of your password.
        } @else if (data.manager) {
          Without a password, Git Credential Manager signs you in: it opens its own window, for most hosts to sign in with your browser.
        } @else {
          Without a password, git asks for the login, like it does when you fetch.
        }
      </p>

      @if (busy() && secret() === '') {
        <p class="dialog__waiting" aria-live="polite">Waiting for you to finish signing in…</p>
      }
      @if (errorMessage(); as message) {
        <p class="dialog__error" role="alert">{{ message }}</p>
      }

      <div class="dialog__actions">
        <button type="button" class="button" (click)="cancel()">Cancel</button>
        <button type="submit" class="button button--primary" [disabled]="busy() || !valid()">{{ secret() === '' ? 'Sign in' : 'Save' }}</button>
      </div>
    </form>
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class LoginDialog {

  private readonly backend = inject(Backend);
  protected readonly data = inject<LoginDialogData>(DIALOG_DATA);
  private readonly ref = inject<DialogRef<string | null>>(DialogRef);

  protected readonly url = signal(this.data.url ?? '');
  protected readonly username = signal('');
  protected readonly secret = signal('');
  private readonly action = new ActionState();

  protected readonly busy = this.action.busy;
  protected readonly error = this.action.error;

  protected readonly valid = computed(() => this.url().trim() !== '' && (this.secret() === '' || this.username().trim() !== ''));
  protected readonly errorMessage = computed(() => {
    const error = this.error();

    if (error === null) {
      return null;
    }

    if (error.code === 'aborted') {
      return 'Signing in was canceled; nothing was stored.';
    }

    return describeErrorDetailed(error);
  });

  private running: Operation<string> | null = null;

  constructor() {

    // Escape of klikken naast de dialoog: een lopende aanmelding stopt dan ook.
    inject(DestroyRef).onDestroy(() => this.running?.cancel());
  }


  protected async submit(event: Event): Promise<void> {

    event.preventDefault();

    if (!this.valid() || this.busy()) {
      return;
    }

    await this.action.run(
      async () => {
        try {
          if (this.secret() === '') {
            this.running = this.backend.signIn(this.url().trim(), this.username().trim());
            this.ref.close(await this.running.result);
          } else {
            await this.backend.saveLogin(this.url().trim(), this.username().trim(), this.secret());
            this.ref.close(this.username().trim());
          }
        } finally {
          this.running = null;
        }
      },
      // Zelf annuleren sluit de dialoog al; dan valt er niets te melden.
      { report: (error) => error.code !== 'cancelled' },
    );
  }

  protected cancel(): void {

    this.running?.cancel();
    this.ref.close(null);
  }
}

/**
 * Toont de dialoog voor een login.
 *
 * @returns de gebruikersnaam van de bewaarde login, of `null` als er niets bewaard is.
 */
export async function openLoginDialog(dialog: Dialog, data: LoginDialogData): Promise<string | null> {

  return (await openDialog<string | null, LoginDialogData>(dialog, LoginDialog, { data, ariaLabelledBy: 'login-title' })) ?? null;
}
