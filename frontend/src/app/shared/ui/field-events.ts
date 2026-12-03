import { Directive, output } from '@angular/core';

import { inputChecked, inputValue } from '../format';

/**
 * `(appInput)="x.set($event)"` op een veld: de getypte tekst zelf in plaats van het event. Zo hoeft een template geen
 * `$any($event.target).value` (dat de typecontrole uitzet) en een component geen doorgeefmethode.
 */
@Directive({ selector: '[appInput]', host: { '(input)': 'onInput($event)' } })
export class InputText {

  readonly appInput = output<string>();

  protected onInput(event: Event): void {

    this.appInput.emit(inputValue(event));
  }
}

/** `(appChange)`: de waarde van een veld of keuzelijst bij `change`, dus na het kiezen of het verlaten van het veld. */
@Directive({ selector: '[appChange]', host: { '(change)': 'onChange($event)' } })
export class ChangedText {

  readonly appChange = output<string>();

  protected onChange(event: Event): void {

    this.appChange.emit(inputValue(event));
  }
}

/** `(appChecked)`: of een vinkje of keuzerondje na het `change` aan staat. */
@Directive({ selector: '[appChecked]', host: { '(change)': 'onChange($event)' } })
export class ChangedChecked {

  readonly appChecked = output<boolean>();

  protected onChange(event: Event): void {

    this.appChecked.emit(inputChecked(event));
  }
}
