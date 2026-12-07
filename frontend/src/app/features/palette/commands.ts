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
import { openTimeline } from '../undo/timeline-dialog';
import { lockFileWithPrompt } from '../submodules/lfs-lock-dialog';
import { checkHealth } from '../health/health-dialog';
import { PatchActions } from '../patches/patch-actions';
import { showConfig } from '../settings/config-dialog';
import { openIntegrityCheck } from '../health/integrity-dialog';
import { openReplacements } from '../history/replacements-dialog';
import { openSubtree } from '../submodules/subtree-dialog';
import { showDiagnostics } from '../diagnostics/diagnostics-dialog';
import { showRepoTour } from '../history/repo-tour-dialog';
import { editIssueTrackers } from '../issues/issue-trackers-dialog';
import { publishRepository } from '../publish/publish-dialog';
import { GitFlowActions } from '../branches/gitflow-actions';
import { flowBranchOf } from '../branches/gitflow-text';
import { stashChanges } from '../stash/stash-dialog';
import { TopBarMenus } from '../shell/top-bar-menus';
import { DossierTarget, buildDossiers } from '../dossiers/dossier-list';
import { Shortcuts } from './shortcuts';
import { readStoredJson, writeStoredJson } from '../../shared/storage';
import { AgentLaunchActions } from '../worktrees/agent-launch-actions';
import { WorktreeActions } from '../worktrees/worktree-actions';
import { Command, CommandFactory, CommandKind, VIEW_IDS, sectionOf } from './command';
import { closest } from './command-search';
import { RepositoryCommands } from './repository-commands';
import { SyncCommands } from './sync-commands';

export { VIEW_IDS, sectionOf } from './command';
export type { Command, CommandKind, CommandSection } from './command';
export { filterCommands } from './command-search';

