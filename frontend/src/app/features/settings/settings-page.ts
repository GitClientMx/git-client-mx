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
import { ShortcutSettings } from './shortcut-settings';
import { SmallThingsSettings } from './small-things-settings';
import { SnapshotSettings } from './snapshot-settings';
import { UpdateSettings } from '../update/update-settings';

/** Een groep acties die een MCP-client mag vragen. */
interface ActionOption {
  key: keyof MCPActions;
  label: string;
  hint: string;
}

const ACTIONS: ActionOption[] = [
  { key: 'stage', label: 'Stage and unstage', hint: 'Whole files into or out of the index.' },
  { key: 'commit', label: 'Commit', hint: 'A commit of what is staged, with the message the client suggests.' },
  { key: 'branches', label: 'Switch and create branches', hint: 'Switch to an existing branch, or create a new one.' },
  { key: 'sync', label: 'Fetch, pull and push', hint: 'Sync with the remote. Push publishes your commits.' },
  { key: 'stash', label: 'Stash', hint: 'Put changes in a stash, apply a stash, or drop one (Undo brings it back).' },
  { key: 'history', label: 'Cherry-pick and revert', hint: 'Apply or undo one commit on the current branch. Conflicts are left for you.' },
  { key: 'undo', label: 'Undo', hint: 'Undo an action from the Undo list, such as a commit, a merge or a dropped stash.' },
  { key: 'snapshots', label: 'Restore snapshots', hint: 'Put a snapshot of uncommitted work back in the working tree. It never overwrites newer changes.' },
  { key: 'notes', label: 'Write notes', hint: 'Let agents write notes in the shared notebook of the repository. Reading the notes is always allowed.' },
  { key: 'issues', label: 'Create and close issues', hint: 'Let agents create or close an issue on the forge, using the token you stored in this app. They never see the token.' },
  { key: 'rebase', label: 'Fold into earlier commits and rebase', hint: 'Let agents fold staged changes into earlier commits or rebase agent branches. Pushed commits are never rewritten.' },
  { key: 'merge', label: 'Merge into the current branch', hint: 'Let agents merge a branch or tag into the current branch. You see a trial merge first, and conflicts stay yours.' },
  { key: 'forge', label: 'Pull requests and comments', hint: 'Let agents open a pull request (it pushes the branch, never forced) or comment on one, with your stored token.' },
  { key: 'bisect', label: 'Bisect: search for the commit that broke something', hint: 'Let agents start, mark, run and stop a bisect. It checks out other commits and runs your tests on old code.' },
];

/** Wat alleen de assistent mag voorstellen: een MCP-client krijgt dit nooit, ook niet als het aan staat. */
const ASSISTANT_ONLY_ACTIONS: ActionOption[] = [
  {
    key: 'agents',
    label: 'Start and clean up agents',
    hint: 'Start Claude Code agents in new worktrees (at most three at once), queue their branches, and remove worktrees that are done. You read the task in the plan first.',
  },
];

type TabId = 'general' | 'tools' | 'sync' | 'shortcuts' | 'credentials' | 'claude' | 'mcp';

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
      { id: 'mcp', label: 'MCP endpoint', icon: 'terminal', description: 'Let Claude Code or another MCP client read the open repository, and choose what it may change.' },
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
 * logins en SSH-sleutels van git, Claude (de sleutel en het model), en het MCP-endpoint (aan of uit, poort, configuratie kopiëren,
 * token), welke acties een client mag vragen, en het auditlog van die acties.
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
  protected readonly assistantActions = [...ACTIONS, ...ASSISTANT_ONLY_ACTIONS];

  protected readonly status = signal<EndpointStatus | null>(null);
  protected readonly audit = signal<AuditEntry[]>([]);
  protected readonly enabled = signal(false);
  protected readonly port = signal('');
  /** De acties van de MCP-server; een fout komt als toast, het formulier houdt zijn waarden. */
  private readonly action = new ActionState(inject(ToastStore));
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
  /** Wat het endpoint nu doet, in een zin. */
  protected readonly state = computed(() => {
    const status = this.status();

    if (status === null) {
      return { text: 'Loading…', tone: 'muted' };
    }

    if (!status.enabled) {
      return { text: 'Off', tone: 'muted' };
    }

    if (status.running) {
      return { text: `Listening on ${status.url}`, tone: 'ok' };
    }

    return { text: `On, but not listening. ${PROBLEMS[status.problem] ?? status.detail}`, tone: 'problem' };
  });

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
