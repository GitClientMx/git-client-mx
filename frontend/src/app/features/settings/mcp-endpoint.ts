import { Dialog } from '@angular/cdk/dialog';
import { DestroyRef, Injectable, computed, inject, signal } from '@angular/core';

import { ActionState } from '../../core/state/action-state';
import { ToastStore } from '../../core/state/toast-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Approval, AuditEntry, Backend, BackendEvent, EndpointStatus, MCPActions, McpConfigKind } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { inputChecked } from '../../shared/format';
import { confirm } from '../../shared/ui/confirm-dialog';
import { clientLabel } from './mcp-clients';
import { ACTIONS, offThisWeek, usageByAction, usageText } from './mcp-actions';

const PROBLEMS: Record<string, string> = {
  portInUse: 'The port is in use or reserved by Windows. Choose another one.',
  token: 'The token cannot be stored on this Windows account.',
};

/**
 * De stand van het MCP-endpoint voor Settings: aan of uit, de poort, de clients en hoe ze bevestigen, de acties en het
 * auditlog, met wat je eraan verandert. De tabbladen MCP endpoint en Audit log delen hem; Settings biedt hem aan
 * (`providers`), zodat hij laadt zolang Settings open is en een aanroep van een client hem bijwerkt.
 */
@Injectable()
export class McpEndpoint {

  private readonly backend = inject(Backend);
  private readonly dialog = inject(Dialog);
  private readonly toasts = inject(ToastStore);

  readonly status = signal<EndpointStatus | null>(null);
  readonly audit = signal<AuditEntry[]>([]);
  readonly enabled = signal(false);
  readonly port = signal('');
  /** De acties van de MCP-server; een fout komt als toast, het formulier houdt zijn waarden. */
  private readonly action = ActionState.toasting(this.toasts);
  /** Waarom de stand niet te lezen was; los van de fout van een actie, want lezen loopt buiten een actie. */
  private readonly loadError = signal<AppError | null>(null);

  readonly busy = this.action.busy;
  readonly errorMessage = errorText(this.loadError, true);
  readonly portValid = computed(() => /^\d+$/.test(this.port()) && Number(this.port()) >= 1024 && Number(this.port()) <= 65535);
  readonly dirty = computed(() => {
    const status = this.status();

    return status !== null && (status.enabled !== this.enabled() || String(status.port) !== this.port());
  });
  /** Wat het endpoint nu doet: een woord voor het label, en wat erachter staat (het adres, of waarom het niet luistert). */
  readonly state = computed(() => {
    const status = this.status();

    if (status === null) {
      return { text: 'Loading…', tone: 'muted', detail: '' };
    }

    if (!status.enabled) {
      return { text: 'Off', tone: 'muted', detail: 'Turn it on to let a client on this computer connect.' };
    }

    if (status.running) {
      return { text: 'Listening', tone: 'ok', detail: status.url };
    }

    return { text: 'Not listening', tone: 'problem', detail: PROBLEMS[status.problem] ?? status.detail };
  });
  /** Hoeveel van de acties voor een MCP-client aan staan. */
  readonly onCount = computed(() => ACTIONS.filter((item) => this.status()?.actions[item.key] ?? false).length);
  /** Per groep hoe vaak hij de afgelopen week gevraagd werd, uit het auditlog. */
  private readonly usage = computed(() => usageByAction(this.audit(), this.status()?.groups ?? {}, new Date()));
  /** Aanvragen van de afgelopen week tegen een uitgezette groep, voor het getal naast Audit log. */
  readonly off = computed(() => offThisWeek(this.audit(), new Date()));

  constructor() {

    void this.load();

    // Een aanroep van een client: de laatste aanroep en het auditlog bijwerken.
    const stop = this.backend.on(BackendEvent.McpActivity, () => void this.load(false));

    inject(DestroyRef).onDestroy(stop);
  }

  /** De tekst rechts naast een actie: hoe vaak hij deze week gevraagd werd. */
  usageOf(key: keyof MCPActions): { text: string; warn: boolean } {

    return usageText(this.usage().get(key), this.status()?.actions[key] ?? false);
  }

