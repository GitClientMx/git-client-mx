import { Dialog } from '@angular/cdk/dialog';
import { Overlay } from '@angular/cdk/overlay';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject } from '@angular/core';
import { Router, RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';

import { AssistantStore } from './core/state/assistant-store';
import { AutoFetchStore } from './core/state/auto-fetch-store';
import { HealthStore } from './core/state/health-store';
import { MergeQueueStore } from './core/state/merge-queue-store';
import { ChangesStore } from './core/state/changes-store';
import { RemoteUrlStore } from './core/state/remote-url-store';
import { RepositoryStore } from './core/state/repository-store';
import { StashStore } from './core/state/stash-store';
import { SystemStore } from './core/state/system-store';
import { TerminalStore } from './core/state/terminal-store';
import { UpdateStore } from './core/state/update-store';
import { WorktreeStore } from './core/state/worktree-store';
import { Theme, ThemeService } from './core/theme/theme.service';
import { Backend } from './core/wails/backend';
import { AssistantPanel } from './features/assistant/assistant-panel';
import { buildDossiers } from './features/dossiers/dossier-list';
import { McpBridge } from './features/mcp/mcp-bridge';
import { openPalette } from './features/palette/command-palette';
import { Commands } from './features/palette/commands';
import { McpPrompter } from './features/mcp/mcp-confirm';
import { OperationBar } from './features/operation/operation-bar';
import { BranchMenu } from './features/shell/branch-menu';
import { RepositoryTabs } from './features/shell/repository-tabs';
import { RepositoryMenu } from './features/shell/repository-menu';
import { HealthNotice } from './features/health/health-notice';
import { StashNotice } from './features/stash/stash-notice';
import { UndoBar } from './features/undo/undo-bar';
import { UndoMenu } from './features/undo/undo-menu';
import { AskpassPrompter } from './features/sync/askpass-dialog';
import { SyncBar } from './features/sync/sync-bar';
import { SyncError } from './features/sync/sync-error';
import { TerminalPanel } from './features/terminal/terminal-panel';
import { openUpdateDialog } from './features/update/update-dialog';
import { Icon, IconName } from './shared/ui/icon';
import { Splitter } from './shared/ui/splitter';
import { TextMenu } from './shared/ui/text-menu';

const THEME_LABELS: Record<Theme, string> = { system: 'System', light: 'Light', dark: 'Dark' };
/** De handleiding, op Codeberg Pages (zie .forgejo/workflows/site.yml). */
export const GUIDE_URL = 'https://martijnschimmel.codeberg.page/git-client-mx/';

const THEME_ICONS: Record<Theme, IconName> = { system: 'theme-system', light: 'theme-light', dark: 'theme-dark' };

/**
 * De app-shell: bovenaan de top bar (repository, branch, synchroniseren, Claude, thema en
 * instellingen), daaronder de tabs van de weergaven en de actieve weergave, rechts het paneel van
 * Claude als het open is, daaronder de terminals van de app als die er zijn, en onderaan een
 * statusbalk.
 */
@Component({
  selector: 'app-root',
  imports: [
    RouterOutlet, RouterLink, RouterLinkActive, RepositoryTabs, RepositoryMenu, BranchMenu, SyncBar, SyncError, StashNotice, HealthNotice, UndoBar, UndoMenu, OperationBar,
    AssistantPanel, TerminalPanel, Icon, Splitter, TextMenu,
  ],
  templateUrl: './app.html',
  styleUrl: './app.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '(document:keydown)': 'onKeydown($event)' },
})
export class App {

  protected readonly system = inject(SystemStore);
  protected readonly repository = inject(RepositoryStore);
  protected readonly theme = inject(ThemeService);
  protected readonly assistant = inject(AssistantStore);
  protected readonly autoFetch = inject(AutoFetchStore);
  // Vanaf het begin: de controle bij het openen van een repository.
  protected readonly health = inject(HealthStore);
  protected readonly remoteUrl = inject(RemoteUrlStore);
  protected readonly updates = inject(UpdateStore);
  // Vanaf het begin: de uitvoer van een nieuwe terminal komt al voor de terminal zelf.
  protected readonly terminals = inject(TerminalStore);
  private readonly backend = inject(Backend);
  private readonly commands = inject(Commands);
  private readonly dialog = inject(Dialog);
  private readonly overlay = inject(Overlay);
  private readonly router = inject(Router);
  private readonly changes = inject(ChangesStore);
  private readonly stashes = inject(StashStore);
  private readonly worktrees = inject(WorktreeStore);
  private readonly queue = inject(MergeQueueStore);

  /** Hoeveel dossiers op de gebruiker wachten: de telling bij de tab Dossiers. */
  private readonly yourTurn = computed(
    () =>
      buildDossiers({
        worktrees: this.worktrees.worktrees(),
        queue: this.queue.items(),
        status: this.changes.status(),
        base: this.worktrees.base() || this.queue.base() || 'main',
      }).yourTurn.length,
  );

  /**
   * De weergaven, met bij Dossiers wat op de gebruiker wacht en bij Wijzigingen het aantal
   * gewijzigde bestanden. Dossiers staat voorop: daar begint richting D (docs/ONTWERP-DOSSIERS.md).
   */
  protected readonly views = computed<{ path: string; label: string; icon: IconName; count: number }[]>(() => [
    { path: '/dossiers', label: 'Dossiers', icon: 'inbox', count: this.yourTurn() },
    { path: '/changes', label: 'Changes', icon: 'changes', count: this.changes.status()?.files.length ?? 0 },
    { path: '/history', label: 'History', icon: 'history', count: 0 },
    { path: '/branches', label: 'Branches', icon: 'branch', count: 0 },
    { path: '/stashes', label: 'Stashes', icon: 'stash', count: this.stashes.stashes().length },
    { path: '/worktrees', label: 'Worktrees', icon: 'worktree', count: this.worktrees.others().length },
    { path: '/lost-found', label: 'Lost & found', icon: 'lifebuoy', count: 0 },
    { path: '/search', label: 'Search', icon: 'search', count: 0 },
    { path: '/browse', label: 'Browse files', icon: 'folder', count: 0 },
  ]);
  protected readonly themeLabel = computed(() => `Theme: ${THEME_LABELS[this.theme.theme()]}. Click to switch.`);
  protected readonly themeIcon = computed(() => THEME_ICONS[this.theme.theme()]);

  constructor() {

    // Vanaf het begin luisteren: git kan bij elke fetch, pull of push om een wachtwoord vragen, en
    // een MCP-client kan elk moment iets vragen of willen tonen.
    inject(AskpassPrompter);
    inject(McpPrompter);
    inject(McpBridge);
    this.commands.openPalette = () => openPalette(this.dialog, this.overlay);
    // Een klik op een melding van het besturingssysteem: naar de cockpit, bij de agent die het was.
    const stopAttention = this.backend.onAttentionOpen((path) => {
      void this.router.navigateByUrl('/worktrees');

      if (path !== '') {
        this.worktrees.select(path);
      }
    });
    inject(DestroyRef).onDestroy(stopAttention);
    // Een map uit de commandoregel (`git-client-mx .`) terwijl de app al draait: als tab openen.
    const stopLaunch = this.backend.onLaunchOpen(() => void this.openLaunched());
    inject(DestroyRef).onDestroy(stopLaunch);
    void this.system.load();
    void this.restoreTabs();
    void this.updates.start();
  }

  /** De tabs van de vorige keer terug; van het startscherm dan meteen naar Wijzigingen. */
  private async restoreTabs(): Promise<void> {

    const router = this.router;

    if ((await this.repository.restore()) && (router.url === '/' || router.url === '')) {
      await router.navigateByUrl('/changes');
    }

    // Een map uit de commandoregel gaat voor wat er van de vorige keer terugkwam.
    await this.openLaunched();
  }

  /** Opent de map die de gebruiker via de commandoregel gaf als tab, en gaat naar Wijzigingen; de fout staat dan in de tabbalk. */
  private async openLaunched(): Promise<void> {

    const path = await this.backend.takeLaunchPath();

    if (path !== '' && (await this.repository.open(path))) {
      await this.router.navigateByUrl('/changes');
    }
  }

  /** De sneltoetsen van de app; zie Commands. */
  protected onKeydown(event: KeyboardEvent): void {

    if (!event.defaultPrevented && this.commands.handleKey(event)) {
      event.preventDefault();
    }
  }

  protected openPalette(): void {

    openPalette(this.dialog, this.overlay);
  }

  /** Opent de handleiding in de browser van de gebruiker. */
  protected openGuide(): void {

    void this.backend.openUrl(GUIDE_URL);
  }

  protected openUpdate(): void {

    openUpdateDialog(this.dialog);
  }
}
