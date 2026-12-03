import { Dialog } from '@angular/cdk/dialog';
import { Injectable, computed, inject, signal } from '@angular/core';
import { Router } from '@angular/router';

import { AssistantStore } from '../../core/state/assistant-store';
import { BranchStore } from '../../core/state/branch-store';
import { ChangesStore } from '../../core/state/changes-store';
import { HistoryStore } from '../../core/state/history-store';
import { GitFlowStore } from '../../core/state/gitflow-store';
import { FileSearchStore } from '../../core/state/file-search-store';
import { LandingStore } from '../../core/state/landing-store';
import { LfsLockStore } from '../../core/state/lfs-lock-store';
import { MergeQueueStore } from '../../core/state/merge-queue-store';
import { RemoteUrlStore } from '../../core/state/remote-url-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { StashStore } from '../../core/state/stash-store';
import { SubmoduleStore } from '../../core/state/submodule-store';
import { SyncStore } from '../../core/state/sync-store';
import { UndoStore } from '../../core/state/undo-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { ThemeService } from '../../core/theme/theme.service';
import { DiffPreferences } from '../../shared/diff/diff-preferences';
import { DossierKind } from '../../shared/dossier/dossier-kind';
import { plural } from '../../shared/format';
import { confirm } from '../../shared/ui/confirm-dialog';
import { prompt } from '../../shared/ui/prompt-dialog';
import { openCompare } from '../compare/compare-link';
import { lockFileWithPrompt } from '../submodules/lfs-lock-dialog';
import { checkHealth } from '../health/health-dialog';
import { PatchActions } from '../patches/patch-actions';
import { showConfig } from '../settings/config-dialog';
import { showDiagnostics } from '../diagnostics/diagnostics-dialog';
import { showRepoTour } from '../history/repo-tour-dialog';
import { editIssueTrackers } from '../issues/issue-trackers-dialog';
import { publishRepository } from '../publish/publish-dialog';
import { editRemotes } from '../remotes/remotes-dialog';
import { cloneAndOpen } from '../start/clone-dialog';
import { GitFlowActions } from '../branches/gitflow-actions';
import { flowBranchOf } from '../branches/gitflow-text';
import { createAndOpen } from '../start/new-repository-dialog';
import { stashChanges } from '../stash/stash-dialog';
import { pullWithChoice } from '../sync/pull-strategy-dialog';
import { TopBarMenus } from '../shell/top-bar-menus';
import { WorktreeActions } from '../worktrees/worktree-actions';
import { DossierTarget, buildDossiers } from '../dossiers/dossier-list';
import { START_VIEW } from '../../core/start-view';
import { Shortcuts } from './shortcuts';

/** Wat voor commando het is: de kleur van zijn tegeltje in de palette (canvas D21). */
export type CommandKind = 'view' | 'sync' | 'agent' | 'repository' | 'branch' | 'plain';

/** Een commando in de command palette, eventueel met een sneltoets. */
export interface Command {
  id: string;
  label: string;
  /** Waar het bij hoort, zoals "Sync"; ook om op te zoeken. */
  group: string;
  /** De sneltoets zoals de gebruiker hem ziet, zoals "Ctrl+Shift+F". */
  shortcut?: string;
  disabled?: boolean;
  /** Eén zin: wat het doet, of hoe het ervoor staat ("Sends 2 commits from main to origin/main"). */
  detail?: string;
  /** Waarom het nu niet kan, als `disabled`; de palette zegt dat in plaats van de regel alleen grijs te maken. */
  reason?: string;
  kind?: CommandKind;
  run: () => unknown;
}

/** Waar een commando in de palette staat als je typt: bij de commando's, de branches of de repositories. */
export type CommandSection = 'commands' | 'branches' | 'repositories';

/**
 *
 */
export function sectionOf(command: Command): CommandSection {

  if (command.id.startsWith('branch.switch.')) {
    return 'branches';
  }

  return command.id.startsWith('repository.recent.') || command.id.startsWith('repository.tab.') ? 'repositories' : 'commands';
}

/** De weergaven die de palette leeg als een rij knoppen toont (Go to). */
export const VIEW_IDS = ['view.dossiers', 'view.changes', 'view.history', 'view.branches', 'view.stashes', 'view.worktrees', 'view.lostFound', 'view.search'];

