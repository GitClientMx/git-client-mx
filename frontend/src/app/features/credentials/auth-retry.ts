import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, input, signal } from '@angular/core';
import { Router } from '@angular/router';

import { ActionState } from '../../core/state/action-state';
import { SyncStore } from '../../core/state/sync-store';
import { AppError } from '../../core/wails/app-error';
import { Backend } from '../../core/wails/backend';
import { describeError, remoteHost } from '../../core/wails/error-messages';
import { confirm } from '../../shared/ui/confirm-dialog';
import { loginUser } from './credential-text';

/**
 * De knop bij de fout "de remote weigerde de login". Bij HTTPS: de opgeslagen login vergeten en
 * de fetch, pull of push opnieuw doen, zodat git opnieuw om een login vraagt (bijvoorbeeld van een
 * ander account). Bij SSH: naar de sleutels bij Instellingen.
 */
@Component({
  selector: 'app-auth-retry',
  template: `
    @if (kind() === 'https') {
      <button
        type="button"
        class="button button--small button--primary"
        title="Forgets the saved login for this host and tries again, so git asks you to sign in"
        [disabled]="busy() || sync.busy()"
        (click)="signInAgain()"
      >
        Sign in again
      </button>
    } @else if (kind() === 'ssh') {
      <button type="button" class="button button--small" (click)="openSettings('ssh-keys')">SSH keys</button>
    } @else if (kind() === 'other') {
      <button type="button" class="button button--small" (click)="openSettings('credentials')">Credentials</button>
    }
    @if (failure(); as message) {
      <span class="auth-retry__error" role="alert">{{ message }}</span>
    }
  `,
  styles: `
    :host {
      display: contents;
    }

    .auth-retry__error {
      align-self: center;
      color: var(--color-danger);
      font-size: var(--font-size-sm);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AuthRetry {

  private readonly backend = inject(Backend);
  private readonly dialog = inject(Dialog);
  private readonly router = inject(Router);
  protected readonly sync = inject(SyncStore);

  readonly error = input<AppError | null>(null);

  private readonly action = new ActionState();

  protected readonly busy = this.action.busy;
  protected readonly failure = signal<string | null>(null);

  /** Welke knop: aanmelden bij HTTPS, de sleutels bij SSH, of de instellingen als git de remote niet noemde. */
  protected readonly kind = computed(() => {
    const error = this.error();

    if (error?.code !== 'auth_failed') {
      return null;
    }

    if (/^https?:\/\//i.test(error.remote)) {
      return 'https';
    }

    return error.remote === '' ? 'other' : 'ssh';
  });

  protected async signInAgain(): Promise<void> {

    const remote = this.error()?.remote ?? '';
    const host = remoteHost(remote);
    const users = await this.storedUsers(remote, host);
    const ok = await confirm(this.dialog, {
      title: `Sign in to ${host} again?`,
      message:
        (users.length > 0 ? `The app forgets the saved login (${users.join(', ')}) and tries again. ` : 'The app tries again. ') +
        'Git then asks you to sign in, so you can use another account or a new token.',
      confirm: 'Sign in again',
    });

    if (!ok) {
      return;
    }

    this.failure.set(null);

    const result = await this.action.run(() => this.backend.forgetLogin(remote), {
      report: (error) => {
        this.failure.set(describeError(error));

        return false;
      },
    });

    if (!result.ok) {
      return;
    }

    await this.sync.retry();
  }

  protected openSettings(section: string): void {

    void this.router.navigate(['/settings'], { queryParams: { section } });
  }

  /**
   * Wie er voor de host is opgeslagen; met een gebruiker in de URL alleen die. Hoofdletters tellen niet, net als bij Forget; de
   * host is aan beide kanten al genormaliseerd (kleine letters, zonder standaardpoort). Leeg als de lijst niet te lezen is.
   */
  private async storedUsers(remote: string, host: string): Promise<string[]> {

    try {
      const user = decodeURIComponent(new URL(remote).username).toLowerCase();
      const logins = (await this.backend.logins()).logins.filter(
        (login) => login.host === host.toLowerCase() && (user === '' || login.username.toLowerCase() === user),
      );

      return logins.map((login) => loginUser(login));
    } catch {
      return [];
    }
  }
}