const RECENT_KEY = 'palette-recent';
const RECENT_LIMIT = 5;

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
  private readonly agentLaunch = inject(AgentLaunchActions);
  private readonly worktreeActions = inject(WorktreeActions);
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
  private readonly factory = inject(CommandFactory);
  private readonly syncCommands = inject(SyncCommands);
  private readonly repositoryCommands = inject(RepositoryCommands);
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
        this.factory.command('view.dossiers', 'Go to Dossiers', 'View', () => this.router.navigateByUrl('/dossiers')),
        this.factory.command('view.changes', 'Go to Changes', 'View', () => this.router.navigateByUrl('/changes')),
        this.factory.command('view.history', 'Go to History', 'View', () => this.router.navigateByUrl('/history')),
        this.factory.command('view.branches', 'Go to Branches', 'View', () => this.router.navigateByUrl('/branches')),
        this.factory.command('view.stashes', 'Go to Stashes', 'View', () => this.router.navigateByUrl('/stashes')),
        this.factory.command('view.worktrees', 'Go to Worktrees', 'View', () => this.router.navigateByUrl('/worktrees')),
        this.factory.command('view.lostFound', 'Go to Lost & found', 'View', () => this.router.navigateByUrl('/lost-found')),
        this.factory.command('view.repoTour', 'Repository tour…', 'View', () => showRepoTour(this.dialog)),
        this.factory.command('view.search', 'Search in files…', 'View', () => this.router.navigateByUrl('/search')),
        this.factory.command('help.diagnostics', 'Copy diagnostics…', 'Help', () => showDiagnostics(this.dialog)),
        this.factory.command('issues.trackers', 'Issue trackers…', 'Repository', () => editIssueTrackers(this.dialog)),
        this.factory.command('repository.remotes', 'Remotes…', 'Repository', () => this.router.navigate(['/repository'], { queryParams: { view: 'remotes' } })),
        ...this.publishCommands(onBranch, branch),
        {
          ...this.factory.command('view.compare', 'Compare branches, tags or commits…', 'View', () => openCompare(this.router, onBranch ? head.branch : 'HEAD')),
          detail: `Starts from ${onBranch ? head.branch : 'HEAD'}; pick what to compare it with`,
        },
        this.syncCommands.fetch(syncBusy, upstream),
        this.syncCommands.pull(syncBusy, onBranch, branch, upstream, status?.ahead ?? 0, status?.behind ?? 0),
        this.syncCommands.push(syncBusy, onBranch, branch, upstream, status?.ahead ?? 0),
        this.syncCommands.forcePush(syncBusy || !onBranch, this.repositories.repository()?.root ?? '', upstream),
        {
          ...this.factory.command('changes.stageAll', 'Stage all', 'Changes', () => this.changes.stage(this.changes.unstaged().map((file) => file.path))),
          disabled: this.changes.unstaged().length === 0,
          detail: plural(this.changes.unstaged().length, 'file') + ' not staged yet',
          reason: 'Nothing to stage: every change is staged',
        },
        this.factory.command('changes.whyIgnored', 'Why is a file ignored…', 'Changes', () => this.whyIgnored()),
        {
          ...this.factory.command('changes.applyPatch', 'Apply patch…', 'Changes', () => this.patches.apply()),
          detail: 'From a file or the clipboard, with a preview first',
        },
        {
          ...this.factory.command('changes.stash', 'Stash changes…', 'Changes', () => stashChanges(this.dialog, this.stashes, this.changes)),
          disabled: (status?.files.length ?? 0) === 0 || this.changes.conflicted().length > 0,
          detail: 'Parks your changes so the working folder is clean',
          reason: this.changes.conflicted().length > 0 ? 'Resolve the conflicts first' : 'Nothing to stash: no changes',
        },
        {
          ...this.factory.command('branch.menu', 'Switch branch…', 'Branches', () => this.menus.openBranch()),
          disabled: head === undefined || (head.unborn && this.branches.local().length === 0),
          detail: 'Every branch with where it lives, and what switching does to your changes',
          reason: 'There are no commits yet',
        },
        this.factory.command('branch.create', 'New branch…', 'Branches', () => this.createBranch()),
        {
          ...this.factory.command('branch.orphan', 'New orphan branch…', 'Branches', () => this.createOrphanBranch()),
          disabled: head?.unborn !== false,
          detail: 'A branch without any history, such as for a documentation site',
          reason: 'There are no commits yet',
        },
        {
          ...this.factory.command('export.archive', 'Export files as archive…', 'Repository', () => this.patches.archive('HEAD', '')),
          disabled: head?.unborn !== false,
          detail: 'The files of the current commit as a zip or tar, without history',
          reason: 'There are no commits yet',
        },
        {
          ...this.factory.command('export.bundle', 'Save repository as bundle…', 'Repository', () => this.patches.bundle('', '')),
          disabled: head?.unborn !== false,
          detail: 'Every branch and tag in one file that you can clone',
          reason: 'There are no commits yet',
        },
        ...this.gitFlowCommands(head?.unborn !== false, branch),
        // Eerst naar de cockpit: daar staat de nieuwe worktree, met wat er gebeurt.
        this.factory.command('worktree.new', 'New agent worktree…', 'Worktrees', async () => {
          await this.router.navigateByUrl('/worktrees');
          await this.agentLaunch.newAgent();
        }),
        this.factory.command('worktree.newFromIssue', 'New agent from issue…', 'Worktrees', async () => {
          await this.router.navigateByUrl('/worktrees');
          await this.agentLaunch.newAgentFromIssue();
        }),
        this.factory.command('worktree.repair', 'Repair worktree links…', 'Worktrees', async () => {
          await this.router.navigateByUrl('/worktrees');
          await this.worktreeActions.repair();
        }),
      );

      for (const branch of this.branches.local()) {
        if (!branch.current) {
          commands.push({
            ...this.factory.command(`branch.switch.${branch.name}`, `Switch to ${branch.name}`, 'Branches', () => this.branches.switchTo(branch.name)),
            detail: branch.subject === '' ? 'Local branch' : `Last commit: ${branch.subject}`,
          });
        }
      }

      commands.push(this.factory.command('undo.timeline', 'Show action timeline', 'Undo', () => openTimeline(this.dialog)));

      const last = this.undo.items()[0];

      if (last !== undefined && last.blocked === '') {
        commands.push(this.factory.command('undo.last', `Undo: ${last.title}`, 'Undo', () => this.undo.undo(last)));
      }

      const undone = this.undo.redoItems()[0];

      if (undone !== undefined && undone.blocked === '') {
        commands.push(this.factory.command('redo.last', `Redo: ${undone.title}`, 'Undo', () => this.undo.redo(undone)));
      }

      // Alleen als de repository submodules of Git LFS gebruikt.
      if (this.submodules.list().length > 0) {
        commands.push({ ...this.factory.command('submodules.update', 'Update submodules', 'Submodules', () => this.submodules.update([])), disabled: syncBusy });

        if (this.submodules.urlsChanged()) {
          commands.push(this.factory.command('submodules.sync', 'Sync submodule addresses from .gitmodules', 'Submodules', () => this.syncSubmoduleUrls()));
        }
      }

      if (this.submodules.lfsAvailable()) {
        commands.push(
          this.factory.command('lfs.pull', 'Pull LFS files', 'LFS', () => this.lfsAction((store) => store.pull())),
          this.factory.command('lfs.push', 'Push LFS files', 'LFS', () => this.lfsAction((store) => store.push())),
          this.factory.command('lfs.lock', 'Lock LFS file…', 'LFS', () => this.lfsAction((store) => lockFileWithPrompt(this.dialog, store))),
        );
      }

      commands.push(
        this.factory.command('claude.toggle', this.assistant.open() ? 'Close Claude panel' : 'Open Claude panel', 'Claude', () => this.assistant.toggle()),
        this.factory.command('repository.health', 'Repository health…', 'Repository', () => this.checkHealth()),
        this.factory.command('repository.integrity', 'Check repository integrity…', 'Repository', () => openIntegrityCheck(this.dialog)),
        this.factory.command('repository.config', 'Git config with origin…', 'Repository', () => showConfig(this.dialog)),
        this.factory.command('repository.replacements', 'Replaced commits…', 'Repository', () => openReplacements(this.dialog)),
        this.factory.command('repository.subtree', 'Subtree: add, pull or push…', 'Repository', () => openSubtree(this.dialog)),
      );

      commands.push(...this.repositoryCommands.open(syncBusy));
    }

    commands.push(...this.repositoryCommands.anywhere());

    commands.push(
      this.factory.command('view.settings', 'Go to Settings', 'View', () => this.router.navigateByUrl('/settings')),
      this.factory.command('view.commandLog', 'Show Command log', 'View', () => this.router.navigateByUrl('/command-log')),
      this.factory.command('settings.identity', 'Set name and email address', 'Settings', () => this.router.navigateByUrl('/settings?section=identity')),
      this.factory.command('settings.credentials', 'Manage logins and SSH keys', 'Settings', () => this.router.navigateByUrl('/settings?section=credentials')),
      this.factory.command('settings.shortcuts', 'Change keyboard shortcuts', 'Settings', () => this.router.navigateByUrl('/settings?section=shortcuts')),
      this.factory.command('theme.cycle', 'Switch theme', 'View', () => this.theme.cycle()),
      this.factory.command(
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
          ...this.syncCommands.push(false, true, branch, upstream, ahead),
          id: 'now.push',
          label: `Push ${plural(ahead, 'commit')}`,
          detail: `${branch} is ${plural(ahead, 'commit')} ahead of ${upstream}`,
        });
      }

      if (behind > 0) {
        commands.push({
          ...this.syncCommands.pull(false, true, branch, upstream, ahead, behind),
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
    writeStoredJson(RECENT_KEY, ids);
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
              ...this.factory.command('search.files', `Search the files for "${text}"`, 'Search', () => this.searchFiles(text)),
              shortcut: this.shortcuts.of('view.search')?.label,
              detail: 'Opens Search with this text',
              kind: 'view' as const,
            },
            { ...this.factory.command('search.history', `Search History for "${text}"`, 'Search', () => this.searchHistory(text)), detail: 'In commit messages', kind: 'view' as const },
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

  /** Git flow: starten en afronden volgens de gitflow.*-config, of eerst opzetten als die er niet is. */
  private gitFlowCommands(unborn: boolean, branch: string): Command[] {

    const settings = this.gitFlow.settings();
    const busy = this.gitFlow.busy();
    const reason = unborn ? 'There are no commits yet' : 'Wait for the running git flow action';

    if (settings === null || !settings.configured) {
      return [
        {
          ...this.factory.command('gitflow.init', 'Git flow: set up…', 'Branches', () => this.gitFlowActions.initialize()),
          disabled: unborn || busy || settings === null,
          detail: 'Shows the gitflow.* keys it writes to the config, and asks first',
          reason: settings === null ? 'Git flow could not be read; see Branches' : reason,
        },
      ];
    }

    const start = (id: 'feature' | 'release' | 'hotfix', base: string): Command => ({
      ...this.factory.command(`gitflow.${id}`, `Git flow: start ${id}…`, 'Branches', () => this.gitFlowActions.start(id)),
      disabled: unborn || busy,
      detail: `Makes a branch from ${base} and switches to it`,
      reason,
    });
    const flow = flowBranchOf(branch, settings);
    const commands = [start('feature', settings.develop), start('release', settings.develop), start('hotfix', settings.master)];

    if (flow !== null) {
      const merges = flow.kind === 'feature' || flow.kind === 'bugfix';

      commands.push({
        ...this.factory.command('gitflow.finish', `Git flow: finish ${flow.kind} ${flow.name}…`, 'Branches', () => this.gitFlowActions.finish(branch)),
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
        ...this.factory.command('repository.publish', 'Publish to…', 'Repository', () => publishRepository(this.dialog, { root: repository.root, name: repository.name, branch })),
        disabled: !onBranch || repository.head.unborn,
        detail: 'Creates the repository on a forge, sets origin and pushes the current branch',
        reason: onBranch ? 'Make a commit first' : 'Not on a branch',
      },
    ];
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

  private async createOrphanBranch(): Promise<void> {

    const answer = await prompt(this.dialog, {
      title: 'New orphan branch',
      label: 'Name',
      confirm: 'Create',
      checkbox: { label: 'Keep the current files, staged for the first commit', value: false },
      hint: 'The branch has no history. Without the box ticked the tracked files are removed from the folder; '
        + 'they stay on the branch you are on now. The branch appears in the list after its first commit.',
    });

    if (answer !== null) {
      await this.branches.createOrphan(answer.value.trim(), answer.checked);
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

  /** De gezondheidscontrole van de open repository: paden, namen, regeleinden en grote bestanden. */
  private async checkHealth(): Promise<void> {

    const repo = this.repositories.repository();

    if (repo !== null) {
      await checkHealth(this.dialog, { root: repo.root, name: repo.name });
    }
  }

}

function isEditable(target: EventTarget | null): boolean {

  if (!(target instanceof HTMLElement)) {
    return false;
  }

  return target.isContentEditable || target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.tagName === 'SELECT';
}

const KIND_OF_DOSSIER: Record<DossierKind, CommandKind> = { question: 'agent', review: 'agent', conflict: 'plain', work: 'sync', restore: 'plain' };

function readRecent(): string[] {

  const parsed = readStoredJson(RECENT_KEY);

  return Array.isArray(parsed) ? parsed.filter((id): id is string => typeof id === 'string').slice(0, RECENT_LIMIT) : [];
}