/** Wat een weergave laat zien: de regel onder zijn naam in de palette. */
const VIEW_DETAILS: Record<string, string> = {
  'view.dossiers': 'What asks for you, and what the agents are doing',
  'view.changes': 'Every changed file, staged line by line',
  'view.history': 'Commits, and who changed what',
  'view.branches': 'Local and remote branches, and tags',
  'view.stashes': 'Work you put aside',
  'view.worktrees': 'Every agent and worktree, with the merge queue',
  'view.lostFound': 'The whole reflog, and rewinding a worktree',
  'view.search': 'Text in all files',
};

const RECENT_KEY = 'palette-recent';
const RECENT_LIMIT = 5;

const KIND_OF_GROUP: Record<string, CommandKind> = {
  View: 'view',
  Sync: 'sync',
  Worktrees: 'agent',
  Claude: 'agent',
  Repository: 'repository',
  Recent: 'repository',
  Branches: 'branch',
};

/**
 * Alle commando's van de app op één plek: voor de command palette (Ctrl+K) en de sneltoetsen. De
 * lijst hangt af van wat er open is: zonder repository alleen openen, thema en instellingen.
 */
@Injectable({ providedIn: 'root' })
export class Commands {

  private readonly router = inject(Router);
  private readonly dialog = inject(Dialog);
  private readonly patches = inject(PatchActions);
  private readonly repositories = inject(RepositoryStore);
  private readonly branches = inject(BranchStore);
  private readonly changes = inject(ChangesStore);
  private readonly sync = inject(SyncStore);
  private readonly stashes = inject(StashStore);
  private readonly undo = inject(UndoStore);
  private readonly assistant = inject(AssistantStore);
  private readonly theme = inject(ThemeService);
  private readonly diff = inject(DiffPreferences);
  private readonly worktrees = inject(WorktreeActions);
  private readonly submodules = inject(SubmoduleStore);
  private readonly lfsLocks = inject(LfsLockStore);
  private readonly worktreeStore = inject(WorktreeStore);
  private readonly queue = inject(MergeQueueStore);
  private readonly landing = inject(LandingStore);
  private readonly menus = inject(TopBarMenus);
  private readonly fileSearch = inject(FileSearchStore);
  private readonly history = inject(HistoryStore);
  private readonly remoteUrl = inject(RemoteUrlStore);
  private readonly shortcuts = inject(Shortcuts);
  private readonly gitFlow = inject(GitFlowStore);
  private readonly gitFlowActions = inject(GitFlowActions);
  private readonly recentIds = signal<string[]>(readRecent());

  /** Wordt gezet door de App: opent de command palette. */
  openPalette: () => void = () => undefined;

