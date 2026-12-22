import { Dialog } from '@angular/cdk/dialog';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, DestroyRef, ElementRef, afterRenderEffect, computed, inject, input, linkedSignal, signal } from '@angular/core';

import { tabKey } from '../../shared/ui/keys';
import { ActionState } from '../../core/state/action-state';
import { AUTO_FETCH_CHOICES, AutoFetchStore } from '../../core/state/auto-fetch-store';
import { DictationStore } from '../../core/state/dictation-store';
import { ToastStore } from '../../core/state/toast-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Approval, AuditEntry, Backend, BackendEvent, ClientChoice, EndpointStatus, MCPActions, McpConfigKind } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { IconName, Icon } from '../../shared/ui/icon';
import { confirm } from '../../shared/ui/confirm-dialog';
import { IdentitySettings } from '../credentials/identity-settings';
import { LoginSettings } from '../credentials/login-settings';
import { ForgeSettings } from '../credentials/forge-settings';
import { CredentialTiles } from '../credentials/credential-tiles';
import { SigningSettings } from '../credentials/signing-settings';
import { SshKeySettings } from '../credentials/ssh-key-settings';
import { AutostartSettings } from '../autostart/autostart-settings';
import { NoticeSettings } from '../notices/notice-settings';
import { ScheduleSettings } from './schedule-settings';
import { DictationSettings } from './dictation-settings';
import { DiffToolSettings } from './diff-tool-settings';
import { EditorSettings } from './editor-settings';
import { AgentNotes } from './agent-notes';
import { AuditLog } from './audit-log';
import { ACTION_GROUPS, ACTIONS, actionOf, offThisWeek, usageByAction, usageText } from './mcp-actions';
import { ShortcutSettings } from './shortcut-settings';
import { AiSettings } from './ai-settings';
import { SnapshotSettings } from './snapshot-settings';
import { UpdateSettings } from '../update/update-settings';
import { ChangedText, InputText } from '../../shared/ui/field-events';
import { inputChecked } from '../../shared/format';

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
      {
        id: 'claude',
        label: 'AI assistance',
        icon: 'sparkles',
        description:
          'When you get stuck, the AI looks around with read-only git commands and proposes a plan. Nothing happens until you approve it, and the app makes a restore point first. '
          + 'Claude, Mistral, OpenAI, Gemini or a model on this computer, chosen per task.',
      },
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
    AgentNotes,
    AuditLog,
    CredentialTiles,
    DatePipe,
    DictationSettings,
    DiffToolSettings,
    EditorSettings,
    ForgeSettings,
    Icon,
    IdentitySettings,
    LoginSettings,
    ShortcutSettings,
    SigningSettings,
    AiSettings,
    SshKeySettings,
    SnapshotSettings,
    UpdateSettings,
    AutostartSettings,
    NoticeSettings,
    ScheduleSettings,
    InputText,
    ChangedText,
  ],
  templateUrl: './settings-page.html',
  styleUrls: ['./settings-card.scss', './settings-page.scss'],
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SettingsPage {

  private readonly backend = inject(Backend);
  private readonly dialog = inject(Dialog);
  private readonly toasts = inject(ToastStore);
  protected readonly autoFetch = inject(AutoFetchStore);
  protected readonly fetchChoices = AUTO_FETCH_CHOICES;
  protected readonly dictation = inject(DictationStore);

  /** Naar welk deel te scrollen, uit `?section=` in de route: identity, credentials of ssh-keys. */
  readonly section = input<string>();

  protected readonly groups = GROUPS;
  protected readonly tab = linkedSignal<TabId>(() => tabFor(this.section()));
  /** Het open tabblad, voor de kop boven het tabblad. */
  protected readonly current = computed(() => TABS.find((item) => item.id === this.tab()) ?? TABS[0]);
  protected readonly actions = ACTIONS;
  protected readonly actionGroups = ACTION_GROUPS;
  protected readonly actionOf = actionOf;

  /** Wat de tegels boven Credentials tonen (canvas D47); `null` zolang het onderdeel nog laadt. */
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  protected readonly loginCount = signal<number | null>(null);
  protected readonly keyCount = signal<number | null>(null);
  protected readonly forgeTokens = signal<{ withToken: number; total: number } | null>(null);
  protected readonly signing = signal<{ on: boolean; detail: string } | null>(null);

  protected readonly status = signal<EndpointStatus | null>(null);
  protected readonly audit = signal<AuditEntry[]>([]);
  protected readonly enabled = signal(false);
  protected readonly port = signal('');
  /** De acties van de MCP-server; een fout komt als toast, het formulier houdt zijn waarden. */
  private readonly action = ActionState.toasting(inject(ToastStore));
  /** Waarom de stand niet te lezen was; los van de fout van een actie, want lezen loopt buiten een actie. */
  private readonly loadError = signal<AppError | null>(null);

  protected readonly busy = this.action.busy;
  protected readonly error = this.loadError.asReadonly();

  protected readonly errorMessage = errorText(this.error, true);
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
    void this.dictation.load();

    const host = this.host;

    afterRenderEffect(() => {
      const section = this.section();

      if (section) {
        host.querySelector(`[id="${CSS.escape(section)}"]`)?.scrollIntoView({ block: 'start' });
      }
    });

    // Een aanroep van een client: de laatste aanroep en het auditlog bijwerken.
    const stop = this.backend.on(BackendEvent.McpActivity, () => void this.load(false));

    inject(DestroyRef).onDestroy(stop);
  }

  /** Pijltjestoetsen, Home en End wisselen van tabblad en zetten de focus mee. De zijbalk staat verticaal, maar in een smal venster horizontaal: beide richtingen werken. */
  protected onTabKey(event: KeyboardEvent): void {

    const next = tabKey(event, TABS.map((item) => item.id), this.tab(), (id) => `tab-${id}`, true);

    if (next !== null) {
      this.tab.set(next);
    }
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
    const enabled = inputChecked(event);

    this.enabled.set(enabled);

    if (status !== null) {
      await this.run(async () => this.apply(await this.backend.saveMcp(enabled, status.port), false));
    }
  }

  protected onPort(value: string): void {

    this.port.set(value.trim());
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
        message: `A client can then ask for all ${ACTIONS.length} actions, including push, rebase and bisect. Each one still waits for your yes.`,
        confirm: 'Allow all',
      });

      if (!ok) {
        return;
      }
    }

    await this.saveActions((actions) => ({ ...actions, ...Object.fromEntries(ACTIONS.map((item) => [item.key, on])) }));
  }

  protected async toggleAction(key: keyof MCPActions, event: Event): Promise<void> {

    const on = inputChecked(event);

    await this.saveActions((actions) => ({ ...actions, [key]: on }));
  }

  /** Zet list_repositories aan of uit: de leestool die de repositories van de gebruiker bij een forge toont. */
  protected async toggleRepositories(event: Event): Promise<void> {

    const on = inputChecked(event);

    await this.run(async () => this.apply(await this.backend.saveMcpRepositories(on), false));
  }

  /** Kiest waar een actie van een client bevestigd wordt: in de app, in de client, of met de eigen vraag van de client. */
  protected async chooseApproval(client: string, event: Event): Promise<void> {

    const approval = (event.target as HTMLSelectElement).value as Approval;

    await this.run(async () => this.apply(await this.backend.setMcpApproval(client, approval), false));
  }

  /** Wat er onder een client staat, in gewone taal: wat de keuze betekent, en of hij de vraag van de app kan tonen. */
  protected clientHint(client: ClientChoice): string {

    if (client.approval === 'trust' && !client.usesOwnToken) {
      return 'Until the program connects with its own token, this app asks you. Give it the configuration below in place of its old one, then restart it.';
    }

    if (client.approval === 'trust') {
      return 'You say yes or no in the program itself. This app still asks for things that cannot be undone, such as push, and for everything that goes to the forge.';
    }

    if (client.approval === 'ask') {
      return 'The program shows you the same question as this app would, with all the details.';
    }

    if (!client.seen) {
      return 'A window in this app asks you. Not connected since this app started.';
    }

    return client.canAsk
      ? 'A window in this app asks you. This program could also show the question itself.'
      : 'A window in this app asks you. This program cannot show the question of this app.';
  }

  /** Voor welke soort client de app de configuratie van een vertrouwde client maakt: bij een bekende naam die ene, anders beide. */
  protected configKinds(name: string): readonly { kind: McpConfigKind; label: string }[] {

    const code = { kind: 'claudeCode', label: 'Copy command for Claude Code' } as const;
    const desktop = { kind: 'claudeDesktop', label: 'Copy configuration for Claude Desktop' } as const;

    if (name === 'claude-code') {
      return [code];
    }

    const lower = name.toLowerCase();

    if (lower.includes('vibe')) {
      return [{ kind: 'vibe', label: 'Copy command for Mistral Vibe' }];
    }

    if (lower.includes('gemini')) {
      return [{ kind: 'gemini', label: 'Copy command for Gemini CLI' }];
    }

    if (lower.includes('codex')) {
      return [{ kind: 'codex', label: 'Copy configuration for Codex' }];
    }

    if (name.startsWith('claude-ai') || name.startsWith('local-agent-mode-')) {
      return [desktop];
    }

    return [code, desktop];
  }

  /** Een herkenbare naam voor een bekende client; anders de naam die hij zichzelf gaf. */
  protected clientLabel(name: string): string {

    if (name === 'claude-code') {
      return 'Claude Code';
    }

    if (name.startsWith('claude-ai')) {
      return 'Claude Desktop (chat)';
    }

    if (name.startsWith('local-agent-mode-')) {
      return 'Claude Desktop (agent mode)';
    }

    return name;
  }

  private async saveActions(change: (actions: MCPActions) => MCPActions): Promise<void> {

    const status = this.status();

    if (status === null) {
      return;
    }

    const actions = change(status.actions);

    await this.run(async () => this.apply(await this.backend.saveMcpActions(actions), false));
  }

  protected onAutoFetch(value: string): void {

    this.autoFetch.minutes.set(Number(value));
  }

  /** Een tegel boven Credentials: naar die kaart. */
  protected jump(id: string): void {

    this.host.querySelector(`[id="${id}"]`)?.scrollIntoView({ block: 'start', behavior: 'smooth' });
  }

  /** Zet de configuratie op het klembord: met het gedeelde token, of met `holder` met het eigen token van die vertrouwde client. */
  protected async copy(kind: McpConfigKind, holder = ''): Promise<void> {

    await this.run(async () => {
      await this.backend.copyMcpConfig(kind, holder);

      const what = kind === 'claudeCode' ? 'The command for Claude Code' : 'The configuration for Claude Desktop';
      const token = holder === '' ? 'the token' : `the own token of ${this.clientLabel(holder)}`;

      this.toasts.success(`${what} is on the clipboard, with ${token}. After a minute, the app removes it again.`);
    });
  }

  protected async renew(): Promise<void> {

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

  /** Een actie op de sleutel. Een afgewezen sleutel hoort bij het veld en blijft daar staan; elke andere fout komt als toast. */
  private async run(action: () => Promise<void>): Promise<void> {

    this.loadError.set(null);

    await this.action.run(action);
  }
}
