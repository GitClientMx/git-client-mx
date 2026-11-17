import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';

import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, IdentityScope } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { validEmail } from './credential-text';

/** Wat de dialoog voor naam en e-mailadres nodig heeft. */
export interface IdentityDialogData {
  /** De repository die open is; leeg zonder. */
  root: string;
  /** Hoe die heet, voor de keuze "alleen in …". */
  repositoryName: string;
  name: string;
  email: string;
}

/**
 * Naam en e-mailadres invullen als een commit daarop strandde: voor alle repositories, of alleen
 * voor deze.
 */
@Component({
  selector: 'app-identity-dialog',
  template: `
    <form class="dialog" (submit)="submit($event)">
      <h2 id="identity-title" class="dialog__title">Your name and email address</h2>
      <p class="dialog__hint">Every commit records them. Hosts such as GitHub link your commits to your account by the email address.</p>

      <label class="field">
        Name
        <input class="field__input" autocomplete="name" spellcheck="false" cdkFocusInitial [value]="name()" [disabled]="busy()" (input)="name.set(value($event))" />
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

      @if (data.root !== '') {
        <fieldset class="choice">
          <legend class="dialog__hint">Use them</legend>
          <label class="choice__option">
            <input type="radio" name="identity-scope" [checked]="!onlyHere()" (change)="onlyHere.set(false)" />
            For all repositories
          </label>
          <label class="choice__option">
            <input type="radio" name="identity-scope" [checked]="onlyHere()" (change)="onlyHere.set(true)" />
            Only in {{ data.repositoryName }}
          </label>
        </fieldset>
      }

      @if (errorMessage(); as message) {
        <p class="dialog__error" role="alert">{{ message }}</p>
      }

      <div class="dialog__actions">
        <button type="button" class="button" (click)="ref.close(false)">Cancel</button>
        <button type="submit" class="button button--primary" [disabled]="busy() || !valid()">Save</button>
      </div>
    </form>
  `,
  styleUrl: './credentials-dialog.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class IdentityDialog {

  private readonly backend = inject(Backend);
  protected readonly data = inject<IdentityDialogData>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<boolean>>(DialogRef);
  protected readonly validEmail = validEmail;

  protected readonly name = signal(this.data.name);
  protected readonly email = signal(this.data.email);
  protected readonly onlyHere = signal(false);
  protected readonly busy = signal(false);
  protected readonly error = signal<AppError | null>(null);

  protected readonly valid = computed(() => this.name().trim() !== '' && validEmail(this.email()));
  protected readonly errorMessage = computed(() => {
    const error = this.error();

    return error === null ? null : `${describeError(error)}${error.detail ? ` (${error.detail})` : ''}`;
  });

  protected value(event: Event): string {

    return (event.target as HTMLInputElement).value;
  }

  protected async submit(event: Event): Promise<void> {

    event.preventDefault();

    if (!this.valid() || this.busy()) {
      return;
    }

    const scope = this.onlyHere() ? IdentityScope.IdentityLocal : IdentityScope.IdentityGlobal;

    this.busy.set(true);
    this.error.set(null);

    try {
      await this.backend.setIdentity(this.data.root, scope, this.name().trim(), this.email().trim());
      this.ref.close(true);
    } catch (error) {
      this.error.set(toAppError(error));
    } finally {
      this.busy.set(false);
    }
  }
}

/**
 * Toont de dialoog voor naam en e-mailadres.
 *
 * @returns of ze bewaard zijn.
 */
export async function openIdentityDialog(dialog: Dialog, data: IdentityDialogData): Promise<boolean> {

  const ref = dialog.open<boolean, IdentityDialogData>(IdentityDialog, { data, ariaLabelledBy: 'identity-title', restoreFocus: true });

  return (await firstValueFrom(ref.closed)) ?? false;
}
