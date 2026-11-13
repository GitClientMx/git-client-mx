import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, DestroyRef, Injectable, inject } from '@angular/core';
import { firstValueFrom } from 'rxjs';

import { Backend, ConfirmRequest } from '../../core/wails/backend';

/**
 * De vraag of een actie van een MCP-client (zoals Claude Code) door mag. Weigeren heeft de focus:
 * wie per ongeluk op Enter drukt, staat niets toe.
 */
@Component({
  selector: 'app-mcp-confirm-dialog',
  template: `
    <div class="mcp-confirm">
      <p class="mcp-confirm__who">{{ request.client || 'Een MCP-client' }} vraagt in {{ request.repository }}:</p>
      <h2 id="mcp-confirm-title" class="mcp-confirm__title">{{ request.title }}</h2>
      @if (request.details.length > 0) {
        <pre id="mcp-confirm-details" class="mcp-confirm__details mono selectable">{{ request.details.join('\n') }}</pre>
      }
      <p class="mcp-confirm__note">Sta het alleen toe als je dit zelf gevraagd hebt. Zonder antwoord gaat het na twee minuten niet door.</p>
      <div class="mcp-confirm__actions">
        <button type="button" class="button" cdkFocusInitial (click)="ref.close(false)">Weigeren</button>
        <button type="button" class="button button--primary" [class.button--danger]="request.danger" (click)="ref.close(true)">Toestaan</button>
      </div>
    </div>
  `,
  styles: `
    .mcp-confirm {
      display: flex;
      flex-direction: column;
      gap: var(--space-3);
      width: 480px;
      max-width: calc(100vw - 32px);
      padding: var(--space-4);
      border: 1px solid var(--color-border);
      border-left: 4px solid var(--color-accent);
      border-radius: var(--radius-md);
      background: var(--color-bg);
      box-shadow: 0 8px 32px rgb(0 0 0 / 30%);
    }

    .mcp-confirm__who,
    .mcp-confirm__note {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    .mcp-confirm__title {
      font-size: var(--font-size-lg);
      font-weight: 600;
      overflow-wrap: anywhere;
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

    .mcp-confirm__actions {
      display: flex;
      justify-content: flex-end;
      gap: var(--space-2);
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

    const stopConfirm = this.backend.onMcpConfirm((request) => void this.ask(request));
    const stopClosed = this.backend.onMcpConfirmClosed((id) => this.expire(id));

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
