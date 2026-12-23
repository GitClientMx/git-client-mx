import { Directive } from '@angular/core';

/**
 * `<input appSecret>`: een veld voor een sleutel, token of wachtwoord dat de app bewaart. Verborgen, zonder
 * automatisch invullen door de browser en zonder spellingcontrole. Opmaak en knoppen ernaast kiest de plek zelf.
 *
 * Een nieuwe passphrase (`autocomplete="new-password"`, met herhalen) is iets anders en gebruikt dit niet.
 */
@Directive({
  selector: 'input[appSecret]',
  host: { type: 'password', autocomplete: 'off', spellcheck: 'false', autocapitalize: 'off' },
})
export class SecretInput {}