  readonly list = computed<Command[]>(() => {
    const open = this.repositories.isOpen();
    const status = this.changes.status();
    const head = this.repositories.repository()?.head;
    const onBranch = head !== undefined && !head.detached && !head.unborn;
    const syncBusy = this.sync.busy();
    const branch = onBranch ? head.branch : '';
    const upstream = status?.upstream ?? '';
    const commands: Command[] = [];

    if (open) {
      commands.push(
        this.command('view.dossiers', 'Go to Dossiers', 'View', () => this.router.navigateByUrl('/dossiers')),
        this.command('view.changes', 'Go to Changes', 'View', () => this.router.navigateByUrl('/changes')),
        this.command('view.history', 'Go to History', 'View', () => this.router.navigateByUrl('/history')),
        this.command('view.branches', 'Go to Branches', 'View', () => this.router.navigateByUrl('/branches')),
        this.command('view.stashes', 'Go to Stashes', 'View', () => this.router.navigateByUrl('/stashes')),
        this.command('view.worktrees', 'Go to Worktrees', 'View', () => this.router.navigateByUrl('/worktrees')),
        this.command('view.lostFound', 'Go to Lost & found', 'View', () => this.router.navigateByUrl('/lost-found')),
        this.command('view.repoTour', 'Repository tour…', 'View', () => showRepoTour(this.dialog)),
        this.command('view.search', 'Search in files…', 'View', () => this.router.navigateByUrl('/search')),
        this.command('help.diagnostics', 'Copy diagnostics…', 'Help', () => showDiagnostics(this.dialog)),
        this.command('issues.trackers', 'Issue trackers…', 'Repository', () => editIssueTrackers(this.dialog)),
        this.command('repository.remotes', 'Remotes…', 'Repository', () => editRemotes(this.dialog)),
        ...this.publishCommands(onBranch, branch),
        {
          ...this.command('view.compare', 'Compare branches, tags or commits…', 'View', () => openCompare(this.router, onBranch ? head.branch : 'HEAD')),
          detail: `Starts from ${onBranch ? head.branch : 'HEAD'}; pick what to compare it with`,
        },
        this.fetchCommand(syncBusy, upstream),
        this.pullCommand(syncBusy, onBranch, branch, upstream, status?.ahead ?? 0, status?.behind ?? 0),
        this.pushCommand(syncBusy, onBranch, branch, upstream, status?.ahead ?? 0),
        {
          ...this.command('changes.stageAll', 'Stage all', 'Changes', () => this.changes.stage(this.changes.unstaged().map((file) => file.path))),
          disabled: this.changes.unstaged().length === 0,
          detail: plural(this.changes.unstaged().length, 'file') + ' not staged yet',
          reason: 'Nothing to stage: every change is staged',
        },
        this.command('changes.whyIgnored', 'Why is a file ignored…', 'Changes', () => this.whyIgnored()),
        {
          ...this.command('changes.applyPatch', 'Apply patch…', 'Changes', () => this.patches.apply()),
          detail: 'From a file or the clipboard, with a preview first',
        },
        {
          ...this.command('changes.stash', 'Stash changes…', 'Changes', () => stashChanges(this.dialog, this.stashes, this.changes)),
          disabled: (status?.files.length ?? 0) === 0 || this.changes.conflicted().length > 0,
          detail: 'Parks your changes so the working folder is clean',
          reason: this.changes.conflicted().length > 0 ? 'Resolve the conflicts first' : 'Nothing to stash: no changes',
        },
        {
          ...this.command('branch.menu', 'Switch branch…', 'Branches', () => this.menus.openBranch()),
          disabled: head?.unborn !== false,
          detail: 'Every branch with where it lives, and what switching does to your changes',
          reason: 'There are no commits yet',
        },
        this.command('branch.create', 'New branch…', 'Branches', () => this.createBranch()),
        ...this.gitFlowCommands(head?.unborn !== false, branch),
        // Eerst naar de cockpit: daar staat de nieuwe worktree, met wat er gebeurt.
        this.command('worktree.new', 'New agent worktree…', 'Worktrees', async () => {
          await this.router.navigateByUrl('/worktrees');
          await this.worktrees.newAgent();
        }),
        this.command('worktree.newFromIssue', 'New agent from issue…', 'Worktrees', async () => {
          await this.router.navigateByUrl('/worktrees');
          await this.worktrees.newAgentFromIssue();
        }),
      );

      for (const branch of this.branches.local()) {
        if (!branch.current) {
          commands.push({
            ...this.command(`branch.switch.${branch.name}`, `Switch to ${branch.name}`, 'Branches', () => this.branches.switchTo(branch.name)),
            detail: branch.subject === '' ? 'Local branch' : `Last commit: ${branch.subject}`,
          });
        }
      }

      const last = this.undo.items()[0];

      if (last !== undefined && last.blocked === '') {
        commands.push(this.command('undo.last', `Undo: ${last.title}`, 'Undo', () => this.undo.undo(last)));
      }

      // Alleen als de repository submodules of Git LFS gebruikt.
      if (this.submodules.list().length > 0) {
        commands.push({ ...this.command('submodules.update', 'Update submodules', 'Submodules', () => this.submodules.update([])), disabled: syncBusy });

        if (this.submodules.urlsChanged()) {
          commands.push(this.command('submodules.sync', 'Sync submodule addresses from .gitmodules', 'Submodules', () => this.syncSubmoduleUrls()));
        }
      }

      if (this.submodules.lfsAvailable()) {
        commands.push(
          this.command('lfs.pull', 'Pull LFS files', 'LFS', () => this.lfsAction((store) => store.pull())),
          this.command('lfs.push', 'Push LFS files', 'LFS', () => this.lfsAction((store) => store.push())),
          this.command('lfs.lock', 'Lock LFS file…', 'LFS', () => this.lfsAction((store) => lockFileWithPrompt(this.dialog, store))),
        );
      }

      commands.push(
        this.command('claude.toggle', this.assistant.open() ? 'Close Claude panel' : 'Open Claude panel', 'Claude', () => this.assistant.toggle()),
        this.command('repository.health', 'Repository health…', 'Repository', () => this.checkHealth()),
        this.command('repository.config', 'Git config with origin…', 'Repository', () => showConfig(this.dialog)),
        this.command('repository.close', 'Close repository', 'Repository', () => this.closeRepository()),
      );

      const tabs = this.repositories.tabs();

      if (tabs.length > 1) {
        commands.push(
          { ...this.command('repository.next', 'Next repository', 'Repository', () => this.repositories.activateNext()), disabled: syncBusy },
          { ...this.command('repository.previous', 'Previous repository', 'Repository', () => this.repositories.activateNext(-1)), disabled: syncBusy },
          {
            ...this.command('repository.closeAll', 'Close all repositories', 'Repository', () => this.closeAll()),
            disabled: syncBusy,
            detail: `Closes all ${tabs.length} tabs and goes back to the start screen`,
            reason: 'Wait for the running fetch, pull or push',
          },
        );

        for (const tab of tabs) {
          if (tab.root !== this.repositories.repository()?.root) {
            commands.push({
              ...this.command(`repository.tab.${tab.root}`, `Go to ${tab.name}`, 'Repository', () => this.repositories.activate(tab.root)),
              disabled: syncBusy,
              detail: `${tab.root} · open in a tab`,
              reason: 'Wait for the running fetch, pull or push',
            });
          }
        }
      }
    }

    commands.push(
      {
        ...this.command('repository.menu', 'Switch repository…', 'Repository', () => this.menus.openRepository()),
        detail: 'The recent repositories; open a folder, clone or start one',
      },
      this.command('repository.open', 'Open repository…', 'Repository', () => this.openRepository()),
      this.command('repository.clone', 'Clone repository…', 'Repository', () => this.openNew(cloneAndOpen)),
      this.command('repository.new', 'New repository…', 'Repository', () => this.openNew(createAndOpen)),
      {
        ...this.command('repository.groups', 'Repository groups…', 'Repository', () => this.router.navigateByUrl('/groups')),
        detail: 'Open several repositories as tabs, fetch them together',
      },
      {
        ...this.command('repository.across', 'Across repositories…', 'Repository', () => this.router.navigateByUrl('/across')),
        detail: 'CI, reviews and issues of a group or of the open tabs',
      },
    );

    for (const recent of this.repositories.recent()) {
      if (recent.exists && recent.path !== this.repositories.repository()?.root) {
        commands.push({ ...this.command(`repository.recent.${recent.path}`, `Open ${recent.name}`, 'Recent', () => this.openRecent(recent.path)), detail: recent.path });
      }
    }

    commands.push(
      this.command('view.settings', 'Go to Settings', 'View', () => this.router.navigateByUrl('/settings')),
      this.command('view.commandLog', 'Show Command log', 'View', () => this.router.navigateByUrl('/command-log')),
      this.command('settings.identity', 'Set name and email address', 'Settings', () => this.router.navigateByUrl('/settings?section=identity')),
      this.command('settings.credentials', 'Manage logins and SSH keys', 'Settings', () => this.router.navigateByUrl('/settings?section=credentials')),
      this.command('settings.shortcuts', 'Change keyboard shortcuts', 'Settings', () => this.router.navigateByUrl('/settings?section=shortcuts')),
      this.command('theme.cycle', 'Switch theme', 'View', () => this.theme.cycle()),
      this.command(
        'diff.whitespace',
        this.diff.ignoreWhitespace() ? 'Show whitespace in the diff' : 'Ignore whitespace in the diff',
        'View',
        () => this.diff.toggleWhitespace(),
      ),
    );

    return commands;
  });

