import { Directive, output } from '@angular/core';

/** `(appCtrlEnter)` op een tekstveld: Ctrl+Enter, of Cmd+Enter op de Mac, om te versturen zonder de muis. */
@Directive({
  selector: '[appCtrlEnter]',
  host: {
    '(keydown.control.enter)': 'appCtrlEnter.emit($event)',
    '(keydown.meta.enter)': 'appCtrlEnter.emit($event)',
  },
})
export class CtrlEnter {

  readonly appCtrlEnter = output<Event>();
}
