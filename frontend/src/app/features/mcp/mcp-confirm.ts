import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, DestroyRef, Injectable, inject } from '@angular/core';
import { firstValueFrom } from 'rxjs';

import { Backend, BackendEvent, ConfirmRequest } from '../../core/wails/backend';

/**
 * De vraag of een actie van een MCP-client (zoals Claude Code) door mag. Weigeren heeft de focus:
 * wie per ongeluk op Enter drukt, staat niets toe.
 */
@Component({
  selector: 'app-mcp-confirm-dialog',
  template: `
    <div class="dialog mcp-confirm">
      <p class="dialog__hint">{{ request.client || 'An MCP client' }} asks in {{ request.repository }}:</p>
      <h2 id="mcp-confirm-title" class="dialog__title">{{ request.title }}</h2>
      @if (request.details.length > 0) {
        <pre id="mcp-confirm-details" class="mcp-confirm__details mono selectable">{{ request.details.join('\n') }}</pre>
      }
      <p class="dialog__hint">Only allow this if you asked for it yourself. Without an answer, it is canceled after two minutes.</p>
      <div class="dialog__actions">
        <button type="button" class="button" cdkFocusInitial (click)="ref.close(false)">Deny</button>
        <button type="button" class="button button--primary" [class.button--danger]="request.danger" (click)="ref.close(true)">Allow</button>
      </div>
    </div>
  `,
  styles: `
    .mcp-confirm {
      border-left: 4px solid var(--color-accent);
    }

    .mcp-confirm__details {
      max-height: 240px;
      margin: 0;
      padding: var(--space-2);
      overflow: auto;
      border-radius: var(--radius-sm);
      background: var(--color-bg-sunken);
      white-space: pre-wrap;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class McpConfirmDialog {

  protected readonly request = inject<ConfirmRequest>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<boolean>>(DialogRef);
}

/**
 * Luistert naar `mcp:confirm` en toont voor elke vraag de dialoog; een vraag die verloopt
 * (`mcp:confirm-closed`) gaat vanzelf dicht. Moet één keer aangemaakt worden bij het starten van
 * de app; de app-shell doet dat.
 */
@Injectable({ providedIn: 'root' })
export class McpPrompter {

  private readonly backend = inject(Backend);
  private readonly dialog = inject(Dialog);
  private readonly open = new Map<string, DialogRef<boolean>>();

  constructor() {

    const stopConfirm = this.backend.on(BackendEvent.McpConfirm, (request) => void this.ask(request));
    const stopClosed = this.backend.on(BackendEvent.McpConfirmClosed, (id) => this.expire(id));

    inject(DestroyRef).onDestroy(() => {
      stopConfirm();
      stopClosed();
    });
  }

  private async ask(request: ConfirmRequest): Promise<void> {

    const ref = this.dialog.open<boolean, ConfirmRequest>(McpConfirmDialog, {
      data: request,
      role: 'alertdialog',
      ariaLabelledBy: 'mcp-confirm-title',
      ariaDescribedBy: request.details.length > 0 ? 'mcp-confirm-details' : undefined,
      restoreFocus: true,
    });

    this.open.set(request.id, ref);

    const approved = (await firstValueFrom(ref.closed)) === true;

    // Verlopen: de backend wacht niet meer, dus ook geen antwoord sturen.
    if (!this.open.delete(request.id)) {
      return;
    }

    try {
      await this.backend.answerMcp(request.id, approved);
    } catch {
      // De vraag is intussen verlopen; de actie ging dan al niet door.
    }
  }

  private expire(id: string): void {

    const ref = this.open.get(id);

    if (ref !== undefined) {
      this.open.delete(id);
      ref.close(false);
    }
  }
}
