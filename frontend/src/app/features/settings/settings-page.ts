import { Dialog } from '@angular/cdk/dialog';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, DestroyRef, ElementRef, afterRenderEffect, computed, inject, input, linkedSignal, signal } from '@angular/core';

import { ActionState } from '../../core/state/action-state';
import { AssistantStore, describeProblem } from '../../core/state/assistant-store';
import { AUTO_FETCH_CHOICES, AutoFetchStore } from '../../core/state/auto-fetch-store';
import { ToastStore } from '../../core/state/toast-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { AuditEntry, Backend, EndpointStatus, MCPActions } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { IconName, Icon } from '../../shared/ui/icon';
import { confirm } from '../../shared/ui/confirm-dialog';
import { IdentitySettings } from '../credentials/identity-settings';
import { LoginSettings } from '../credentials/login-settings';
import { ForgeSettings } from '../credentials/forge-settings';
import { SigningSettings } from '../credentials/signing-settings';
import { SshKeySettings } from '../credentials/ssh-key-settings';
import { AutostartSettings } from '../autostart/autostart-settings';
import { NoticeSettings } from '../notices/notice-settings';
import { DiffToolSettings } from './diff-tool-settings';
import { EditorSettings } from './editor-settings';
import { AgentNotes } from './agent-notes';
import { AuditLog } from './audit-log';
import { ACTION_GROUPS, ACTIONS, ASSISTANT_ONLY_ACTIONS, actionOf, offThisWeek, usageByAction, usageText } from './mcp-actions';
import { ShortcutSettings } from './shortcut-settings';
import { SmallThingsSettings } from './small-things-settings';
import { SnapshotSettings } from './snapshot-settings';
import { UpdateSettings } from '../update/update-settings';

type TabId = 'general' | 'tools' | 'sync' | 'shortcuts' | 'credentials' | 'claude' | 'mcp' | 'audit';

/** Een tabblad in de zijbalk, met de zin die bovenaan het tabblad staat. */
interface Tab {
  id: TabId;
  label: string;
  icon: IconName;
  description: string;
}

/** De zijbalk: eerst wat de app zelf doet, dan de verbindingen naar buiten. */
const GROUPS: { label: string; tabs: Tab[] }[] = [
  {
    label: 'App',
    tabs: [
      { id: 'general', label: 'General', icon: 'settings', description: 'Who you commit as, how the app starts, notifications and updates.' },
      { id: 'tools', label: 'Editor and tools', icon: 'file', description: 'The programs the app opens files and diffs in.' },
      { id: 'sync', label: 'Sync and snapshots', icon: 'refresh', description: 'What the app does in the background: fetching from remotes and saving your uncommitted work.' },
      { id: 'shortcuts', label: 'Keyboard shortcuts', icon: 'command', description: 'A shortcut for each command. The command palette (Ctrl+K) finds the rest.' },
    ],
  },
  {
    label: 'Connections',
    tabs: [
      { id: 'credentials', label: 'Credentials', icon: 'key', description: 'Logins, SSH keys and tokens that git and the forges use, and how commits are signed.' },
      { id: 'claude', label: 'Claude', icon: 'sparkles', description: 'Claude in the app: your API key and the model.' },
      { id: 'mcp', label: 'MCP endpoint', icon: 'terminal', description: 'Let Claude Code or another MCP client on this computer read the open repository, and choose what it may change.' },
      { id: 'audit', label: 'Audit log', icon: 'list', description: 'Every action an MCP client or the assistant asked for, and what came of it. It stays on this computer.' },
    ],
  },
];

const TABS: Tab[] = GROUPS.flatMap((group) => group.tabs);

/** In welk tabblad een `?section=` uit de route staat. */
function tabFor(section: string | undefined): TabId {

  switch (section) {
    case 'credentials':
    case 'ssh-keys':
    case 'forges':
    case 'signing':
      return 'credentials';
    case 'editor':
    case 'diff-tool':
    case 'tools':
      return 'tools';
    case 'sync':
    case 'snapshots':
      return 'sync';
    case 'shortcuts':
      return 'shortcuts';
    case 'claude':
      return 'claude';
    case 'mcp':
      return 'mcp';
    case 'audit':
      return 'audit';
    default:
      return 'general';
  }
}

const PROBLEMS: Record<string, string> = {
  portInUse: 'The port is in use or reserved by Windows. Choose another one.',
  token: 'The token cannot be stored on this Windows account.',
};

/**
 * Instellingen, met links een zijbalk van tabbladen in twee groepen en rechts één kolom. App: algemeen (naam en e-mailadres voor
 * commits, opstarten, meldingen, updates), editor en diff-tool, vanzelf ophalen en snapshots, en de sneltoetsen. Verbindingen: de
 * logins en SSH-sleutels van git, Claude (de sleutel en het model), het MCP-endpoint (canvas D30: aan of uit en de poort op één
 * regel, de clients als kaarten, de acties in vier groepen met schakelaars en hoe vaak ze gevraagd werden, de notities van agents),
 * en het auditlog van die acties als eigen tabblad.
 */
