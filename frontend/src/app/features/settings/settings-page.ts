import { Dialog } from '@angular/cdk/dialog';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, signal } from '@angular/core';

import { AppError, toAppError } from '../../core/wails/app-error';
import { AuditEntry, Backend, EndpointStatus, MCPActions } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { confirm } from '../../shared/ui/confirm-dialog';

/** Een groep acties die een MCP-client mag vragen. */
interface ActionOption {
  key: keyof MCPActions;
  label: string;
  hint: string;
}

const ACTIONS: ActionOption[] = [
  { key: 'stage', label: 'Stagen en unstagen', hint: 'Hele bestanden in of uit de index.' },
  { key: 'commit', label: 'Committen', hint: 'Een commit van wat gestaged is, met het bericht dat de client voorstelt.' },
  { key: 'branches', label: 'Branch wisselen en maken', hint: 'Naar een bestaande branch wisselen, of een nieuwe maken.' },
  { key: 'sync', label: 'Fetch, pull en push', hint: 'Synchroniseren met de remote. Push publiceert je commits.' },
];

const OUTCOMES: Record<string, string> = {
  done: 'Uitgevoerd',
  failed: 'Mislukt',
  refused: 'Geweigerd',
  noAnswer: 'Geen antwoord',
  disabled: 'Stond uit',
};

const PROBLEMS: Record<string, string> = {
  portInUse: 'De poort is bezet of door Windows gereserveerd. Kies een andere.',
  token: 'Het token kan niet bewaard worden op dit Windows-account.',
};

/**
 * Instellingen: het MCP-endpoint voor Claude Code (aan of uit, poort, configuratie kopiëren,
 * token), welke acties een client mag vragen, en het auditlog van die acties.
 */
@Component({
  selector: 'app-settings-page',
  imports: [DatePipe],
  templateUrl: './settings-page.html',
  styleUrl: './settings-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SettingsPage {

  private readonly backend = inject(Backend);
  private readonly dialog = inject(Dialog);

  protected readonly actions = ACTIONS;
  protected readonly outcomes = OUTCOMES;

  protected readonly status = signal<EndpointStatus | null>(null);
  protected readonly audit = signal<AuditEntry[]>([]);
  protected readonly enabled = signal(false);
  protected readonly port = signal('');
  protected readonly busy = signal(false);
  protected readonly error = signal<AppError | null>(null);
  protected readonly copied = signal<string | null>(null);

  protected readonly errorMessage = computed(() => {
    const error = this.error();

    return error === null ? null : `${describeError(error)}${error.detail ? ` (${error.detail})` : ''}`;
  });
  protected readonly portValid = computed(() => /^\d+$/.test(this.port()) && Number(this.port()) >= 1024 && Number(this.port()) <= 65535);
  protected readonly dirty = computed(() => {
    const status = this.status();

    return status !== null && (status.enabled !== this.enabled() || String(status.port) !== this.port());
  });
  /** Wat het endpoint nu doet, in een zin. */
  protected readonly state = computed(() => {
    const status = this.status();

    if (status === null) {
      return { text: 'Laden…', tone: 'muted' };
    }

    if (!status.enabled) {
      return { text: 'Uit', tone: 'muted' };
    }

    if (status.running) {
      return { text: `Luistert op ${status.url}`, tone: 'ok' };
    }

    return { text: `Aan, maar luistert niet. ${PROBLEMS[status.problem] ?? status.detail}`, tone: 'problem' };
  });

  constructor() {

    void this.load();

    // Een aanroep van een client: de laatste aanroep en het auditlog bijwerken.
    const stop = this.backend.onMcpActivity(() => void this.load(false));

    inject(DestroyRef).onDestroy(stop);
  }

  protected onEnabled(event: Event): void {

    this.enabled.set((event.target as HTMLInputElement).checked);
  }

  protected onPort(event: Event): void {

    this.port.set((event.target as HTMLInputElement).value.trim());
  }

  protected async save(event?: Event): Promise<void> {

    event?.preventDefault();

    if (!this.portValid()) {
      return;
    }

    await this.run(async () => this.apply(await this.backend.saveMcp(this.enabled(), Number(this.port()))));
  }

  protected async toggleAction(key: keyof MCPActions, event: Event): Promise<void> {

    const status = this.status();

    if (status === null) {
      return;
    }

    const actions = { ...status.actions, [key]: (event.target as HTMLInputElement).checked };

    await this.run(async () => this.apply(await this.backend.saveMcpActions(actions), false));
  }

  protected async copy(client: 'claudeCode' | 'claudeDesktop'): Promise<void> {

    this.copied.set(null);
    await this.run(async () => {
      await this.backend.copyMcpConfig(client);
      this.copied.set(client === 'claudeCode' ? 'Het commando voor Claude Code' : 'De configuratie voor Claude Desktop');
    });
  }

  protected async renew(): Promise<void> {

    const ok = await confirm(this.dialog, {
      title: 'Token vernieuwen?',
      message: 'Clients met het oude token kunnen daarna niet meer verbinden; geef ze de nieuwe configuratie.',
      confirm: 'Vernieuwen',
      danger: true,
    });

    if (ok) {
      await this.run(async () => this.apply(await this.backend.renewMcpToken(), false));
    }
  }

  private async load(form = true): Promise<void> {

    try {
      this.apply(await this.backend.mcpStatus(), form);
      this.audit.set(await this.backend.mcpAuditLog());
    } catch (error) {
      this.error.set(toAppError(error));
    }
  }

  /** Neemt een nieuwe stand over; het formulier alleen als de gebruiker er niet in bezig is. */
  private apply(status: EndpointStatus, form = true): void {

    this.status.set(status);

    if (form) {
      this.enabled.set(status.enabled);
      this.port.set(String(status.port));
    }
  }

  private async run(action: () => Promise<void>): Promise<void> {

    this.busy.set(true);
    this.error.set(null);

    try {
      await action();
    } catch (error) {
      this.error.set(toAppError(error));
    } finally {
      this.busy.set(false);
    }
  }
}