  /**
   * Wat nu van de gebruiker vraagt, voor een lege palette: pushen of pullen als de branch voor of achter loopt, en de
   * dossiers van de werkbak waar hij aan zet is (zoals op Dossiers).
   */
  readonly now = computed<Command[]>(() => {
    if (!this.repositories.isOpen()) {
      return [];
    }

    const status = this.changes.status();
    const head = this.repositories.repository()?.head;
    const branch = head !== undefined && !head.detached && !head.unborn ? head.branch : '';
    const upstream = status?.upstream ?? '';
    const commands: Command[] = [];

    if (branch !== '' && upstream !== '' && !this.sync.busy()) {
      const ahead = status?.ahead ?? 0;
      const behind = status?.behind ?? 0;

      if (ahead > 0) {
        commands.push({
          ...this.pushCommand(false, true, branch, upstream, ahead),
          id: 'now.push',
          label: `Push ${plural(ahead, 'commit')}`,
          detail: `${branch} is ${plural(ahead, 'commit')} ahead of ${upstream}`,
        });
      }

      if (behind > 0) {
        commands.push({
          ...this.pullCommand(false, true, branch, upstream, ahead, behind),
          id: 'now.pull',
          label: `Pull ${plural(behind, 'commit')}`,
          detail: `${upstream} has ${plural(behind, 'commit')} that ${branch} does not`,
        });
      }
    }

    const overview = buildDossiers({
      worktrees: this.worktreeStore.worktrees(),
      queue: this.queue.items(),
      status,
      base: this.worktreeStore.base() || this.queue.base() || 'main',
      landing: this.landing.landing(),
    });

    for (const item of overview.yourTurn.slice(0, 3)) {
      commands.push({ id: `now.${item.id}`, label: item.title, group: 'Now', detail: item.detail || item.note, kind: KIND_OF_DOSSIER[item.kind], run: () => this.openTarget(item.target) });
    }

    return commands;
  });

