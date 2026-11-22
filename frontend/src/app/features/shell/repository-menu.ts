import { Dialog } from '@angular/cdk/dialog';
import { CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';
import { Router } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { SystemStore } from '../../core/state/system-store';
import { RecentRepository } from '../../core/wails/backend';
import { Icon } from '../../shared/ui/icon';
import { checkHealth } from '../health/health-dialog';
import { cloneAndOpen } from '../start/clone-dialog';
import { createAndOpen } from '../start/new-repository-dialog';
import { START_VIEW } from '../../core/start-view';

/** Zoveel recente repositories staan er in het menu; de rest staat op het startscherm. */
const MAX_RECENT = 8;

/**
 * De recente repositories voor het menu: zonder de open repository en zonder mappen die er niet meer zijn. Die laatste staan met
 * een knop om ze te vergeten op het startscherm; in het menu waren ze alleen ruis (uitgegrijsd en niet te openen).
 */
export function menuRecent(recent: readonly RecentRepository[], openRoot: string | undefined): RecentRepository[] {

  return recent.filter((r) => r.exists && r.path !== openRoot).slice(0, MAX_RECENT);
}

/**
 * De repository-knop links in de top bar: welke repository open is, en een menu om een andere te
 * openen (ook uit de recente lijst), te klonen of nieuw te maken, hem te controleren of te sluiten.
 */
@Component({
  selector: 'app-repository-menu',
  imports: [CdkMenu, CdkMenuItem, CdkMenuTrigger, Icon],
  templateUrl: './repository-menu.html',
  styleUrl: './menu.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RepositoryMenu {

  protected readonly repositories = inject(RepositoryStore);
  protected readonly system = inject(SystemStore);
  private readonly router = inject(Router);
  private readonly dialog = inject(Dialog);
  protected readonly cloneAndOpen = cloneAndOpen;
  protected readonly createAndOpen = createAndOpen;

  /** De recente repositories zonder de open repository. */
  protected readonly recent = computed(() => {
    const root = this.repositories.repository()?.root;

    return menuRecent(this.repositories.recent(), root);
  });

  protected async choose(): Promise<void> {

    if (await this.repositories.chooseAndOpen()) {
      await this.router.navigateByUrl(START_VIEW);
    } else if (this.repositories.error() !== null) {
      // Het startscherm toont de fout.
      await this.router.navigateByUrl('/');
    }
  }

  /** Kloont of maakt een repository met `create`, en gaat daarna naar de werkbak in zijn tab. */
  protected async openNew(create: (dialog: Dialog, repositories: RepositoryStore) => Promise<boolean>): Promise<void> {

    if (await create(this.dialog, this.repositories)) {
      await this.router.navigateByUrl(START_VIEW);
    }
  }

  /** De gezondheidscontrole van de open repository. */
  protected async checkHealth(): Promise<void> {

    const repo = this.repositories.repository();

    if (repo !== null) {
      await checkHealth(this.dialog, { root: repo.root, name: repo.name });
    }
  }

  protected async openRecent(path: string): Promise<void> {

    await this.router.navigateByUrl((await this.repositories.open(path)) ? START_VIEW : '/');
  }

  /** Sluit de actieve tab; is er geen andere, dan naar het startscherm. */
  protected async close(): Promise<void> {

    await this.repositories.close();

    if (!this.repositories.isOpen()) {
      await this.router.navigateByUrl('/');
    }
  }
}
