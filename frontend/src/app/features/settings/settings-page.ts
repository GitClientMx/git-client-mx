import { Dialog } from '@angular/cdk/dialog';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, signal } from '@angular/core';

import { AssistantStore, describeProblem } from '../../core/state/assistant-store';
import { AUTO_FETCH_CHOICES, AutoFetchStore } from '../../core/state/auto-fetch-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { AuditEntry, Backend, EndpointStatus, MCPActions } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { confirm } from '../../shared/ui/confirm-dialog';
import { UpdateSettings } from '../update/update-settings';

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
 * Instellingen: Claude in de app (sleutel en model), vanzelf ophalen, updates, het MCP-endpoint
 * voor Claude Code (aan of uit, poort, configuratie kopiëren, token), welke acties een client mag
 * vragen, en het auditlog van die acties.
 */
@Component({
  selector: 'app-settings-page',
  imports: [DatePipe, UpdateSettings],
  templateUrl: './settings-page.html',
  styleUrl: './settings-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SettingsPage {

  private readonly backend = inject(Backend);
  private readonly dialog = inject(Dialog);
  protected readonly assistant = inject(AssistantStore);
  protected readonly autoFetch = inject(AutoFetchStore);
  protected readonly fetchChoices = AUTO_FETCH_CHOICES;

  protected readonly actions = ACTIONS;
  protected readonly outcomes = OUTCOMES;

  protected readonly status = signal<EndpointStatus | null>(null);
  protected readonly audit = signal<AuditEntry[]>([]);
  protected readonly enabled = signal(false);
  protected readonly port = signal('');
  protected readonly busy = signal(false);
  protected readonly error = signal<AppError | null>(null);
  protected readonly copied = signal<string | null>(null);
  protected readonly key = signal('');
  protected readonly keyBusy = signal(false);
  protected readonly keyError = signal<AppError | null>(null);
  protected readonly keySaved = signal(false);

  protected readonly errorMessage = computed(() => {
    const error = this.error();

    return error === null ? null : `${describeError(error)}${error.detail ? ` (${error.detail})` : ''}`;
  });
  /** Bij een afgewezen sleutel zegt het detail waarom: "badKey: …", "offline: …". */
  protected readonly keyErrorMessage = computed(() => {
    const error = this.keyError();

    if (error === null) {
      return null;
    }

    if (error.code === 'assistant_key_rejected') {
      const [problem] = error.detail.split(':', 1);

      return problem === 'badKey' ? 'Anthropic accepteerde de sleutel niet. Kijk na of je hem helemaal gekopieerd hebt.' : describeProblem(problem);
    }

    return describeError(error);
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

  protected onAutoFetch(event: Event): void {

    this.autoFetch.minutes.set(Number((event.target as HTMLSelectElement).value));
  }

  protected onKey(event: Event): void {

    this.key.set((event.target as HTMLInputElement).value);
    this.keySaved.set(false);
  }

  protected async saveKey(event: Event): Promise<void> {

    event.preventDefault();

    if (this.key().trim() === '') {
      return;
    }

    await this.runKey(async () => {
      await this.assistant.saveKey(this.key());
      this.key.set('');
      this.keySaved.set(true);
    });
  }

  protected async removeKey(): Promise<void> {

    const ok = await confirm(this.dialog, {
      title: 'Sleutel verwijderen?',
      message: 'Claude kan daarna niet meer helpen tot je opnieuw een sleutel koppelt. De sleutel zelf blijft geldig bij Anthropic.',
      confirm: 'Verwijderen',
      danger: true,
    });

    if (ok) {
      await this.runKey(async () => {
        await this.assistant.removeKey();
        this.keySaved.set(false);
      });
    }
  }

  protected async onModel(event: Event): Promise<void> {

    const model = (event.target as HTMLSelectElement).value;

    await this.runKey(() => this.assistant.saveModel(model));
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

  private async runKey(action: () => Promise<void>): Promise<void> {

    this.keyBusy.set(true);
    this.keyError.set(null);

    try {
      await action();
    } catch (error) {
      this.keyError.set(toAppError(error));
    } finally {
      this.keyBusy.set(false);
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
