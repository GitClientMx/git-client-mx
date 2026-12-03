import { Signal, ValueEqualityFn, WritableSignal, signal } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Latest } from './latest';

/** Hoe een `Resource` zich gedraagt. */
export interface ResourceOptions<T> {
  /** Wanneer een nieuwe waarde geen verandering is; zie `sameValue`. */
  equal?: ValueEqualityFn<T>;
  /** Zet de waarde terug op de beginwaarde als laden mislukt. Zonder dit blijft de oude waarde staan. */
  clearOnError?: boolean;
}

/**
 * Iets dat een store bij de backend haalt: de waarde, waarom het niet lukte en of er nog geladen wordt. Alleen het
 * antwoord op de laatste `load` telt, en een geslaagde `load` wist de fout van eerder.
 *
 * ```ts
 * private readonly list = new Resource<Item[]>([]);
 * readonly items = this.list.value;
 *
 * await this.list.load(() => this.backend.items(root));
 * ```
 */
export class Resource<T> {

  private readonly request = new Latest();
  private readonly valueState: WritableSignal<T>;
  private readonly errorState = signal<AppError | null>(null);
  private readonly loadingState = signal(false);

  readonly value: Signal<T>;
  readonly error = this.errorState.asReadonly();
  readonly loading = this.loadingState.asReadonly();

  constructor(private readonly initial: T, private readonly options: ResourceOptions<T> = {}) {

    this.valueState = signal(initial, { equal: options.equal });
    this.value = this.valueState.asReadonly();
  }

  async load(task: () => Promise<T>): Promise<void> {

    const isCurrent = this.request.next();

    this.loadingState.set(true);

    try {
      const value = await task();

      if (isCurrent()) {
        this.valueState.set(value);
        this.errorState.set(null);
      }
    } catch (error) {
      if (isCurrent()) {
        this.errorState.set(toAppError(error));

        if (this.options.clearOnError === true) {
          this.valueState.set(this.initial);
        }
      }
    } finally {
      if (isCurrent()) {
        this.loadingState.set(false);
      }
    }
  }

  /** Zet een waarde die al bekend is, bijvoorbeeld het antwoord op bewaren; een `load` die nog loopt, telt niet meer. */
  set(value: T): void {

    this.invalidate();
    this.valueState.set(value);
    this.errorState.set(null);
  }

  /** Laat een `load` die nog loopt niet meer tellen. */
  invalidate(): void {

    this.request.invalidate();
    this.loadingState.set(false);
  }

  /** Verbergt de fout van de laatste `load`; de waarde blijft. */
  clearError(): void {

    this.errorState.set(null);
  }

  /** Terug naar het begin, bijvoorbeeld bij een andere repository. */
  reset(): void {

    this.invalidate();
    this.valueState.set(this.initial);
    this.errorState.set(null);
  }
}
