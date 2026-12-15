import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, DestroyRef, Injectable, inject, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';

import { AskpassRequest, Backend, BackendEvent } from '../../core/wails/backend';
import { InputText } from '../../shared/ui/field-events';

/** Het antwoord uit de dialoog; `null` is annuleren. */
type AskpassAnswer = string | null;

/**
 * De vraag van git of ssh, zoals een wachtwoord of passphrase. Een geheim antwoord wordt niet
 * zichtbaar getypt. Het antwoord gaat alleen naar git; de app bewaart het nergens.
 */
@Component({
  selector: 'app-askpass-dialog',
  imports: [InputText],
  template: `
    <form class="dialog askpass" (submit)="submit($event)">
      <h2 id="askpass-title" class="dialog__title">Git needs input</h2>
      <label class="prompt" for="askpass-input">{{ request.prompt }}</label>
      <input
        id="askpass-input"
        class="field__input"
        autocomplete="off"
        spellcheck="false"
        cdkFocusInitial
        [type]="request.secret ? 'password' : 'text'"
        [value]="value()"
        (appInput)="value.set($event)"
      />
      <p class="dialog__hint">
        The app does not save your answer. If it works, git's credential manager may remember a password; you can remove it under Settings.
      </p>
      <div class="dialog__actions">
        <button type="button" class="button" (click)="ref.close(null)">Cancel</button>
        <button type="submit" class="button button--primary">OK</button>
      </div>
    </form>
  `,
  styles: `
    .prompt {
      overflow-wrap: anywhere;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AskpassDialog {

  protected readonly request = inject<AskpassRequest>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<AskpassAnswer>>(DialogRef);
  protected readonly value = signal('');

  protected submit(event: Event): void {

    event.preventDefault();
    this.ref.close(this.value());
  }
}

/**
 * Luistert naar `askpass:request` en toont voor elke vraag de dialoog. Moet één keer aangemaakt
 * worden bij het starten van de app; de app-shell doet dat.
 */
@Injectable({ providedIn: 'root' })
export class AskpassPrompter {

  private readonly backend = inject(Backend);
  private readonly dialog = inject(Dialog);

  constructor() {

    const stopListening = this.backend.on(BackendEvent.AskpassRequest, (request) => void this.ask(request));

    inject(DestroyRef).onDestroy(stopListening);
  }

  private async ask(request: AskpassRequest): Promise<void> {

    const ref = this.dialog.open<AskpassAnswer, AskpassRequest>(AskpassDialog, {
      data: request,
      role: 'dialog',
      ariaLabelledBy: 'askpass-title',
      // Escape en klikken naast de dialoog annuleren; dat moet git dan ook horen.
      disableClose: false,
      restoreFocus: true,
    });
    const answer = await firstValueFrom(ref.closed);

    try {
      await this.backend.answerAskpass(request.id, answer ?? '', answer !== null && answer !== undefined);
    } catch {
      // De vraag is intussen verlopen (na vijf minuten); git is dan al afgebroken.
    }
  }
}
