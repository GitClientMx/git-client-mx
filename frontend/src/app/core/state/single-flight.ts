/**
 * Eén ronde van `task` tegelijk. Wie vraagt terwijl er een loopt, krijgt die ronde terug, en daarna volgt precies één
 * extra ronde: zo komt een verzoek dat halverwege binnenkwam niet te laat aan, en ontstaat er geen rij gelijktijdige
 * aanroepen (focus, een event en een timer tegelijk). `task` vangt zijn eigen fouten af; een fout stopt de rondes.
 *
 * ```ts
 * private readonly flight = new SingleFlight(() => this.loadStatus());
 *
 * refresh(): Promise<void> {
 *   return this.flight.run();
 * }
 * ```
 */
export class SingleFlight {

  private pending: Promise<void> | null = null;
  private again = false;
  /** Verhoogd bij `reset`; een ronde van daarvoor vraagt geen extra ronde meer en ruimt niets meer op. */
  private generation = 0;

  constructor(private readonly task: () => Promise<void>) {}

  /** Of er een ronde loopt. */
  get running(): boolean {

    return this.pending !== null;
  }

  /** Start een ronde, of vraagt er een na de lopende; de belofte is klaar als ook die extra ronde klaar is. */
  run(): Promise<void> {

    if (this.pending !== null) {
      this.again = true;

      return this.pending;
    }

    const generation = this.generation;
    const rounds = this.untilQuiet(generation).finally(() => {
      if (generation === this.generation) {
        this.pending = null;
      }
    });

    this.pending = rounds;

    return rounds;
  }

  /**
   * Begint opnieuw, bijvoorbeeld bij een andere repository: een ronde die nog loopt, loopt uit maar telt niet meer mee,
   * en de volgende `run` start meteen. Of het antwoord van die oude ronde nog telt, bepaalt `task` zelf.
   */
  reset(): void {

    this.generation++;
    this.pending = null;
    this.again = false;
  }

  private async untilQuiet(generation: number): Promise<void> {

    do {
      this.again = false;
      await this.task();
    } while (this.again && generation === this.generation);
  }
}
