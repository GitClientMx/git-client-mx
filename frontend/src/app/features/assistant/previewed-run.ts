import { Dialog } from '@angular/cdk/dialog';
import { DestroyRef, inject, signal } from '@angular/core';

import { toAppError } from '../../core/wails/app-error';
import { Backend, Operation, PromptPreview } from '../../core/wails/backend';
import { showSent } from './sent-dialog';

/** Eén vraag aan Claude: hoe de preview gebouwd en de geziene preview verstuurd wordt. */
export interface PreviewedCall<T> {
  root: string;
  preview: () => Promise<PromptPreview>;
  /** Een `Operation` is te annuleren; een gewone belofte niet, daarvan telt na Stop alleen het antwoord niet meer. */
  send: (id: string, excluded: string[]) => Operation<T> | Promise<T>;
  /** Show what is sent: het venster ook als de repository niet om bevestiging vraagt. */
  show?: boolean;
}

/** De loop van één vraag; `cancel` komt er zodra hij verstuurd is. */
interface Attempt {
  cancel: (() => void) | null;
}

/**
 * Preview, bevestigen, versturen, en op elk moment kunnen stoppen. Na `stop` wordt er niets meer verstuurd en telt een laat
 * antwoord niet meer. In een component: `previewedRun()`, dat ook stopt als de component verdwijnt.
 */
export class PreviewedRun {

  private attempt: Attempt | null = null;
  private readonly runningState = signal(false);

  readonly running = this.runningState.asReadonly();

  constructor(private readonly backend: Backend, private readonly dialog: Dialog) {}

  /** Het antwoord, of `null` als de gebruiker niet verstuurde of stopte. Een andere fout dan annuleren gaat door. */
  async run<T>(call: PreviewedCall<T>): Promise<T | null> {

    const attempt: Attempt = { cancel: null };

    this.attempt = attempt;
    this.runningState.set(true);

    try {
      const preview = await call.preview();
      let excluded: string[] = [];

      if (this.attempt === attempt && (call.show === true || preview.confirm)) {
        const choice = await showSent(this.dialog, { preview, setConfirm: (confirm) => this.backend.setConfirmBeforeSending(call.root, confirm) });

        if (choice === null) {
          await this.backend.discardPreview(preview.prompt.id);

          return null;
        }

        excluded = choice.excluded;
      }

      if (this.attempt !== attempt) {
        await this.backend.discardPreview(preview.prompt.id);

        return null;
      }

      const sent = call.send(preview.prompt.id, excluded);
      let answer: T;

      if ('result' in (sent as object)) {
        const operation = sent as Operation<T>;

        attempt.cancel = () => operation.cancel();
        answer = await operation.result;
      } else {
        answer = await (sent as Promise<T>);
      }

      return this.attempt === attempt ? answer : null;
    } catch (error) {
      if (this.attempt !== attempt || toAppError(error).code === 'cancelled') {
        return null;
      }

      throw error;
    } finally {
      if (this.attempt === attempt || this.attempt === null) {
        this.attempt = null;
        this.runningState.set(false);
      }
    }
  }

  stop(): void {

    this.attempt?.cancel?.();
    this.attempt = null;
    this.runningState.set(false);
  }
}

/** Een `PreviewedRun` voor een component of dialoog; hij stopt als die verdwijnt. Alleen in een injectiecontext. */
export function previewedRun(): PreviewedRun {

  const run = new PreviewedRun(inject(Backend), inject(Dialog));

  inject(DestroyRef).onDestroy(() => run.stop());

  return run;
}