  /** De weergaven voor de rij Go to, in hun vaste volgorde. */
  readonly views = computed(() => VIEW_IDS.map((id) => this.list().find((command) => command.id === id)).filter((command) => command !== undefined));

  /** Wat de gebruiker het laatst uit de palette koos, het nieuwste eerst; geen weergaven, die staan al in Go to. */
  readonly recent = computed(() =>
    this.recentIds()
      .map((id) => this.list().find((command) => command.id === id))
      .filter((command): command is Command => command !== undefined && !VIEW_IDS.includes(command.id)),
  );

  /** Onthoudt dat de gebruiker dit commando uit de palette koos. */
  remember(command: Command): void {

    if (command.id.startsWith('now.') || command.id.startsWith('search.')) {
      return;
    }

    const ids = [command.id, ...this.recentIds().filter((id) => id !== command.id)].slice(0, RECENT_LIMIT);

    this.recentIds.set(ids);
    writeRecent(ids);
  }

  /**
   * Als niets past: commando's die erop lijken (een tikfout), en zoeken met die tekst in de bestanden of in History.
   */
  fallbacks(query: string): Command[] {

    const text = query.trim();

    if (text === '') {
      return [];
    }

    const similar = this.list()
      .filter((command) => sectionOf(command) === 'commands')
      .map((command) => ({ command, distance: closest(text.toLowerCase(), command.label) }))
      .filter((entry) => entry.distance <= Math.max(1, Math.floor(text.length / 3)))
      .sort((a, b) => a.distance - b.distance)
      .slice(0, 2)
      .map((entry) => entry.command);
    const open = this.repositories.isOpen();

    return [
      ...similar,
      ...(open
        ? [
            {
              ...this.command('search.files', `Search the files for "${text}"`, 'Search', () => this.searchFiles(text)),
              shortcut: this.shortcuts.of('view.search')?.label,
              detail: 'Opens Search with this text',
              kind: 'view' as const,
            },
            { ...this.command('search.history', `Search History for "${text}"`, 'Search', () => this.searchHistory(text)), detail: 'In commit messages', kind: 'view' as const },
          ]
        : []),
    ];
  }

  /** De sneltoets van een commando, zoals "Ctrl+Shift+F". */
  shortcutOf(id: string): string | undefined {

    return this.shortcuts.of(id)?.label;
  }

  /** Laadt wat de palette nodig heeft: branches en recente repositories. */
  prepare(): void {

    this.branches.activate();
    void this.gitFlow.load();
    void this.repositories.loadRecent();
  }

