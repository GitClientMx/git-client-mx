import { signal } from '@angular/core';

/** Hoe het een regel verging: bezig, gelukt of gestopt. */
export interface RowOutcome {
  tone: 'busy' | 'ok' | 'bad';
  text: string;
}

/** Per regel (op `key`) de uitkomst van een actie op meer regels tegelijk. */
export class RowOutcomes {

  private readonly state = signal<ReadonlyMap<string, RowOutcome>>(new Map());

  of(key: string): RowOutcome | null {

    return this.state().get(key) ?? null;
  }

  /** Hoeveel regels gelukt zijn. */
  succeeded(): number {

    return [...this.state().values()].filter((outcome) => outcome.tone === 'ok').length;
  }

  clear(): void {

    this.state.set(new Map());
  }

  /** Doet `work` voor elke regel tegelijk; wat hij gooit, maakt `failed` tot de tekst bij die regel. */
  async runEach<T extends { key: string }>(
    rows: readonly T[],
    busyText: string,
    work: (row: T) => Promise<RowOutcome>,
    failed: (error: unknown) => string,
  ): Promise<void> {

    await Promise.all(rows.map(async (row) => {
      this.set(row.key, { tone: 'busy', text: busyText });

      try {
        this.set(row.key, await work(row));
      } catch (error) {
        this.set(row.key, { tone: 'bad', text: failed(error) });
      }
    }));
  }

  private set(key: string, outcome: RowOutcome): void {

    this.state.update((map) => new Map(map).set(key, outcome));
  }
}
