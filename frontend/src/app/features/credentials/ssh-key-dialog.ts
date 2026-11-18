import { Clipboard } from '@angular/cdk/clipboard';
import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';

import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, SSHKey } from '../../core/wails/backend';
import { describeError, describeErrorDetailed } from '../../core/wails/error-messages';
import { inputValue } from '../../shared/format';

/** Wat de dialoog voor een nieuwe sleutel nodig heeft. */
export interface SshKeyDialogData {
  /** De namen die er al zijn: de voorgestelde naam is vrij. */
  existing: string[];
  /** Het e-mailadres als commentaar in de sleutel. */
  email: string;
}

/** Zo heet een sleutel die ssh vanzelf probeert. */
const DEFAULT_NAME = 'id_ed25519';

/**
 * Een nieuwe ed25519-sleutel maken, met of zonder passphrase. Daarna toont de dialoog de publieke
 * sleutel om bij de host te plakken.
 */
@Component({
  selector: 'app-ssh-key-dialog',
  template: `
    @if (created(); as key) {
      <div class="dialog">
        <h2 id="ssh-key-title" class="dialog__title">Key created</h2>
        <p>Add this public key to your account at the host, so it lets you in over SSH:</p>
        <p class="public-key mono">{{ key.publicKey }}</p>
        <p class="dialog__hint">
          GitHub: Settings → SSH and GPG keys. Codeberg, Forgejo and Gitea: Settings → SSH / GPG keys. GitLab: Preferences → SSH keys.
        </p>
        @if (!key.default) {
          <p class="dialog__hint">
            ssh only tries this key for hosts that name it. Add to <span class="mono">~/.ssh/config</span>, for example:
          </p>
          <p class="public-key mono">Host github.com<br />&nbsp;&nbsp;IdentityFile ~/.ssh/{{ key.name }}</p>
        }
        <div class="dialog__actions">
          <button type="button" class="button" (click)="copy(key)">{{ copied() ? 'Copied' : 'Copy public key' }}</button>
          <button type="button" class="button button--primary" cdkFocusInitial (click)="ref.close(key)">Done</button>
        </div>
      </div>
    } @else {
      <form class="dialog" (submit)="submit($event)">
        <h2 id="ssh-key-title" class="dialog__title">New SSH key</h2>

        <label class="field">
          Name
          <input
            class="field__input mono"
            autocomplete="off"
            spellcheck="false"
            cdkFocusInitial
            [value]="name()"
            [attr.aria-invalid]="!nameValid() || taken()"
            [disabled]="busy()"
            (input)="name.set(value($event))"
          />
        </label>
        @if (taken()) {
          <p class="dialog__error">A key with this name already exists.</p>
        }
        <label class="field">
          <span>Comment <span class="field__optional">(usually your email address)</span></span>
          <input class="field__input" autocomplete="off" spellcheck="false" [value]="comment()" [disabled]="busy()" (input)="comment.set(value($event))" />
        </label>
        <label class="field">
          <span>Passphrase <span class="field__optional">(optional)</span></span>
          <input class="field__input" type="password" autocomplete="new-password" [value]="passphrase()" [disabled]="busy()" (input)="passphrase.set(value($event))" />
        </label>
        @if (passphrase() !== '') {
          <label class="field">
            Repeat passphrase
            <input
              class="field__input"
              type="password"
              autocomplete="new-password"
              [value]="repeat()"
              [attr.aria-invalid]="repeat() !== '' && repeat() !== passphrase()"
              [disabled]="busy()"
              (input)="repeat.set(value($event))"
            />
          </label>
        }

        <p class="dialog__hint">
          An Ed25519 key, in your .ssh folder. A passphrase protects the key if someone copies the file; git then asks for it when it uses the
          key. The app never overwrites an existing key.
        </p>

        @if (errorMessage(); as message) {
          <p class="dialog__error" role="alert">{{ message }}</p>
        }

        <div class="dialog__actions">
          <button type="button" class="button" (click)="ref.close(null)">Cancel</button>
          <button type="submit" class="button button--primary" [disabled]="busy() || !valid()">{{ busy() ? 'Creating…' : 'Create' }}</button>
        </div>
      </form>
    }
  `,
  styles: `
    .public-key {
      max-height: 120px;
      overflow: auto;
      padding: var(--space-2);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-sm);
      background: var(--color-bg-subtle);
      font-size: var(--font-size-sm);
      overflow-wrap: anywhere;
      user-select: text;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SshKeyDialog {

  private readonly backend = inject(Backend);
  private readonly clipboard = inject(Clipboard);
  private readonly data = inject<SshKeyDialogData>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<SSHKey | null>>(DialogRef);

  protected readonly name = signal(freeName(this.data.existing));
  protected readonly comment = signal(this.data.email);
  protected readonly passphrase = signal('');
  protected readonly repeat = signal('');
  protected readonly busy = signal(false);
  protected readonly error = signal<AppError | null>(null);
  protected readonly created = signal<SSHKey | null>(null);
  protected readonly copied = signal(false);

  protected readonly nameValid = computed(() => validKeyName(this.name().trim()));
  protected readonly taken = computed(() => this.data.existing.includes(this.name().trim()));
  protected readonly valid = computed(() => this.nameValid() && !this.taken() && this.passphrase() === this.repeat());
  protected readonly errorMessage = computed(() => {
    const error = this.error();

    if (error !== null) {
      return describeErrorDetailed(error);
    }

    return this.name().trim() !== '' && !this.nameValid() ? describeError(new AppError('invalid_key_name', '')) : null;
  });

  protected readonly value = inputValue;

  protected async submit(event: Event): Promise<void> {

    event.preventDefault();

    if (!this.valid() || this.busy()) {
      return;
    }

    this.busy.set(true);
    this.error.set(null);

    try {
      this.created.set(await this.backend.generateSshKey(this.name().trim(), this.comment().trim(), this.passphrase()));
    } catch (error) {
      this.error.set(toAppError(error));
    } finally {
      this.busy.set(false);
    }
  }

  protected copy(key: SSHKey): void {

    this.copied.set(this.clipboard.copy(key.publicKey));
  }
}

/**
 * Zegt of een naam als bestandsnaam voor een sleutel kan, zoals de backend dat controleert: geen
 * .pub of punt aan het eind, en geen apparaat van Windows (NUL, CON, COM1, …), ook niet met extensie.
 */
export function validKeyName(name: string): boolean {

  return /^[A-Za-z0-9_][A-Za-z0-9._-]{0,99}$/.test(name) &&
    !name.toLowerCase().endsWith('.pub') &&
    !name.endsWith('.') &&
    !/^(?:con|prn|aux|nul|com[0-9]|lpt[0-9])(?:\.|$)/i.test(name);
}

/**
 * De eerste vrije naam: id_ed25519, en anders id_ed25519_2, id_ed25519_3, …
 */
export function freeName(existing: readonly string[]): string {

  let name = DEFAULT_NAME;

  for (let n = 2; existing.includes(name); n++) {
    name = `${DEFAULT_NAME}_${n}`;
  }

  return name;
}

/**
 * Toont de dialoog voor een nieuwe sleutel.
 *
 * @returns de gemaakte sleutel, of `null` bij annuleren.
 */
export async function openSshKeyDialog(dialog: Dialog, data: SshKeyDialogData): Promise<SSHKey | null> {

  const ref = dialog.open<SSHKey | null, SshKeyDialogData>(SshKeyDialog, { data, ariaLabelledBy: 'ssh-key-title', restoreFocus: true });

  return (await firstValueFrom(ref.closed)) ?? null;
}