  /**
   * Voert de sneltoets van een toetsaanslag uit, als die er is.
   *
   * @returns of de toets een sneltoets was.
   */
  handleKey(event: KeyboardEvent): boolean {

    if (!(event.ctrlKey || event.metaKey) || event.altKey) {
      return false;
    }

    const key = event.key.toLowerCase();
    const id = Object.entries(this.shortcuts.bindings()).find(([, bound]) => bound.key === key && bound.shift === event.shiftKey)?.[0];

    if (id === undefined) {
      return false;
    }

    // In een tekstveld of de editor alleen de palette: de rest kan daar iets anders betekenen.
    if (id !== 'palette' && isEditable(event.target)) {
      return false;
    }

    // Onder een dialoog doet een sneltoets niets: push of undo hoort niet achter een vraag langs te gaan. De toets
    // telt wel als afgehandeld, zodat de webview er niet zelf iets mee doet (Ctrl+P opent anders het afdrukvenster).
    if (this.dialog.openDialogs.length > 0) {
      return true;
    }

    if (id === 'palette') {
      this.openPalette();

      return true;
    }

    const command = this.list().find((candidate) => candidate.id === id);

    if (command === undefined || command.disabled) {
      return false;
    }

    void command.run();

    return true;
  }

  private command(id: string, label: string, group: string, run: () => unknown): Command {

    return { id, label, group, shortcut: this.shortcuts.of(id)?.label, kind: KIND_OF_GROUP[group] ?? 'plain', detail: VIEW_DETAILS[id], run };
  }

  private fetchCommand(busy: boolean, upstream: string): Command {

    const remote = upstream.split('/')[0];

    return {
      ...this.command('sync.fetch', 'Fetch', 'Sync', () => this.sync.fetch()),
      disabled: busy,
      detail: remote ? `Asks ${remote} what is new; changes nothing here` : 'Asks the remotes what is new; changes nothing here',
      reason: 'Wait for the running fetch, pull or push',
    };
  }

  private pullCommand(busy: boolean, onBranch: boolean, branch: string, upstream: string, ahead: number, behind: number): Command {

    return {
      ...this.command('sync.pull', 'Pull', 'Sync', () => pullWithChoice(this.dialog, this.sync, ahead, behind)),
      disabled: busy || !onBranch || upstream === '',
      detail: behind > 0 ? `Brings ${plural(behind, 'commit')} from ${upstream} into ${branch}` : `${branch} has everything from ${upstream} (as of the last fetch)`,
      reason: busy ? 'Wait for the running fetch, pull or push' : !onBranch ? 'Not on a branch' : `${branch} has no upstream to pull from; publish it first`,
    };
  }

  /** Git flow: starten en afronden volgens de gitflow.*-config, of eerst opzetten als die er niet is. */
  private gitFlowCommands(unborn: boolean, branch: string): Command[] {

    const settings = this.gitFlow.settings();
    const busy = this.gitFlow.busy();
    const reason = unborn ? 'There are no commits yet' : 'Wait for the running git flow action';

    if (settings === null || !settings.configured) {
      return [
        {
          ...this.command('gitflow.init', 'Git flow: set up…', 'Branches', () => this.gitFlowActions.initialize()),
          disabled: unborn || busy || settings === null,
          detail: 'Shows the gitflow.* keys it writes to the config, and asks first',
          reason: settings === null ? 'Git flow could not be read; see Branches' : reason,
        },
      ];
    }

    const start = (id: 'feature' | 'release' | 'hotfix', base: string): Command => ({
      ...this.command(`gitflow.${id}`, `Git flow: start ${id}…`, 'Branches', () => this.gitFlowActions.start(id)),
      disabled: unborn || busy,
      detail: `Makes a branch from ${base} and switches to it`,
      reason,
    });
    const flow = flowBranchOf(branch, settings);
    const commands = [start('feature', settings.develop), start('release', settings.develop), start('hotfix', settings.master)];

    if (flow !== null) {
      const merges = flow.kind === 'feature' || flow.kind === 'bugfix';

      commands.push({
        ...this.command('gitflow.finish', `Git flow: finish ${flow.kind} ${flow.name}…`, 'Branches', () => this.gitFlowActions.finish(branch)),
        disabled: unborn || busy,
        detail: merges ? `Merges ${branch} into ${settings.develop}` : `Merges ${branch} into ${settings.master}, tags it and merges it back into ${settings.develop}`,
        reason,
      });
    }

    return commands;
  }

