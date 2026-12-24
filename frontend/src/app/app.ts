import { Dialog } from '@angular/cdk/dialog';
import { CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { Overlay } from '@angular/cdk/overlay';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, signal } from '@angular/core';
import { Router, RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';

import { AssistantStore } from './core/state/assistant-store';
import { AutoFetchStore } from './core/state/auto-fetch-store';
import { HealthStore } from './core/state/health-store';
import { LandingStore } from './core/state/landing-store';
import { MergeQueueStore } from './core/state/merge-queue-store';
import { ChangesStore } from './core/state/changes-store';
import { RemoteUrlStore } from './core/state/remote-url-store';
import { RepositoryStore } from './core/state/repository-store';
import { SystemStore } from './core/state/system-store';
import { TerminalStore } from './core/state/terminal-store';
import { ToastStore } from './core/state/toast-store';
import { UpdateStore } from './core/state/update-store';
import { AgentLaunchActions } from './features/worktrees/agent-launch-actions';
import { RoutinePlanner } from './features/worktrees/routine-planner';
import { WorktreeStore } from './core/state/worktree-store';
import { Theme, ThemeService } from './core/theme/theme.service';
import { Backend, BackendEvent } from './core/wails/backend';
import { AssistantPanel } from './features/assistant/assistant-panel';
import { attentionTarget, buildDossiers, DossierSources, jumpsToQuestion, QUESTION_DOSSIER } from './features/dossiers/dossier-list';
import { McpBridge } from './features/mcp/mcp-bridge';
import { openPalette } from './features/palette/command-palette';
import { Commands } from './features/palette/commands';
import { ApprovalPrompter } from './features/assistant/approval-prompter';
import { McpPrompter } from './features/mcp/mcp-confirm';
import { OperationBar } from './features/operation/operation-bar';
import { BranchMenu } from './features/shell/branch-menu';
import { RepositoryTabs } from './features/shell/repository-tabs';
import { parseTrayAction } from './features/shell/tray-action';
import { RepositoryMenu } from './features/shell/repository-menu';
import { HealthNotice } from './features/health/health-notice';
import { Lookup } from './features/lookup/lookup';
import { LOOKUPS } from './features/lookup/lookups';
import { StashNotice } from './features/stash/stash-notice';
import { UndoOffer } from './features/undo/undo-offer';
import { UndoMenu } from './features/undo/undo-menu';
import { AskpassPrompter } from './features/sync/askpass-dialog';
import { SyncBar } from './features/sync/sync-bar';
import { SyncError } from './features/sync/sync-error';
import { TerminalPanel } from './features/terminal/terminal-panel';
import { openUpdateDialog } from './features/update/update-dialog';
import { forgeOf, parseAddress, webAddress } from './features/remotes/remote-text';
import { confirm } from './shared/ui/confirm-dialog';
import { Icon, IconName } from './shared/ui/icon';
import { Splitter } from './shared/ui/splitter';
import { TextMenu } from './shared/ui/text-menu';
import { ToastViewport } from './shared/ui/toast-viewport';
import { START_VIEW } from './core/start-view';
import { configRiskMessage } from './core/state/config-risk-message';

/** Een tab boven de weergave. */
interface View {
  path: string;
  label: string;
  icon: IconName;
  count: number;
}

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
    RouterOutlet, RouterLink, RouterLinkActive, RepositoryTabs, RepositoryMenu, BranchMenu, SyncBar, SyncError, StashNotice, HealthNotice, UndoOffer, UndoMenu, OperationBar,
    AssistantPanel, TerminalPanel, Icon, Splitter, TextMenu, ToastViewport, CdkMenu, CdkMenuItem, CdkMenuTrigger,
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
  /**
   * De webpagina van het project op zijn forge (GitHub, GitLab, Codeberg…), voor de knop in de top bar: van de upstream van
   * de huidige branch, anders origin. `null` zonder remote of bij een map als remote.
   */
  protected readonly projectPage = computed(() => {

    const remote = this.remoteUrl.url();
    const url = webAddress(remote);

    if (url === null) {
      return null;
    }

    const address = parseAddress(remote);

    return { url, label: `Open ${address.project} on ${forgeOf(address.host).name}` };
  });
  protected readonly updates = inject(UpdateStore);
  // Vanaf het begin: de uitvoer van een nieuwe terminal komt al voor de terminal zelf.
  protected readonly terminals = inject(TerminalStore);
  protected readonly lookup = inject(Lookup);
  /** Het menu van de tab Look up: alles behalve Worktrees, Changes, History en Repository, die altijd als tab in beeld staan. */
  protected readonly lookups = LOOKUPS.filter((entry) => !entry.pinned);
  private readonly backend = inject(Backend);
  private readonly commands = inject(Commands);
  private readonly dialog = inject(Dialog);
  private readonly overlay = inject(Overlay);
  private readonly router = inject(Router);
  private readonly changes = inject(ChangesStore);
  private readonly worktrees = inject(WorktreeStore);
  private readonly queue = inject(MergeQueueStore);
  private readonly landing = inject(LandingStore);
  protected readonly toasts = inject(ToastStore);
  /** "2 closed messages", voor de knop in de statusbalk. */
  protected readonly keptLabel = computed(() => {
    const count = this.toasts.kept().length;

    return `${count} closed ${count === 1 ? 'message' : 'messages'} whose problem is still there`;
  });
  private readonly agentLaunch = inject(AgentLaunchActions);

  /** Waar de werkbak uit bestaat; ook de melding van het besturingssysteem kiest daarmee zijn dossier. */
  private readonly dossierSources = computed<DossierSources>(() => ({
    worktrees: this.worktrees.worktrees(),
    queue: this.queue.items(),
    status: this.changes.status(),
    base: this.worktrees.base() || this.queue.base() || 'main',
    landing: this.landing.landing(),
  }));

  /** Hoeveel dossiers op de gebruiker wachten: de telling bij de tab Dossiers. */
  private readonly yourTurn = computed(() => buildDossiers(this.dossierSources()).yourTurn.length);

  /**
   * De tab Dossiers, met wat op de gebruiker wacht: de werkbak is het eerste scherm (docs/ONTWIKKELEN.md, fase 7).
   * Worktrees, Changes, History en Repository staan er altijd naast.
   */
  private readonly dossiers = computed<View>(() => ({ path: '/dossiers', label: 'Dossiers', icon: 'inbox', count: this.yourTurn() }));
  /**
   * De pagina waar je nu bent als die geen dossier of vaste tab is (Blame, of een weergave uit Look up), als
   * tweede tab; zo zie je waar je bent en is Dossiers één klik terug.
   */
  private readonly page = computed<View | null>(() => {
    const page = this.lookup.page();

    if (page === 'blame') {
      return { path: '/blame', label: 'Blame', icon: 'blame', count: 0 };
    }

    const lookup = this.lookup.entry();

    return lookup === null || lookup.pinned ? null : { path: `/${lookup.path}`, label: lookup.label, icon: lookup.icon, count: 0 };
  });
  protected readonly views = computed(() => {
    const page = this.page();

    const fixed: View[] = [
      this.dossiers(),
      { path: '/worktrees', label: 'Worktrees', icon: 'worktree', count: this.worktrees.others().length },
      { path: '/changes', label: 'Changes', icon: 'changes', count: this.changes.status()?.files.length ?? 0 },
      { path: '/history', label: 'History', icon: 'history', count: 0 },
      // Zonder teller: die zou de forge laten bevragen terwijl de tab dicht is. De backend pollt alleen
      // zolang de pagina open is (RepositoryActivityStore).
      { path: '/repository', label: 'Repository', icon: 'repository', count: 0 },
    ];

    return page === null ? fixed : [...fixed, page];
  });
  protected readonly themeLabel = computed(() => `Theme: ${THEME_LABELS[this.theme.theme()]}. Click to switch.`);
  protected readonly themeIcon = computed(() => THEME_ICONS[this.theme.theme()]);
  /** Of de knop om af te sluiten er staat: alleen waar het kruisje de app in de tray verbergt. */
  protected readonly canQuit = signal(false);

  constructor() {

    // Vanaf het begin luisteren: git kan bij elke fetch, pull of push om een wachtwoord vragen, en
    // een MCP-client kan elk moment iets vragen of willen tonen.
    inject(AskpassPrompter);
    inject(McpPrompter);
    // Een route zonder eigen venster (review van de wachtrij, merge-bericht, gesprek) wacht hier op Show what is sent.
    inject(ApprovalPrompter);
    inject(McpBridge);
    // Routines met een ritme (80) starten hier, zolang de app open is.
    inject(RoutinePlanner);
    this.commands.openPalette = () => openPalette(this.dialog, this.overlay);
    // Een klik op een melding van het besturingssysteem: naar het dossier dat bij de stand van die agent
    // hoort, anders naar de cockpit, bij de agent die het was.
    const stopAttention = this.backend.on(BackendEvent.AttentionOpen, (path) => {
      const target = attentionTarget(path, this.dossierSources());

      if (target.worktree === null) {
        void this.router.navigateByUrl(target.route);

        if (path !== '') {
          this.worktrees.select(path);
        }
      } else {
        void this.router.navigate([target.route], { queryParams: { worktree: target.worktree } });
      }
    });
    inject(DestroyRef).onDestroy(stopAttention);
    // Een agent stelt een vraag: zijn question-dossier krijgt de focus, zonder klik op een melding.
    const stopQuestion = this.backend.on(BackendEvent.QuestionShow, (path) => {
      if (jumpsToQuestion(this.router.url, this.dialog.openDialogs.length, path, this.worktrees.worktrees())) {
        void this.router.navigate([QUESTION_DOSSIER], { queryParams: { worktree: path } });
      }
    });
    inject(DestroyRef).onDestroy(stopQuestion);
    // Een keuze in het menu van het tray-icoon die het venster moet uitvoeren.
    const stopTray = this.backend.on(BackendEvent.TrayAction, (id) => void this.runTrayAction(id));
    inject(DestroyRef).onDestroy(stopTray);
    // Een map uit de commandoregel (`git-client-mx .`) terwijl de app al draait: als tab openen.
    const stopLaunch = this.backend.on(BackendEvent.LaunchOpen, () => void this.openLaunched());
    inject(DestroyRef).onDestroy(stopLaunch);
    // Een kapot instellingenbestand is opzijgezet: bij het starten (dat kan al gebeurd zijn) en wanneer het gebeurt.
    const stopSettingsWarning = this.backend.on(BackendEvent.SettingsQuarantined, () => void this.showSettingsWarning());
    inject(DestroyRef).onDestroy(stopSettingsWarning);
    void this.showSettingsWarning();
    void this.system.load();
    // Zonder antwoord geen knop; afsluiten kan dan nog via het icoon in de tray.
    void this.backend.quitAvailable().then((available) => this.canQuit.set(available), () => undefined);
    void this.restoreTabs();
    void this.updates.start();
  }

  /** Voert een keuze uit het menu van het tray-icoon uit; de backend heeft het venster dan al naar voren gehaald. */
  private async runTrayAction(id: string): Promise<void> {

    const action = parseTrayAction(id);

    switch (action?.kind) {
      case 'fetch':
        await this.autoFetch.fetchNow();
        break;
      case 'settings':
        await this.router.navigateByUrl('/settings');
        break;
      case 'terminal':
        this.openShell();
        break;
      case 'cockpit':
        await this.router.navigateByUrl('/worktrees');
        break;
      case 'update':
        await this.updates.check(true);

        if (this.updates.release() === null) {
          this.toasts.success('Git Client MX is up to date.');
        } else {
          openUpdateDialog(this.dialog);
        }

        break;
      case 'open':
        if (await this.repository.open(action.path)) {
          await this.router.navigateByUrl(START_VIEW);
        }

        break;
      case undefined:
        break;
    }
  }

  /** De tabs van de vorige keer terug; van het startscherm dan meteen naar de werkbak. */
  private async restoreTabs(): Promise<void> {

    const router = this.router;

    if ((await this.repository.restore()) && (router.url === '/' || router.url === '')) {
      await router.navigateByUrl(START_VIEW);
    }

    // Een map uit de commandoregel gaat voor wat er van de vorige keer terugkwam.
    await this.openLaunched();
  }

  /** Toont de waarschuwing over een kapot instellingenbestand als fout, die blijft staan tot de gebruiker hem sluit. */
  private async showSettingsWarning(): Promise<void> {

    const warning = await this.backend.takeSettingsWarning();

    if (warning !== '') {
      this.toasts.error(warning, { title: 'Settings were reset' });
    }
  }

  /** Opent de map die de gebruiker via de commandoregel gaf als tab, en gaat naar de werkbak; de fout staat dan in de tabbalk. */
  private async openLaunched(): Promise<void> {

    const path = await this.backend.takeLaunchPath();

    if (path !== '' && (await this.repository.open(path))) {
      await this.router.navigateByUrl(START_VIEW);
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

  /** Opent een gewone terminal in de map van de repository, zonder Claude Code. */
  protected openShell(): void {

    const root = this.repository.repository()?.root;

    if (root !== undefined) {
      void this.terminals.openShell(root);
    }
  }

  /** De dialoog New agent, in de cockpit: daar staat de nieuwe worktree, met wat er gebeurt. */
  protected async newAgent(): Promise<void> {

    await this.router.navigateByUrl('/worktrees');
    await this.agentLaunch.newAgent();
  }

  /** Opent de handleiding in de browser van de gebruiker. */
  /** Opent de projectpagina in de browser; een adres dat niet opent is geen reden voor een foutbalk. */
  protected openProjectPage(url: string): void {

    void this.backend.openUrl(url).catch(() => undefined);
  }

  protected openGuide(): void {

    void this.backend.openUrl(GUIDE_URL);
  }

  /** Sluit de app echt af, na een bevestiging: er kan van alles in draaien. */
  protected async quit(): Promise<void> {

    const confirmed = await confirm(this.dialog, {
      title: 'Quit Git Client MX?',
      message: 'Terminals and agents in the app stop, and MCP clients lose their connection.\nTo keep them running, close the window instead: the app stays in the tray.',
      confirm: 'Quit',
      danger: true,
    });

    if (confirmed) {
      await this.backend.quit();
    }
  }

  /** Toont de instellingen die de repository meebrengt en vraagt of de gebruiker ze vertrouwt; pas dan haalt de app op. */
  /** Dismiss all in de statusbalk: elke pagina vergeet zijn probleem, zoals Close vroeger. */
  protected dismissKept(): void {

    for (const toast of this.toasts.kept()) {
      this.toasts.dismiss(toast.id);
    }
  }

  protected async reviewConfig(): Promise<void> {

    const risks = this.autoFetch.untrusted();

    if (risks.length === 0) {
      return;
    }

    const trusted = await confirm(this.dialog, {
      title: 'Trust this repository\'s settings?',
      message: configRiskMessage(risks),
      confirm: 'Trust settings',
      danger: true,
    });

    if (trusted) {
      await this.autoFetch.trust();
    }
  }

  protected openUpdate(): void {

    openUpdateDialog(this.dialog);
  }
}
