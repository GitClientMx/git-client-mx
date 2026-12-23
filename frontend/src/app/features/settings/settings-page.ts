import { ChangeDetectionStrategy, Component, ElementRef, afterRenderEffect, computed, inject, input, linkedSignal, signal } from '@angular/core';

import { tabKey } from '../../shared/ui/keys';
import { AUTO_FETCH_CHOICES, AutoFetchStore } from '../../core/state/auto-fetch-store';
import { DictationStore } from '../../core/state/dictation-store';
import { IconName, Icon } from '../../shared/ui/icon';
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
import { AuditLog } from './audit-log';
import { McpEndpoint } from './mcp-endpoint';
import { McpSettings } from './mcp-settings';
import { ShortcutSettings } from './shortcut-settings';
import { AiSettings } from './ai-settings';
import { SnapshotSettings } from './snapshot-settings';
import { UpdateSettings } from '../update/update-settings';
import { ChangedText } from '../../shared/ui/field-events';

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
    AuditLog,
    CredentialTiles,
    DictationSettings,
    DiffToolSettings,
    EditorSettings,
    ForgeSettings,
    Icon,
    IdentitySettings,
    LoginSettings,
    McpSettings,
    ShortcutSettings,
    SigningSettings,
    AiSettings,
    SshKeySettings,
    SnapshotSettings,
    UpdateSettings,
    AutostartSettings,
    NoticeSettings,
    ScheduleSettings,
    ChangedText,
  ],
  templateUrl: './settings-page.html',
  styleUrls: ['./settings-card.scss', './settings-page.scss'],
  providers: [McpEndpoint],
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SettingsPage {

  /** Het MCP-endpoint, gedeeld door de tabbladen MCP endpoint en Audit log. */
  protected readonly endpoint = inject(McpEndpoint);
  protected readonly autoFetch = inject(AutoFetchStore);
  protected readonly fetchChoices = AUTO_FETCH_CHOICES;
  protected readonly dictation = inject(DictationStore);

  /** Naar welk deel te scrollen, uit `?section=` in de route: identity, credentials of ssh-keys. */
  readonly section = input<string>();

  protected readonly groups = GROUPS;
  protected readonly tab = linkedSignal<TabId>(() => tabFor(this.section()));
  /** Het open tabblad, voor de kop boven het tabblad. */
  protected readonly current = computed(() => TABS.find((item) => item.id === this.tab()) ?? TABS[0]);

  /** Wat de tegels boven Credentials tonen (canvas D47); `null` zolang het onderdeel nog laadt. */
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  protected readonly loginCount = signal<number | null>(null);
  protected readonly keyCount = signal<number | null>(null);
  protected readonly forgeTokens = signal<{ withToken: number; total: number } | null>(null);
  protected readonly signing = signal<{ on: boolean; detail: string } | null>(null);

  constructor() {

    void this.dictation.load();

    const host = this.host;

    afterRenderEffect(() => {
      const section = this.section();

      if (section) {
        host.querySelector(`[id="${CSS.escape(section)}"]`)?.scrollIntoView({ block: 'start' });
      }
    });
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

    const off = this.endpoint.off();

    return id === 'audit' && off > 0 ? `${off} off` : '';
  }

  protected onAutoFetch(value: string): void {

    this.autoFetch.minutes.set(Number(value));
  }

  /** Een tegel boven Credentials: naar die kaart. */
  protected jump(id: string): void {

    this.host.querySelector(`[id="${id}"]`)?.scrollIntoView({ block: 'start', behavior: 'smooth' });
  }
}
