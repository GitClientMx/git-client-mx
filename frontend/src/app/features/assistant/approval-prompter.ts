import { Dialog } from '@angular/cdk/dialog';
import { DestroyRef, Injectable, WritableSignal, inject, signal } from '@angular/core';

import { AssistantEventData, Backend, BackendEvent, PromptPreview } from '../../core/wails/backend';
import { showSent } from './sent-dialog';

/** Een preview die de backend toont en waarop hij wacht. */
interface Waiting {
  id: string;
  preview: PromptPreview;
}

/**
 * Toont het venster Show what is sent voor routes die er zelf geen hebben (nice 72): de review van de merge-wachtrij,
 * het merge-bericht, de scope-check, en elke ronde van het gesprek en van de vragen aan de geschiedenis. De backend
 * wacht op het besluit (event `approval`); een preview die verloopt of wordt afgebroken (`approvalEnd`) sluit vanzelf.
 * Meerdere previews komen na elkaar. Moet één keer aangemaakt worden bij het starten van de app; de app-shell doet dat.
 */
@Injectable({ providedIn: 'root' })
export class ApprovalPrompter {

  private readonly backend = inject(Backend);
  private readonly dialog = inject(Dialog);
  private queue: Waiting[] = [];
  private current: { id: string; gone: WritableSignal<boolean> } | null = null;

  constructor() {

    const stop = this.backend.on(BackendEvent.AssistantEvent, (event) => this.receive(event));

    inject(DestroyRef).onDestroy(stop);
  }

  private receive(event: AssistantEventData): void {

    if (event.type === 'approval' && event.approval !== null) {
      this.queue.push({ id: event.text, preview: event.approval });
      void this.next();
    } else if (event.type === 'approvalEnd') {
      this.queue = this.queue.filter((waiting) => waiting.id !== event.text);

      if (this.current?.id === event.text) {
        this.current.gone.set(true);
      }
    }
  }

  private async next(): Promise<void> {

    const waiting = this.queue.shift();

    if (this.current !== null || waiting === undefined) {
      if (waiting !== undefined) {
        this.queue.unshift(waiting);
      }

      return;
    }

    const gone = signal(false);

    this.current = { id: waiting.id, gone };

    const choice = await showSent(this.dialog, { preview: waiting.preview, gone });

    this.current = null;

    // Verlopen: de backend wacht niet meer, dus ook geen antwoord sturen.
    if (!gone()) {
      try {
        await this.backend.resolveApproval(waiting.id, choice !== null, choice?.excluded ?? []);
      } catch {
        // De backend wacht intussen niet meer; er is niets te doen.
      }
    }

    void this.next();
  }
}
