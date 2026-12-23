import { DestroyRef, inject, signal } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Operation } from '../wails/backend';

/**
 * Hoe een operatie afliep: met wat ze opleverde, met de fout, of met `error: null` als ze niet meer telt: afgebroken
 * met `cancel()`, opgevolgd door een nieuwere, of door git geannuleerd. Dat laatste is geen fout om te tonen.
 */
export type OperationResult<T> = { ok: true; value: T } | { ok: false; error: AppError | null };

/**
 * Eén annuleerbare operatie tegelijk, zoals zoeken, een vraag aan de historie of een clone: een nieuwe annuleert de
 * vorige, alleen de laatste telt, en de component of store die hem maakt, annuleert hem bij het opruimen. Maak hem in
 * een veldinitialisatie (injectiecontext).
 *
 * ```ts
 * private readonly search = new OperationRunner();
 * readonly running = this.search.running;
 *
 * const result = await this.search.run(() => this.backend.searchFiles(root, options));
 *
 * if (result.ok) {
 *   this.resultState.set(result.value);
 * } else if (result.error !== null) {
 *   this.errorState.set(result.error);
 * }
 * ```
 */
export class OperationRunner {

  private readonly runningState = signal(false);
  private current: Operation<unknown> | null = null;

  /** Of er een operatie loopt; gaat meteen uit bij `cancel()`. */
  readonly running = this.runningState.asReadonly();

  constructor() {

    inject(DestroyRef).onDestroy(() => this.cancel());
  }

  /** Start een operatie; een die nog loopt, wordt eerst geannuleerd. */
  async run<T>(start: () => Operation<T>): Promise<OperationResult<T>> {

    this.cancel();

    let operation: Operation<T>;

    try {
      operation = start();
    } catch (error) {
      return { ok: false, error: toAppError(error) };
    }

    this.current = operation;
    this.runningState.set(true);

    try {
      const value = await operation.result;

      return this.current === operation ? { ok: true, value } : { ok: false, error: null };
    } catch (error) {
      const failure = toAppError(error);

      return { ok: false, error: this.current === operation && failure.code !== 'cancelled' ? failure : null };
    } finally {
      if (this.current === operation) {
        this.current = null;
        this.runningState.set(false);
      }
    }
  }

  /** Annuleert de lopende operatie (en git); wat ze daarna nog oplevert, telt niet meer. */
  cancel(): void {

    const running = this.current;

    this.current = null;
    this.runningState.set(false);
    running?.cancel();
  }
}
