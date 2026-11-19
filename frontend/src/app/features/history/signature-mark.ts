import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

import { Signature, SignatureState } from '../../core/wails/backend';
import { Icon } from '../../shared/ui/icon';

const LABELS: Record<SignatureState, string> = {
  [SignatureState.$zero]: '',
  [SignatureState.SignatureVerified]: 'Signed and verified',
  [SignatureState.SignatureUnverified]: 'Signed, not verified',
  [SignatureState.SignatureBad]: 'Bad signature',
  [SignatureState.SignatureExpired]: 'Signature or key expired',
  [SignatureState.SignatureRevoked]: 'Signed with a revoked key',
};

/** Wat een handtekening is, in een paar woorden: "Signed and verified by jan@example.invalid". */
export function signatureLabel(signature: Signature): string {

  const label = LABELS[signature.state];

  return signature.state === SignatureState.SignatureVerified && signature.signer !== '' ? `${label} by ${signature.signer}` : label;
}

/**
 * De handtekening van een commit als klein schild: groen als hij geverifieerd is, grijs als hij
 * ondertekend maar niet geverifieerd is, rood als hij niet klopt, verlopen of ingetrokken is.
 */
@Component({
  selector: 'app-signature-mark',
  imports: [Icon],
  template: `<app-icon name="shield" [size]="size()" />`,
  styles: `
    :host {
      display: inline-flex;
      flex: none;
      align-items: center;
      color: var(--color-text-muted);
    }

    :host(.signature--verified) {
      color: var(--color-success);
    }

    :host(.signature--bad),
    :host(.signature--revoked) {
      color: var(--color-danger);
    }

    :host(.signature--expired) {
      color: var(--color-warning);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {
    role: 'img',
    '[class]': "'signature signature--' + signature().state",
    '[attr.aria-label]': 'label()',
    '[attr.title]': 'label()',
  },
})
export class SignatureMark {

  readonly signature = input.required<Signature>();
  readonly size = input(12);

  protected readonly label = computed(() => signatureLabel(this.signature()));
}