  /** Publish to… staat er alleen bij een repository zonder remote, op een branch met een commit. */
  private publishCommands(onBranch: boolean, branch: string): Command[] {

    const repository = this.repositories.repository();

    if (repository === null || this.remoteUrl.url() !== '') {
      return [];
    }

    return [
      {
        ...this.command('repository.publish', 'Publish to…', 'Repository', () => publishRepository(this.dialog, { root: repository.root, name: repository.name, branch })),
        disabled: !onBranch || repository.head.unborn,
        detail: 'Creates the repository on a forge, sets origin and pushes the current branch',
        reason: onBranch ? 'Make a commit first' : 'Not on a branch',
      },
    ];
  }

  private pushCommand(busy: boolean, onBranch: boolean, branch: string, upstream: string, ahead: number): Command {

    let detail = `Puts ${branch} on the remote for the first time`;

    if (upstream !== '') {
      detail = ahead > 0 ? `Sends ${plural(ahead, 'commit')} from ${branch} to ${upstream}` : `Nothing new to push: ${upstream} has everything`;
    }

    return {
      ...this.command('sync.push', upstream ? 'Push' : 'Publish', 'Sync', () => this.sync.push()),
      disabled: busy || !onBranch,
      detail,
      reason: busy ? 'Wait for the running fetch, pull or push' : 'Not on a branch',
    };
  }

  /** Opent een dossier van de werkbak, zoals Dossiers dat doet. */
  private async openTarget(target: DossierTarget): Promise<void> {

    if (target.route.startsWith('/dossiers/') && target.worktree !== null) {
      await this.router.navigate([target.route], { queryParams: { worktree: target.worktree } });

      return;
    }

    if (target.worktree !== null) {
      this.worktreeStore.select(target.worktree);
    }

    await this.router.navigateByUrl(target.route);
  }

  private async searchFiles(text: string): Promise<void> {

    this.fileSearch.query.set(text);
    await this.router.navigateByUrl('/search');
    await this.fileSearch.run();
  }

  private async searchHistory(text: string): Promise<void> {

    this.history.setQuery({ text, author: '', path: '', content: '' });
    await this.router.navigateByUrl('/history');
  }

  /**
   * Een LFS-actie op de open repository. Eerst naar Changes: daar staat de groep LFS locks, en daar
   * laadt de store de sloten voor de root. Een fout komt als toast.
   */
  private async lfsAction(action: (store: LfsLockStore) => Promise<unknown>): Promise<unknown> {

    await this.router.navigateByUrl('/changes');
    this.lfsLocks.activate(this.repositories.repository()?.root ?? null);

    return action(this.lfsLocks);
  }

  /** Zet de adressen van de submodules over, met de lijst in Changes in beeld; een fout komt als toast. */
  private async syncSubmoduleUrls(): Promise<unknown> {

    await this.router.navigateByUrl('/changes');

    return this.submodules.syncUrls([]);
  }

  private async createBranch(): Promise<void> {

    const answer = await prompt(this.dialog, {
      title: 'New branch',
      label: 'Name',
      confirm: 'Create',
      checkbox: { label: 'Switch to the new branch right away', value: true },
    });

    if (answer !== null) {
      await this.branches.create(answer.value.trim(), '', answer.checked);
    }
  }

  /**
   * Vraagt een pad en zegt welke regel uit welk bestand het negeert (git check-ignore -v), en of het bestand toch
   * gevolgd wordt. Voor "waarom staat dit bestand niet in Changes?".
   */
  private async whyIgnored(): Promise<void> {

    const answer = await prompt(this.dialog, {
      title: 'Why is a file ignored?',
      label: 'Path in the repository',
      confirm: 'Check',
      hint: 'For example build/app.log, with / between folders. The file does not have to exist.',
    });

    if (answer === null) {
      return;
    }

    const path = answer.value.trim();
    const reason = await this.changes.whyIgnored(path);

    if (reason === null) {
      return;
    }

    let message = `${path} is not ignored by any rule.`;

    if (reason.ignored) {
      message = `${path} is ignored by the rule "${reason.pattern}" on line ${reason.line} of ${reason.source}.`;

      if (reason.tracked) {
        message += '\n\nGit already tracks this file, so it is not ignored: tracked files stay tracked until they are removed from the index.';
      }
    }

    await confirm(this.dialog, { title: 'Ignore rules', message, confirm: 'OK' });
  }