@Component({
  selector: 'app-settings-page',
  imports: [
    AgentNotes, AuditLog, DatePipe, DiffToolSettings, EditorSettings, ForgeSettings, Icon, IdentitySettings, LoginSettings, ShortcutSettings, SigningSettings, SmallThingsSettings, SshKeySettings,
    SnapshotSettings,
    UpdateSettings, AutostartSettings, NoticeSettings,
  ],
  templateUrl: './settings-page.html',
  styleUrl: './settings-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SettingsPage {

  private readonly backend = inject(Backend);
  private readonly dialog = inject(Dialog);
  private readonly toasts = inject(ToastStore);
  protected readonly assistant = inject(AssistantStore);
  protected readonly autoFetch = inject(AutoFetchStore);
  protected readonly fetchChoices = AUTO_FETCH_CHOICES;

  /** Naar welk deel te scrollen, uit `?section=` in de route: identity, credentials of ssh-keys. */
  readonly section = input<string>();

  protected readonly groups = GROUPS;
  protected readonly tab = linkedSignal<TabId>(() => tabFor(this.section()));
  /** Het open tabblad, voor de kop boven het tabblad. */
  protected readonly current = computed(() => TABS.find((item) => item.id === this.tab()) ?? TABS[0]);
  protected readonly actions = ACTIONS;
  protected readonly actionGroups = ACTION_GROUPS;
  protected readonly actionOf = actionOf;
  protected readonly assistantActions = [...ACTIONS, ...ASSISTANT_ONLY_ACTIONS];

  protected readonly status = signal<EndpointStatus | null>(null);
  protected readonly audit = signal<AuditEntry[]>([]);
  protected readonly enabled = signal(false);
  protected readonly port = signal('');
  /** De acties van de MCP-server; een fout komt als toast, het formulier houdt zijn waarden. */
  private readonly action = ActionState.toasting(inject(ToastStore));
  private readonly keyAction = new ActionState();
  /** Waarom de stand niet te lezen was; los van de fout van een actie, want lezen loopt buiten een actie. */
  private readonly loadError = signal<AppError | null>(null);

  protected readonly busy = this.action.busy;
  protected readonly error = this.loadError.asReadonly();
  protected readonly key = signal('');
  protected readonly keyBusy = this.keyAction.busy;
  protected readonly keyError = this.keyAction.error;

  protected readonly errorMessage = errorText(this.error, true);
  /** Een afgewezen sleutel (de rest komt als toast, zie `runKey`); het detail zegt waarom: "badKey: …", "offline: …". */
  protected readonly keyErrorMessage = computed(() => {
    const error = this.keyError();

    if (error === null) {
      return null;
    }

    const [problem] = error.detail.split(':', 1);

    return problem === 'badKey' ? 'Anthropic did not accept the key. Check that you copied all of it.' : describeProblem(problem);
  });
  protected readonly portValid = computed(() => /^\d+$/.test(this.port()) && Number(this.port()) >= 1024 && Number(this.port()) <= 65535);
  protected readonly dirty = computed(() => {
    const status = this.status();

    return status !== null && (status.enabled !== this.enabled() || String(status.port) !== this.port());
  });
  /** Wat het endpoint nu doet: een woord voor het label, en wat erachter staat (het adres, of waarom het niet luistert). */
  protected readonly state = computed(() => {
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
  protected readonly onCount = computed(() => ACTIONS.filter((item) => this.status()?.actions[item.key] ?? false).length);
  /** Per groep hoe vaak hij de afgelopen week gevraagd werd, uit het auditlog. */
  private readonly usage = computed(() => usageByAction(this.audit(), this.status()?.groups ?? {}, new Date()));
  /** Het getal naast Audit log in de zijbalk: aanvragen van de afgelopen week tegen een uitgezette groep. */
  private readonly off = computed(() => offThisWeek(this.audit(), new Date()));

  constructor() {

    void this.load();

    const host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;

    afterRenderEffect(() => {
      const section = this.section();

      if (section) {
        host.querySelector(`[id="${CSS.escape(section)}"]`)?.scrollIntoView({ block: 'start' });
      }
    });

    // Een aanroep van een client: de laatste aanroep en het auditlog bijwerken.
    const stop = this.backend.onMcpActivity(() => void this.load(false));

    inject(DestroyRef).onDestroy(stop);
  }

  /** Pijltjestoetsen, Home en End wisselen van tabblad en zetten de focus mee. De zijbalk staat verticaal, maar in een smal venster horizontaal: beide richtingen werken. */
  protected onTabKey(event: KeyboardEvent): void {

    const index = TABS.findIndex((item) => item.id === this.tab());
    const target = { ArrowDown: index + 1, ArrowRight: index + 1, ArrowUp: index - 1, ArrowLeft: index - 1, Home: 0, End: TABS.length - 1 }[event.key];

    if (target === undefined) {
      return;
    }

    event.preventDefault();

    const next = TABS[(target + TABS.length) % TABS.length];

    this.tab.set(next.id);
    (event.currentTarget as HTMLElement).closest('[role="tablist"]')?.querySelector<HTMLElement>(`#tab-${next.id}`)?.focus();
  }

  /** Wat er naast een tabblad in de zijbalk staat; alleen bij Audit log, en alleen als er iets tegen een uitgezette groep aanliep. */
  protected badge(id: TabId): string {

    return id === 'audit' && this.off() > 0 ? `${this.off()} off` : '';
  }

  /** De tekst rechts naast een actie: hoe vaak hij deze week gevraagd werd. */
  protected usageOf(key: keyof MCPActions): { text: string; warn: boolean } {

    return usageText(this.usage().get(key), this.status()?.actions[key] ?? false);
  }

  /** De schakelaar zet het endpoint meteen aan of uit, op de bewaarde poort; een gewijzigde poort wacht op Save. */
  protected async onEnabled(event: Event): Promise<void> {

    const status = this.status();
    const enabled = (event.target as HTMLInputElement).checked;

    this.enabled.set(enabled);

    if (status !== null) {
      await this.run(async () => this.apply(await this.backend.saveMcp(enabled, status.port), false));
    }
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

  /** Zet één groep aan, vanuit het auditlog. */
  protected async turnOn(key: keyof MCPActions): Promise<void> {

    await this.saveActions((actions) => ({ ...actions, [key]: true }));
  }

  /**
   * Read only zet elke groep voor een MCP-client uit, Allow all alles aan (na bevestiging). De groep van de assistent blijft zoals hij was:
   * die hoort bij Claude.
   */
  protected async setAll(on: boolean): Promise<void> {

    if (on) {
      const ok = await confirm(this.dialog, {
        title: 'Allow every action?',
        message: `A client can then ask for all ${ACTIONS.length} actions, including push, rebase and bisect. Each one still waits for your yes in the app.`,
        confirm: 'Allow all',
      });

      if (!ok) {
        return;
      }
    }

    await this.saveActions((actions) => ({ ...actions, ...Object.fromEntries(ACTIONS.map((item) => [item.key, on])) }));
  }

  protected async toggleAction(key: keyof MCPActions, event: Event): Promise<void> {

    const on = (event.target as HTMLInputElement).checked;

    await this.saveActions((actions) => ({ ...actions, [key]: on }));
  }

  private async saveActions(change: (actions: MCPActions) => MCPActions): Promise<void> {

    const status = this.status();

    if (status === null) {
      return;
    }

    const actions = change(status.actions);

    await this.run(async () => this.apply(await this.backend.saveMcpActions(actions), false));
  }

  protected onAutoFetch(event: Event): void {

    this.autoFetch.minutes.set(Number((event.target as HTMLSelectElement).value));
  }

  protected onKey(event: Event): void {

    this.key.set((event.target as HTMLInputElement).value);
  }

  protected async saveKey(event: Event): Promise<void> {

    event.preventDefault();

    if (this.key().trim() === '') {
      return;
    }

    await this.runKey(async () => {
      await this.assistant.saveKey(this.key());
      this.key.set('');
      this.toasts.success('Checked and saved the key.');
    });
  }

  protected async removeKey(): Promise<void> {

    const ok = await confirm(this.dialog, {
      title: 'Delete key?',
      message: 'Claude can no longer help until you connect a key again. The key itself stays valid at Anthropic.',
      confirm: 'Delete',
      danger: true,
    });

    if (ok) {
      await this.runKey(() => this.assistant.removeKey());
    }
  }

  protected async toggleAssistantAction(key: keyof MCPActions, event: Event): Promise<void> {

    const status = this.assistant.status();

    if (status === null) {
      return;
    }

    const actions = { ...status.actions, [key]: (event.target as HTMLInputElement).checked };

    await this.runKey(() => this.assistant.saveActions(actions));
  }

  protected async onModel(event: Event): Promise<void> {

    const model = (event.target as HTMLSelectElement).value;

    await this.runKey(() => this.assistant.saveModel(model));
  }

  protected async copy(client: 'claudeCode' | 'claudeDesktop'): Promise<void> {

    await this.run(async () => {
      await this.backend.copyMcpConfig(client);

      const what = client === 'claudeCode' ? 'The command for Claude Code' : 'The configuration for Claude Desktop';

      this.toasts.success(`${what} is on the clipboard, with the token. After a minute, the app removes it again.`);
    });
  }

  protected async renew(): Promise<void> {

    const ok = await confirm(this.dialog, {
      title: 'Renew token?',
      message: 'Clients with the old token can no longer connect; give them the new configuration.',
      confirm: 'Renew',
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

  /** Een actie op de sleutel. Een afgewezen sleutel hoort bij het veld en blijft daar staan; elke andere fout komt als toast. */
  private async runKey(action: () => Promise<void>): Promise<void> {

    await this.keyAction.run(action, {
      report: (error) => {
        if (error.code === 'assistant_key_rejected') {
          return true;
        }

        this.toasts.failure(error);

        return false;
      },
    });
  }

  private async run(action: () => Promise<void>): Promise<void> {

    this.loadError.set(null);

    await this.action.run(action);
  }
}
