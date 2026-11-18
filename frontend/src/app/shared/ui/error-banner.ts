import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';

/**
 * De fout van de laatste actie: de melding, wat het backend erbij zegt en een knop om hem te
 * sluiten. Knoppen die erbij horen, zoals "Ask Claude" en "Stash and retry", komen als inhoud
 * tussen de tags.
 *
 * ```html
 * <app-error-banner [message]="message" [detail]="error.detail" (dismissed)="store.dismissActionError()">
 *   <app-ask-claude [error]="error" />
 * </app-error-banner>
 * ```
 */
@Component({
  selector: 'app-error-banner',
  template: `
    <div class="banner" role="alert">
      <p>{{ message() }}</p>
      @if (detail()) {
        <p class="banner__detail mono selectable">{{ detail() }}</p>
      }
      <div class="button-row">
        <ng-content />
        @if (closable()) {
          <button type="button" class="button button--small" (click)="dismissed.emit()">Close</button>
        }
      </div>
    </div>
  `,
  styles: `
    :host {
      display: block;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ErrorBanner {

  readonly message = input.required<string>();
  /** Wat het backend erbij zegt, bijvoorbeeld de uitvoer van git; leeg voor niets. */
  readonly detail = input('');
  /** Zonder de knop Close, voor een fout die vanzelf weggaat. */
  readonly closable = input(true);
  readonly dismissed = output();
}