  /** De schakelaar zet het endpoint meteen aan of uit, op de bewaarde poort; een gewijzigde poort wacht op Save. */
  async onEnabled(event: Event): Promise<void> {

    const status = this.status();
    const enabled = inputChecked(event);

    this.enabled.set(enabled);

    if (status !== null) {
      await this.run(async () => this.apply(await this.backend.saveMcp(enabled, status.port), false));
    }
  }

  onPort(value: string): void {

    this.port.set(value.trim());
  }

  async save(event?: Event): Promise<void> {

    event?.preventDefault();

    if (!this.portValid()) {
      return;
    }

    await this.run(async () => this.apply(await this.backend.saveMcp(this.enabled(), Number(this.port()))));
  }

  /** Zet één groep aan, vanuit het auditlog. */
  async turnOn(key: keyof MCPActions): Promise<void> {

    await this.saveActions((actions) => ({ ...actions, [key]: true }));
  }

  /**
   * Read only zet elke groep voor een MCP-client uit, Allow all alles aan (na bevestiging). De groep van de assistent blijft zoals hij was:
   * die hoort bij Claude.
   */
  async setAll(on: boolean): Promise<void> {

    if (on) {
      const ok = await confirm(this.dialog, {
        title: 'Allow every action?',
        message: `A client can then ask for all ${ACTIONS.length} actions, including push, rebase and bisect. Each one still waits for your yes.`,
        confirm: 'Allow all',
      });

      if (!ok) {
        return;
      }
    }

    await this.saveActions((actions) => ({ ...actions, ...Object.fromEntries(ACTIONS.map((item) => [item.key, on])) }));
  }

  async toggleAction(key: keyof MCPActions, event: Event): Promise<void> {

    const on = inputChecked(event);

    await this.saveActions((actions) => ({ ...actions, [key]: on }));
  }

  /** Zet list_repositories aan of uit: de leestool die de repositories van de gebruiker bij een forge toont. */
  async toggleRepositories(event: Event): Promise<void> {

    const on = inputChecked(event);

    await this.run(async () => this.apply(await this.backend.saveMcpRepositories(on), false));
  }

  /** Kiest waar een actie van een client bevestigd wordt: in de app, in de client, of met de eigen vraag van de client. */
  async chooseApproval(client: string, event: Event): Promise<void> {

    const approval = (event.target as HTMLSelectElement).value as Approval;

    await this.run(async () => this.apply(await this.backend.setMcpApproval(client, approval), false));
  }

  /** Zet de configuratie op het klembord: met het gedeelde token, of met `holder` met het eigen token van die vertrouwde client. */
  async copy(kind: McpConfigKind, holder = ''): Promise<void> {

    await this.run(async () => {
      await this.backend.copyMcpConfig(kind, holder);

      const what = kind === 'claudeCode' ? 'The command for Claude Code' : 'The configuration for Claude Desktop';
      const token = holder === '' ? 'the token' : `the own token of ${clientLabel(holder)}`;

      this.toasts.success(`${what} is on the clipboard, with ${token}. After a minute, the app removes it again.`);
    });
  }

  async renew(): Promise<void> {

    const ok = await confirm(this.dialog, {
      title: 'Renew token?',
      message: 'Clients with the old token can no longer connect, and trusted programs lose their own token too; give them all the new configuration.',
      confirm: 'Renew',
      danger: true,
    });

    if (ok) {
      await this.run(async () => this.apply(await this.backend.renewMcpToken(), false));
    }
  }

  private async saveActions(change: (actions: MCPActions) => MCPActions): Promise<void> {

    const status = this.status();

    if (status === null) {
      return;
    }

    const actions = change(status.actions);

    await this.run(async () => this.apply(await this.backend.saveMcpActions(actions), false));
  }

  private async load(form = true): Promise<void> {

    try {
      const [status, audit] = await Promise.all([this.backend.mcpStatus(), this.backend.mcpAuditLog()]);

      this.apply(status, form);
      this.audit.set(audit);
    } catch (error) {
      this.loadError.set(toAppError(error));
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

  /** Een actie op het endpoint; een fout komt als toast. */
  private async run(action: () => Promise<void>): Promise<void> {

    this.loadError.set(null);

    await this.action.run(action);
  }
}
