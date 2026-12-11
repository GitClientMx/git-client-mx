import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';

/** Hoe het ervoor staat, per kaart van Credentials, met een sprong naar die kaart (canvas D47). */
@Component({
  selector: 'app-credential-tiles',
  changeDetection: ChangeDetectionStrategy.OnPush,
  styleUrl: './credential-tiles.scss',
  template: `
    <nav class="tiles" aria-label="Credentials at a glance">
      <button type="button" class="tile" (click)="jump.emit('credentials')">
        <span class="tile__number">{{ logins() ?? '…' }}</span>
        <span class="tile__label">HTTPS {{ logins() === 1 ? 'login' : 'logins' }}</span>
      </button>
      <button type="button" class="tile" (click)="jump.emit('ssh-keys')">
        <span class="tile__number">{{ keys() ?? '…' }}</span>
        <span class="tile__label">SSH {{ keys() === 1 ? 'key' : 'keys' }}</span>
      </button>
      <button type="button" class="tile" (click)="jump.emit('forges')">
        @if (forges(); as tokens) {
          <span class="tile__number">{{ tokens.withToken }} of {{ tokens.total }}</span>
        } @else {
          <span class="tile__number">…</span>
        }
        <span class="tile__label">forges with a token</span>
      </button>
      <button type="button" class="tile" (click)="jump.emit('signing')">
        @if (signing(); as state) {
          <span class="tile__state" [class.tile__state--on]="state.on">{{ state.on ? 'Signing on' : 'Signing off' }}</span>
          <span class="tile__label">{{ state.detail }}</span>
        } @else {
          <span class="tile__number">…</span>
          <span class="tile__label">commit signing</span>
        }
      </button>
    </nav>
  `,
})
export class CredentialTiles {
  readonly logins = input<number | null>(null);
  readonly keys = input<number | null>(null);
  readonly forges = input<{ withToken: number; total: number } | null>(null);
  readonly signing = input<{ on: boolean; detail: string } | null>(null);
  /** Het id van de kaart waar de gebruiker heen wil. */
  readonly jump = output<string>();
}
