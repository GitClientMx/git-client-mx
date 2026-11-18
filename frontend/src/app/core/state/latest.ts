/**
 * Houdt bij welk verzoek het laatste is, voor een antwoord dat te laat komt: wie sneller klikt dan
 * de backend antwoordt, wil het antwoord op de laatste klik, niet op een eerdere.
 *
 * ```ts
 * const isCurrent = this.latest.next();
 * const list = await this.backend.load();
 *
 * if (!isCurrent()) {
 *   return;
 * }
 * ```
 */
export class Latest {

  private generation = 0;

  /** Begint een nieuw verzoek; alle eerdere zijn daarmee achterhaald. */
  next(): () => boolean {

    return this.snapshot(++this.generation);
  }

  /** Het verzoek dat nu loopt, zonder een nieuw te beginnen; om het later nog eens te controleren. */
  current(): () => boolean {

    return this.snapshot(this.generation);
  }

  /** Laat elk lopend verzoek achterhaald zijn, bijvoorbeeld als de repository wisselt. */
  invalidate(): void {

    this.generation++;
  }

  private snapshot(mine: number): () => boolean {

    return () => mine === this.generation;
  }
}
