import { Dialog } from '@angular/cdk/dialog';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, effect, inject, output, signal } from '@angular/core';

import { ActionState } from '../../core/state/action-state';
import { ToastStore } from '../../core/state/toast-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, Login, LoginProblem, Logins } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { confirm } from '../../shared/ui/confirm-dialog';
import { Icon } from '../../shared/ui/icon';
import { loginUser } from './credential-text';
import { openLoginDialog } from './login-dialog';

/**
 * Bij Instellingen: de logins voor HTTPS-remotes die git's credential helper bewaart, met
 * toevoegen (aanmelden of een token) en verwijderen.
 */
@Component({
  selector: 'app-login-settings',
  imports: [DatePipe, Icon],
  template: `
    @if (logins(); as current) {
      <div class="head">
        <p class="hint head__text">{{ helperText() }}</p>
        <button type="button" class="button button--small" [disabled]="busy()" (click)="add()">
          <app-icon name="plus" [size]="12" />
          Add login…
        </button>
      </div>

      @if (current.outdated) {
        <p class="notice notice--danger" role="status">
          Your git ({{ current.gitVersion }}) is missing security fixes for logins (CVE-2024-52006 or CVE-2025-48386): a crafted address
          could make the credential helper hand a password to another server. Update git; with Git for Windows: git update-git-for-windows
        </p>
      }

      @if (problemText(); as problem) {
        <p class="notice">{{ problem }}</p>
      } @else if (current.logins.length === 0) {
        <p class="hint">No logins stored yet. Git asks for one the first time you fetch or push over HTTPS, or add one here.</p>
      } @else {
        <div class="rows rows--logins rows--head" aria-hidden="true">
          <span>Address</span>
          <span>Account</span>
          <span class="rows__right">Saved</span>
          <span></span>
        </div>
        <ul class="list list--rows" aria-label="Stored logins">
          @for (login of current.logins; track login.id) {
            <li class="list__item rows rows--logins">
              <span class="list__title mono" [title]="login.url">{{ login.url }}</span>
              <span class="list__meta" [title]="user(login)">{{ user(login) }}</span>
              <span class="list__meta rows__right">{{ login.updated | date: 'd MMM y' }}</span>
              <button type="button" class="icon-button icon-button--danger" [disabled]="busy()" [attr.aria-label]="'Remove login for ' + login.url" title="Remove" (click)="remove(login)">
                <app-icon name="close" [size]="12" />
              </button>
            </li>
          }
        </ul>
      }
    } @else if (!errorMessage()) {
      <p class="hint">Loading…</p>
    }

    @if (errorMessage(); as message) {
      <p class="error" role="alert">{{ message }}</p>
    }
  `,
  styleUrl: './credentials.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class LoginSettings {

  private readonly backend = inject(Backend);
  private readonly dialog = inject(Dialog);

  protected readonly logins = signal<Logins | null>(null);
  /** Hoeveel logins er zijn, voor de tegel boven de pagina. */
  readonly count = output<number>();
  /** Weghalen dat mislukt, komt als toast; hier staat alleen waarom de lijst niet laadde. */
  private readonly action = ActionState.toasting(inject(ToastStore));
  /** Waarom de lijst niet te lezen was; die leest ná het verwijderen en vervangt dan de fout daarvan. */
  private readonly loadError = signal<AppError | null>(null);

  protected readonly busy = this.action.busy;
  protected readonly error = this.loadError.asReadonly();

  protected readonly errorMessage = errorText(this.error, true);
  protected readonly helperText = computed(() => {
    const logins = this.logins();

    if (logins === null || logins.helpers.length === 0) {
      return 'Git uses these logins for HTTPS remotes, such as https://github.com/team/repo.git. SSH remotes use the keys below.';
    }

    const helper = logins.manager ? 'Git Credential Manager' : `The credential helper "${logins.helpers.join('", "')}"`;
    const where = logins.problem === LoginProblem.LoginProblemNone ? ' keeps them in Windows Credential Manager' : ' keeps them';

    return `Git uses these logins for HTTPS remotes; SSH remotes use the keys below. ${helper}${where}, and the app stores none itself.`;
  });
  /** Waarom de lijst niet te tonen is; `null` als dat wel kan. */
  protected readonly problemText = computed(() => {
    switch (this.logins()?.problem) {
      case LoginProblem.LoginProblemNoHelper:
        return 'Git has no credential helper, so it asks for your password every time and remembers nothing. Git for Windows comes with ' +
          'Git Credential Manager; turn it on with: git config --global credential.helper manager';
      case LoginProblem.LoginProblemOtherHelper:
        return 'Your credential helper keeps logins somewhere other than Windows Credential Manager, so the app cannot list them. Adding a login ' +
          'still works.';
      case LoginProblem.LoginProblemUnsupported:
        return 'Listing stored logins needs Windows Credential Manager. Adding a login still works.';
      default:
        return null;
    }
  });

  constructor() {

    void this.load();

    effect(() => {
      const logins = this.logins();

      if (logins !== null) {
        this.count.emit(logins.logins.length);
      }
    });
  }

  protected user(login: Login): string {

    return loginUser(login);
  }

  protected async add(): Promise<void> {

    const saved = await openLoginDialog(this.dialog, { manager: this.logins()?.manager ?? false });

    if (saved !== null) {
      await this.load();
    }
  }

  protected async remove(login: Login): Promise<void> {

    const ok = await confirm(this.dialog, {
      title: `Remove login for ${login.host}?`,
      message:
        `${this.user(login)} is removed from Windows Credential Manager. The next time git needs it for ${login.url}, it asks you to sign in ` +
        'again. The password or token itself stays valid at the host.',
      confirm: 'Remove',
      danger: true,
    });

    if (!ok) {
      return;
    }

    this.loadError.set(null);

    await this.action.run(() => this.backend.removeLogin(login.id), { after: () => this.load() });
  }

  private async load(): Promise<void> {

    try {
      this.logins.set(await this.backend.logins());
    } catch (error) {
      this.loadError.set(toAppError(error));
    }
  }
}
