import { ChangeDetectionStrategy, Component, computed, effect, inject, input, untracked } from '@angular/core';
import { Router } from '@angular/router';

import { SignatureStore } from '../../core/state/signature-store';
import { Signature, SignatureReason, SignatureState } from '../../core/wails/backend';
import { SignatureMark, signatureLabel } from './signature-mark';

/** Waarom een handtekening niet geverifieerd is, of wat er mis mee is. `noun` is wat ondertekend is: een commit of een tag. */
export function explanation(signature: Signature, noun = 'commit'): string {

  const ssh = signature.format === 'ssh';

  switch (signature.state) {
    case SignatureState.SignatureBad:
      return `The signature does not match this ${noun}: the ${noun} changed after it was signed, or the signature is not from this key.`;
    case SignatureState.SignatureExpired:
      return 'The signature or the key it was made with has expired.';
    case SignatureState.SignatureRevoked:
      return 'The key it was signed with has been revoked.';
    case SignatureState.SignatureVerified:
      return ssh ? 'The key is in your allowed signers file.' : 'GPG trusts the key it was signed with.';
    default:
      break;
  }

  switch (signature.reason) {
    case SignatureReason.ReasonNoAllowedSigners:
      return 'Git can only verify SSH signatures with an allowed signers file, a list of who may sign with which key.';
    case SignatureReason.ReasonUnknownKey:
      return ssh ? 'The key is not in your allowed signers file.' : 'GPG does not know or trust the key it was signed with.';
    default:
      return 'Git could not check it: ssh-keygen or gpg is missing, or the public key is not known here.';
  }
}

/**
 * In de details van een commit: of hij ondertekend is, door wie, met welke sleutel, en of git dat
 * kon verifiëren. Een commit zonder handtekening toont niets. Vraagt de store om de handtekening
 * als die hem nog niet kent, ook als de commit niet in beeld is in de lijst.
 */
@Component({
  selector: 'app-signature-details',
  imports: [SignatureMark],
  template: `
    @if (signature(); as sig) {
      <p class="signature__title">
        <app-signature-mark [signature]="sig" [size]="14" />
        {{ label() }}
        <span class="signature__format">{{ format() }}</span>
      </p>
      @if (sig.key) {
        <p class="signature__line">
          Key <span class="mono selectable">{{ sig.key }}</span>
          @if (sig.ownKey) {
            <span class="signature__muted">(your key {{ sig.ownKey }})</span>
          }
        </p>
      }
      <p class="signature__line signature__muted">
        {{ explanation() }}
        @if (sig.reason === reasons.ReasonNoAllowedSigners || (sig.reason === reasons.ReasonUnknownKey && sig.format === 'ssh')) {
          <button type="button" class="signature__link" (click)="openSettings()">Set up verification…</button>
        }
      </p>
    }
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
      font-size: var(--font-size-sm);
    }

    :host(:empty) {
      display: none;
    }

    .signature {
      &__title {
        display: flex;
        align-items: center;
        gap: var(--space-1);
        font-weight: 600;
      }

      &__format {
        color: var(--color-text-muted);
        font-weight: 400;
      }

      &__muted {
        color: var(--color-text-muted);
      }

      &__link {
        padding: 0;
        border: none;
        background: none;
        color: var(--color-accent);
        font: inherit;
        cursor: pointer;
        text-decoration: underline;
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SignatureDetails {

  readonly hash = input.required<string>();

  private readonly store = inject(SignatureStore);
  private readonly router = inject(Router);

  protected readonly reasons = SignatureReason;
  protected readonly signature = computed(() => this.store.signatures()[this.hash()] ?? null);
  protected readonly label = computed(() => {
    const signature = this.signature();

    return signature === null ? '' : signatureLabel(signature);
  });
  protected readonly format = computed(() => {
    const format = this.signature()?.format;

    return format === 'ssh' ? 'SSH' : format === 'x509' ? 'X.509' : 'GPG';
  });
  protected readonly explanation = computed(() => {
    const signature = this.signature();

    return signature === null ? '' : explanation(signature);
  });

  constructor() {

    effect(() => {
      const hash = this.hash();

      untracked(() => this.store.ensure(hash));
    });
  }

  protected openSettings(): void {

    void this.router.navigate(['/settings'], { queryParams: { section: 'signing' } });
  }
}
