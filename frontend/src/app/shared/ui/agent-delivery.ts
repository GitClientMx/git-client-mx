import { Injectable, WritableSignal, inject } from '@angular/core';

import { TerminalStore } from '../../core/state/terminal-store';
import { ToastStore } from '../../core/state/toast-store';
import { FeedbackDelivery } from '../../core/wails/backend';
import { CopyText } from './copy-text';

/** Wat de gebruiker leest nadat een opdracht voor een agent is afgeleverd. */
export interface DeliveryTexts {
  /** Het ging naar de terminal van de agent; zonder tekst komt er geen melding. */
  sent?: string;
  /** Wat er op het klembord gaat, voor de foutmelding als kopiëren niet lukt ("the task"). */
  what: string;
  /** Het staat op het klembord omdat de agent niet in een terminal van de app draait. */
  copied: string;
  /** Er is wel een terminal, maar Claude nam het niet aan; zonder tekst geldt `copied`. */
  refused?: string;
}

/** Hoe het afleveren afliep: in de terminal van de agent, op het klembord, of mislukt (de fout is al gemeld). */
export type Delivered = 'sent' | 'copied' | 'failed';

/** Wat `send` nog meer doet. */
export interface SendOptions {
  /** Staat aan zolang Go de opdracht maakt en aflevert, voor een knop die dan uit staat. */
  busy?: WritableSignal<boolean>;
  /** Waar een fout heen gaat; zonder dit wordt het een toast (zie `ToastStore.failure`). */
  onError?: (error: unknown) => void;
}

/**
 * Wat er gebeurt met een opdracht die Go aan een agent probeerde te geven: de terminal van de agent wordt gekozen als hij
 * er een heeft, en nam hij de opdracht niet aan, dan gaat die naar het klembord.
 */
@Injectable({ providedIn: 'root' })
export class AgentDelivery {

  private readonly terminals = inject(TerminalStore);
  private readonly toasts = inject(ToastStore);
  private readonly copyText = inject(CopyText);

  /** @returns of de agent de opdracht kreeg */
  deliver(delivery: FeedbackDelivery, texts: DeliveryTexts): boolean {

    if (delivery.terminal !== '') {
      this.terminals.select(delivery.terminal);
    }

    if (!delivery.sent) {
      this.copyText.copy(delivery.prompt, texts.what, delivery.terminal === '' ? texts.copied : (texts.refused ?? texts.copied));
    } else if (texts.sent !== undefined) {
      this.toasts.success(texts.sent);
    }

    return delivery.sent;
  }

  /**
   * Laat Go een opdracht voor een agent maken en afleveren (`task`), en zegt de gebruiker waar hij heen ging; zie `deliver`.
   * Een fout wordt gemeld en geeft `failed`.
   *
   * ```ts
   * const outcome = await this.agentDelivery.send(() => this.backend.sendChecks(root, path, failed), texts, { busy: this.sending });
   * ```
   */
  async send(task: () => Promise<FeedbackDelivery>, texts: DeliveryTexts, options: SendOptions = {}): Promise<Delivered> {

    options.busy?.set(true);

    try {
      return this.deliver(await task(), texts) ? 'sent' : 'copied';
    } catch (error) {
      if (options.onError === undefined) {
        this.toasts.failure(error);
      } else {
        options.onError(error);
      }

      return 'failed';
    } finally {
      options.busy?.set(false);
    }
  }
}