  private async openRepository(): Promise<void> {

    if (await this.repositories.chooseAndOpen()) {
      await this.router.navigateByUrl(START_VIEW);
    }
  }

  /** Kloont of maakt een repository met `create`, en gaat daarna naar de werkbak in zijn tab. */
  private async openNew(create: (dialog: Dialog, repositories: RepositoryStore) => Promise<boolean>): Promise<void> {

    if (await create(this.dialog, this.repositories)) {
      await this.router.navigateByUrl(START_VIEW);
    }
  }

  /** De gezondheidscontrole van de open repository: paden, namen, regeleinden en grote bestanden. */
  private async checkHealth(): Promise<void> {

    const repo = this.repositories.repository();

    if (repo !== null) {
      await checkHealth(this.dialog, { root: repo.root, name: repo.name });
    }
  }

  private async openRecent(path: string): Promise<void> {

    if (await this.repositories.open(path)) {
      await this.router.navigateByUrl(START_VIEW);
    }
  }

  private async closeAll(): Promise<void> {

    await this.repositories.closeAll();
    await this.router.navigateByUrl('/');
  }

  private async closeRepository(): Promise<void> {

    await this.repositories.close();

    if (!this.repositories.isOpen()) {
      await this.router.navigateByUrl('/');
    }
  }
}

function isEditable(target: EventTarget | null): boolean {

  if (!(target instanceof HTMLElement)) {
    return false;
  }

  return target.isContentEditable || target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.tagName === 'SELECT';
}

/**
 * Zoekt in de commando's: elk woord van de zoekopdracht moet in de naam of de groep staan. Wat
 * met de zoekopdracht begint, staat bovenaan.
 */
export function filterCommands(commands: readonly Command[], query: string): Command[] {

  const words = query.toLowerCase().split(/\s+/).filter((word) => word !== '');

  if (words.length === 0) {
    return [...commands];
  }

  const matches = commands.filter((command) => {
    const text = `${command.label} ${command.group}`.toLowerCase();

    return words.every((word) => text.includes(word));
  });
  const start = words.join(' ');

  return matches.sort((a, b) => Number(b.label.toLowerCase().startsWith(start)) - Number(a.label.toLowerCase().startsWith(start)));
}

const KIND_OF_DOSSIER: Record<DossierKind, CommandKind> = { question: 'agent', review: 'agent', conflict: 'plain', work: 'sync', restore: 'plain' };

/** Hoe ver `query` van het woord in `label` af ligt dat er het meest op lijkt: tikfouten, ook twee letters omgedraaid. */
function closest(query: string, label: string): number {

  const words = label.toLowerCase().split(/[^a-z0-9]+/).filter((word) => word.length > 1);

  return Math.min(Number.POSITIVE_INFINITY, ...words.map((word) => distance(query, word)));
}

/** De afstand van Damerau-Levenshtein (optimal string alignment): toevoegen, weglaten, vervangen of omdraaien kost 1. */
function distance(a: string, b: string): number {

  const d = Array.from({ length: a.length + 1 }, (_, i) => Array.from({ length: b.length + 1 }, (_, j) => (i === 0 ? j : j === 0 ? i : 0)));

  for (let i = 1; i <= a.length; i++) {
    for (let j = 1; j <= b.length; j++) {
      const cost = a[i - 1] === b[j - 1] ? 0 : 1;

      d[i][j] = Math.min(d[i - 1][j] + 1, d[i][j - 1] + 1, d[i - 1][j - 1] + cost);

      if (i > 1 && j > 1 && a[i - 1] === b[j - 2] && a[i - 2] === b[j - 1]) {
        d[i][j] = Math.min(d[i][j], d[i - 2][j - 2] + 1);
      }
    }
  }

  return d[a.length][b.length];
}

function readRecent(): string[] {

  try {
    const parsed: unknown = JSON.parse(localStorage.getItem(RECENT_KEY) ?? '[]');

    return Array.isArray(parsed) ? parsed.filter((id): id is string => typeof id === 'string').slice(0, RECENT_LIMIT) : [];
  } catch {
    return [];
  }
}

function writeRecent(ids: readonly string[]): void {

  try {
    localStorage.setItem(RECENT_KEY, JSON.stringify(ids));
  } catch {
    // Zonder opslag onthoudt de palette alleen deze sessie.
  }
}
