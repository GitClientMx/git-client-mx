import { Dialog } from '@angular/cdk/dialog';
import { Injectable, computed, inject } from '@angular/core';
import { Router } from '@angular/router';

import { AssistantStore } from '../../core/state/assistant-store';
import { BranchStore } from '../../core/state/branch-store';
import { ChangesStore } from '../../core/state/changes-store';
import { LfsLockStore } from '../../core/state/lfs-lock-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { StashStore } from '../../core/state/stash-store';
import { SubmoduleStore } from '../../core/state/submodule-store';
import { SyncStore } from '../../core/state/sync-store';
import { UndoStore } from '../../core/state/undo-store';
import { ThemeService } from '../../core/theme/theme.service';
import { DiffPreferences } from '../../shared/diff/diff-preferences';
import { confirm } from '../../shared/ui/confirm-dialog';
import { prompt } from '../../shared/ui/prompt-dialog';
import { openCompare } from '../compare/compare-link';
import { lockFileWithPrompt } from '../submodules/lfs-lock-dialog';
import { checkHealth } from '../health/health-dialog';
import { showDiagnostics } from '../diagnostics/diagnostics-dialog';
import { showRepoTour } from '../history/repo-tour-dialog';
import { editIssueTrackers } from '../issues/issue-trackers-dialog';
import { editRemotes } from '../remotes/remotes-dialog';
import { cloneAndOpen } from '../start/clone-dialog';
import { createAndOpen } from '../start/new-repository-dialog';
import { stashChanges } from '../stash/stash-dialog';
import { pullWithChoice } from '../sync/pull-strategy-dialog';
import { WorktreeActions } from '../worktrees/worktree-actions';
import { START_VIEW } from '../../core/start-view';
import { Lookup } from '../lookup/lookup';

/** Een commando in de command palette, eventueel met een sneltoets. */
export interface Command {
  id: string;
  label: string;
  /** Waar het bij hoort, zoals "Sync"; ook om op te zoeken. */
  group: string;
  /** De sneltoets zoals de gebruiker hem ziet, zoals "Ctrl+Shift+F". */
  shortcut?: string;
  disabled?: boolean;
  run: () => unknown;
}

/** Een sneltoets: de toets (`event.key`, kleine letters) met de modifiers. */
interface Shortcut {
  key: string;
  shift: boolean;
  label: string;
}

/** Ctrl (of Cmd op een Mac) met een toets; met shift ook Shift. */
function shortcut(key: string, shift = false): Shortcut {

  const name = key.length === 1 ? key.toUpperCase() : key;

  return { key: key.toLowerCase(), shift, label: `Ctrl+${shift ? 'Shift+' : ''}${name}` };
}

const SHORTCUTS: Record<string, Shortcut> = {
  palette: shortcut('k'),
  'view.changes': shortcut('1'),
  'view.history': shortcut('2'),
  'view.branches': shortcut('3'),
  'view.stashes': shortcut('4'),
  'view.worktrees': shortcut('5'),
  'view.lostFound': shortcut('6'),
  'view.lookup': shortcut('l'),
  'view.settings': shortcut(','),
  'view.commandLog': shortcut('j'),
  'view.search': shortcut('s', true),
  'sync.fetch': shortcut('f', true),
  'sync.pull': shortcut('l', true),
  'sync.push': shortcut('p', true),
  'claude.toggle': shortcut('a', true),
  'undo.last': shortcut('z', true),
  'repository.next': shortcut('PageDown'),
  'repository.previous': shortcut('PageUp'),
};

/**
 * Alle commando's van de app op één plek: voor de command palette (Ctrl+K) en de sneltoetsen. De
 * lijst hangt af van wat er open is: zonder repository alleen openen, thema en instellingen.
 */
@Injectable({ providedIn: 'root' })
export class Commands {

  private readonly router = inject(Router);
  private readonly lookup = inject(Lookup);
  private readonly dialog = inject(Dialog);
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

  /** Wordt gezet door de App: opent de command palette. */
  openPalette: () => void = () => undefined;

