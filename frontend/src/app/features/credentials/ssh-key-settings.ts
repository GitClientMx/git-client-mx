import { Clipboard } from '@angular/cdk/clipboard';
import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, effect, inject, output, signal } from '@angular/core';

import { CopiedFlag } from '../../shared/ui/copied-flag';
import { ActionState } from '../../core/state/action-state';
import { ToastStore } from '../../core/state/toast-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, SSHKey, SSHKeys } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { confirm } from '../../shared/ui/confirm-dialog';
import { Icon } from '../../shared/ui/icon';
import { openSshKeyDialog } from './ssh-key-dialog';

/** Hoe lang "Copied" blijft staan. */
const COPIED_DURATION = 2000;

/**
 * Bij Instellingen: de SSH-sleutels in ~/.ssh, met de publieke sleutel kopiëren, een nieuwe maken
 * en een sleutel naar de prullenbak.
 */
@Component({
  selector: 'app-ssh-key-settings',
  imports: [Icon],
  template: `
    @if (keys(); as current) {
      <div class="head">
        <p class="hint head__text">
          For remotes such as git&#64;github.com:team/repo.git. The keys are in <span class="mono">{{ current.dir }}</span>.
        </p>
        <button type="button" class="button button--small" [disabled]="busy()" (click)="create()">
          <app-icon name="plus" [size]="12" />
          New key…
        </button>
      </div>
      @if (current.keys.length === 0) {
        <p class="hint">You have no SSH keys yet.</p>
      } @else {
        <ul class="list" aria-label="SSH keys">
          @for (key of current.keys; track key.name) {
            <li class="list__item">
              <div class="list__main">
                <span class="list__title">
                  <span class="mono">{{ key.name }}</span>
                  <span class="tag">{{ typeLabel(key) }}</span>
                  @if (key.encrypted) {
                    <span class="tag">passphrase</span>
                  }
                </span>
                <span class="list__meta mono">{{ key.fingerprint }}</span>
                <span class="list__meta">{{ usage(key) }}{{ key.comment ? ' · ' + key.comment : '' }}</span>
                @if (!key.hasPrivate) {
                  <span class="list__warning">The private key is missing, so ssh cannot sign in with this key.</span>
                }
              </div>
              <div class="list__actions">
                <button type="button" class="button button--small" [attr.aria-label]="'Copy public key of ' + key.name" (click)="copy(key)">
                  <app-icon [name]="copied() === key.name ? 'check' : 'copy'" [size]="12" />
                  {{ copied() === key.name ? 'Copied' : 'Copy public key' }}
                </button>
                <button type="button" class="icon-button icon-button--danger" [disabled]="busy()" [attr.aria-label]="'Remove ' + key.name" title="Remove" (click)="remove(key)">
                  <app-icon name="trash" [size]="13" />
                </button>
              </div>
            </li>
          }
        </ul>
      }

      <p class="hint">Add the public key to your account at the host. Git asks for a passphrase in the app when it needs one.</p>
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
export class SshKeySettings {

  private readonly backend = inject(Backend);
  private readonly dialog = inject(Dialog);
  private readonly clipboard = inject(Clipboard);

  protected readonly keys = signal<SSHKeys | null>(null);
  /** Hoeveel sleutels er zijn, voor de tegel boven de pagina. */
  readonly count = output<number>();
  /** Weghalen dat mislukt, komt als toast; hier staat alleen waarom de lijst niet laadde. */
  private readonly action = ActionState.toasting(inject(ToastStore));
  /** Waarom de lijst niet te lezen was; die leest ná het verwijderen en vervangt dan de fout daarvan. */
  private readonly loadError = signal<AppError | null>(null);

  protected readonly busy = this.action.busy;
  protected readonly error = this.loadError.asReadonly();
  private readonly feedback = new CopiedFlag<string>(COPIED_DURATION);
  protected readonly copied = this.feedback.key;

  protected readonly errorMessage = errorText(this.error, true);

  constructor() {

    void this.load();

    effect(() => {
      const keys = this.keys();

      if (keys !== null) {
        this.count.emit(keys.keys.length);
      }
    });
  }

  protected typeLabel(key: SSHKey): string {

    return keyTypeLabel(key);
  }

  protected usage(key: SSHKey): string {

    if (key.hosts.length > 0) {
      return `For ${key.hosts.join(', ')}`;
    }

    return key.default ? 'ssh tries it for every host' : 'Not used until ~/.ssh/config names it for a host';
  }

  protected copy(key: SSHKey): void {

    if (this.clipboard.copy(key.publicKey)) {
      this.feedback.show(key.name);
    }
  }

  protected async create(): Promise<void> {

    const existing = this.keys()?.keys.map((key) => key.name) ?? [];
    let email = '';

    try {
      email = (await this.backend.identity('')).global.email;
    } catch {
      // Zonder adres is het commentaar gewoon leeg.
    }

    const key = await openSshKeyDialog(this.dialog, { existing, email });

    if (key !== null) {
      await this.load();
    }
  }

  protected async remove(key: SSHKey): Promise<void> {

    const ok = await confirm(this.dialog, {
      title: `Move ${key.name} to the Recycle Bin?`,
      message:
        'Hosts that only know this key no longer let you in over SSH. You can restore both files from the Recycle Bin, as long as it has ' +
        'not been emptied.',
      confirm: 'Move to Recycle Bin',
      danger: true,
    });

    if (!ok) {
      return;
    }

    this.loadError.set(null);

    await this.action.run(() => this.backend.removeSshKey(key.name), { after: () => this.load() });
  }

  private async load(): Promise<void> {

    try {
      this.keys.set(await this.backend.sshKeys());
    } catch (error) {
      this.loadError.set(toAppError(error));
    }
  }
}

/**
 * Het type van een sleutel in woorden: "Ed25519", "RSA 4096", "ECDSA 256".
 */
export function keyTypeLabel(key: Pick<SSHKey, 'type' | 'bits'>): string {

  const security = key.type.startsWith('sk-') ? ' (security key)' : '';

  if (key.type.includes('ed25519')) {
    return `Ed25519${security}`;
  }

  if (key.type.includes('ecdsa')) {
    return `ECDSA${key.bits > 0 ? ` ${key.bits}` : ''}${security}`;
  }

  if (key.type === 'ssh-rsa') {
    return `RSA ${key.bits}`;
  }

  return key.type === 'ssh-dss' ? 'DSA' : key.type;
}
