import { signal } from '@angular/core';

import { describeErrorDetailed } from '../wails/error-messages';
import { ActionState } from './action-state';

/**
 * Een lijst met acties erop, voor een dialoog met een knop per regel: `run` voert er een uit en haalt daarna de lijst opnieuw
 * op, ook als hij mislukte. Maken laadt de lijst meteen.
 */
export class ListedActions<T> {

  private readonly action = new ActionState();
  private readonly itemsState = signal<T[] | null>(null);
  private readonly errorState = signal<string | null>(null);

  /** `null` zolang de lijst niet opgehaald is. */
  readonly items = this.itemsState.asReadonly();
  readonly busy = this.action.busy;
  readonly error = this.errorState.asReadonly();

  constructor(private readonly load: () => Promise<T[]>) {

    void this.run(() => Promise.resolve());
  }

  async run(task: () => Promise<void>): Promise<void> {

    this.errorState.set(null);

    const result = await this.action.run(task);

    if (!result.ok) {
      const failure = this.action.error();

      this.errorState.set(failure === null ? null : describeErrorDetailed(failure));
    }

    try {
      this.itemsState.set(await this.load());
    } catch {
      // De fout van de actie zelf staat er al; zonder lijst blijft de dialoog bruikbaar.
    }
  }
}