  readonly list = computed<Command[]>(() => {
    const open = this.repositories.isOpen();
    const status = this.changes.status();
    const head = this.repositories.repository()?.head;
    const onBranch = head !== undefined && !head.detached && !head.unborn;
    const syncBusy = this.sync.busy();
    const commands: Command[] = [];

    if (open) {
      commands.push(
        this.command('view.dossiers', 'Go to Dossiers', 'View', () => this.router.navigateByUrl('/dossiers')),
        this.command('view.changes', 'Go to Changes', 'View', () => this.router.navigateByUrl('/changes')),
        this.command('view.lookup', 'Look up…', 'View', () => this.lookup.open()),
        // Wat je opzoekt, opent in het zijpaneel boven waar je mee bezig was (features/lookup).
        this.command('view.history', 'Look up History', 'View', () => this.lookup.open('history')),
        this.command('view.branches', 'Look up Branches', 'View', () => this.lookup.open('branches')),
        this.command('view.stashes', 'Look up Parked work (stashes)', 'View', () => this.lookup.open('stashes')),
        this.command('view.worktrees', 'Look up All worktrees', 'View', () => this.lookup.open('worktrees')),
        this.command('view.lostFound', 'Look up Lost & found', 'View', () => this.lookup.open('lost-found')),
        this.command('view.repoTour', 'Repository tour…', 'View', () => showRepoTour(this.dialog)),
        this.command('view.search', 'Search in files…', 'View', () => this.lookup.open('search')),
        this.command('help.diagnostics', 'Copy diagnostics…', 'Help', () => showDiagnostics(this.dialog)),
        this.command('issues.trackers', 'Issue trackers…', 'Repository', () => editIssueTrackers(this.dialog)),
        this.command('repository.remotes', 'Remotes…', 'Repository', () => editRemotes(this.dialog)),
        this.command('view.compare', 'Compare branches, tags or commits…', 'View', () => openCompare(this.router, onBranch ? head.branch : 'HEAD')),
        { ...this.command('sync.fetch', 'Fetch', 'Sync', () => this.sync.fetch()), disabled: syncBusy },
        {
          ...this.command('sync.pull', 'Pull', 'Sync', () => pullWithChoice(this.dialog, this.sync, status?.ahead ?? 0, status?.behind ?? 0)),
          disabled: syncBusy || !onBranch || (status?.upstream ?? '') === '',
        },
        { ...this.command('sync.push', status?.upstream ? 'Push' : 'Publish', 'Sync', () => this.sync.push()), disabled: syncBusy || !onBranch },
        {
          ...this.command('changes.stageAll', 'Stage all', 'Changes', () => this.changes.stage(this.changes.unstaged().map((file) => file.path))),
          disabled: this.changes.unstaged().length === 0,
        },
        this.command('changes.whyIgnored', 'Why is a file ignored…', 'Changes', () => this.whyIgnored()),
        {
          ...this.command('changes.stash', 'Stash changes…', 'Changes', () => stashChanges(this.dialog, this.stashes, this.changes)),
          disabled: (status?.files.length ?? 0) === 0 || this.changes.conflicted().length > 0,
        },
        this.command('branch.create', 'New branch…', 'Branches', () => this.createBranch()),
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
          commands.push(this.command(`branch.switch.${branch.name}`, `Switch to ${branch.name}`, 'Branches', () => this.branches.switchTo(branch.name)));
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
        this.command('repository.close', 'Close repository', 'Repository', () => this.closeRepository()),
      );

      const tabs = this.repositories.tabs();

      if (tabs.length > 1) {
        commands.push(
          { ...this.command('repository.next', 'Next repository', 'Repository', () => this.repositories.activateNext()), disabled: syncBusy },
          { ...this.command('repository.previous', 'Previous repository', 'Repository', () => this.repositories.activateNext(-1)), disabled: syncBusy },
        );

        for (const tab of tabs) {
          if (tab.root !== this.repositories.repository()?.root) {
            commands.push({ ...this.command(`repository.tab.${tab.root}`, `Go to ${tab.name}`, 'Repository', () => this.repositories.activate(tab.root)), disabled: syncBusy });
          }
        }
      }
    }

    commands.push(
      this.command('repository.open', 'Open repository…', 'Repository', () => this.openRepository()),
      this.command('repository.clone', 'Clone repository…', 'Repository', () => this.openNew(cloneAndOpen)),
      this.command('repository.new', 'New repository…', 'Repository', () => this.openNew(createAndOpen)),
    );

    for (const recent of this.repositories.recent()) {
      if (recent.exists && recent.path !== this.repositories.repository()?.root) {
        commands.push(this.command(`repository.recent.${recent.path}`, `Open ${recent.name}`, 'Recent', () => this.openRecent(recent.path)));
      }
    }

    commands.push(
      this.command('view.settings', 'Go to Settings', 'View', () => this.router.navigateByUrl('/settings')),
      this.command('view.commandLog', 'Show Command log', 'View', () => this.router.navigateByUrl('/command-log')),
      this.command('settings.identity', 'Set name and email address', 'Settings', () => this.router.navigateByUrl('/settings?section=identity')),
      this.command('settings.credentials', 'Manage logins and SSH keys', 'Settings', () => this.router.navigateByUrl('/settings?section=credentials')),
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

  /** De sneltoets van een commando, zoals "Ctrl+Shift+F". */
  shortcutOf(id: string): string | undefined {

    return SHORTCUTS[id]?.label;
  }

  /** Laadt wat de palette nodig heeft: branches en recente repositories. */
  prepare(): void {

    this.branches.activate();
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
    const id = Object.keys(SHORTCUTS).find((name) => SHORTCUTS[name].key === key && SHORTCUTS[name].shift === event.shiftKey);

    if (id === undefined) {
      return false;
    }

    // In een tekstveld of de editor alleen de palette: de rest kan daar iets anders betekenen.
    if (id !== 'palette' && isEditable(event.target)) {
      return false;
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

    return { id, label, group, shortcut: SHORTCUTS[id]?.label, run };
  }

  /**
   * Een LFS-actie op de open repository. Eerst naar Changes: daar staat de groep LFS locks met de
   * foutmelding van de actie, en daar laadt de store de sloten voor de root.
   */
  private async lfsAction(action: (store: LfsLockStore) => Promise<unknown>): Promise<unknown> {

    await this.router.navigateByUrl('/changes');
    this.lfsLocks.activate(this.repositories.repository()?.root ?? null);

    return action(this.lfsLocks);
  }

  /** Zet de adressen van de submodules over; de fout staat in de lijst in Changes, dus eerst daarheen. */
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

    await this.router.navigateByUrl((await this.repositories.open(path)) ? START_VIEW : '/');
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
