import { Dialog } from '@angular/cdk/dialog';
import { Injectable, inject } from '@angular/core';
import { Router } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { SubmoduleStore } from '../../core/state/submodule-store';
import { cloneAndOpen } from '../start/clone-dialog';
import { createProjectAndOpen } from '../start/new-project-wizard';
import { createAndOpen } from '../start/new-repository-dialog';
import { addSubmoduleWithDialog } from '../submodules/add-submodule-dialog';
import { openLfsPatterns } from '../submodules/lfs-patterns-dialog';
import { openSkippedFiles } from '../changes/skipped-files-dialog';
import { TopBarMenus } from '../shell/top-bar-menus';
import { START_VIEW } from '../../core/start-view';
import { Command, CommandFactory } from './command';

/** De repositories in de palette: tabs, openen, klonen, nieuw en recent. */
@Injectable({ providedIn: 'root' })
export class RepositoryCommands {

  private readonly factory = inject(CommandFactory);
  private readonly router = inject(Router);
  private readonly dialog = inject(Dialog);
  private readonly repositories = inject(RepositoryStore);
  private readonly menus = inject(TopBarMenus);
  private readonly submodules = inject(SubmoduleStore);

  /** Wat er met de open repository en zijn tabs kan. */
  open(syncBusy: boolean): Command[] {

    const commands: Command[] = [
      this.command('repository.close', 'Close repository', 'Repository', () => this.closeRepository()),
      {
        ...this.command('repository.addSubmodule', 'Add submodule…', 'Repository', () => addSubmoduleWithDialog(this.dialog, this.submodules)),
        detail: 'Clone another repository into a folder of this one',
        disabled: syncBusy,
        reason: 'Wait for the running fetch, pull or push',
      },
      {
        ...this.command('repository.lfsPatterns', 'Git LFS patterns…', 'Repository', () => openLfsPatterns(this.dialog)),
        detail: 'Which files are kept in Git LFS',
      },
      {
        ...this.command('repository.skippedFiles', 'Files with ignored changes…', 'Repository', () => openSkippedFiles(this.dialog)),
        detail: 'Local changes git ignores (skip-worktree)',
      },
    ];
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

    return commands;
  }

  /** Wisselen, openen, klonen en de recente repositories; ook zonder open repository. */
  anywhere(): Command[] {

    const commands: Command[] = [];

    commands.push(
      {
        ...this.command('repository.menu', 'Switch repository…', 'Repository', () => this.menus.openRepository()),
        detail: 'The recent repositories; open a folder, clone or start one',
      },
      this.command('repository.open', 'Open repository…', 'Repository', () => this.openRepository()),
      this.command('repository.clone', 'Clone repository…', 'Repository', () => this.openNew(cloneAndOpen)),
      this.command('repository.new', 'New repository…', 'Repository', () => this.openNew(createAndOpen)),
      {
        ...this.command('repository.project', 'New project…', 'Repository', () => this.openNew(createProjectAndOpen)),
        detail: 'A wizard: the generator of your stack, tests, CI and a first commit',
      },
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

    return commands;
  }

  private command(id: string, label: string, group: string, run: () => unknown): Command {

    return this.factory.command(id, label, group, run);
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
