import { Clipboard } from '@angular/cdk/clipboard';
import { Dialog } from '@angular/cdk/dialog';
import { CdkContextMenuTrigger, CdkMenu, CdkMenuItem } from '@angular/cdk/menu';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';
import { Router } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { SystemStore } from '../../core/state/system-store';
import { RecentRepository } from '../../core/wails/backend';
import { describeError, errorText } from '../../core/wails/error-messages';
import { Icon } from '../../shared/ui/icon';
import { cloneAndOpen } from './clone-dialog';
import { createAndOpen } from './new-repository-dialog';
import { START_VIEW } from '../../core/start-view';

/**
 * Het startscherm: een repository openen (via de mapkiezer of uit de recente lijst), klonen of
 * nieuw maken, en zien of git bruikbaar is. Een rechtsklik op een recente repository opent hem,
 * kopieert het pad of haalt hem uit de lijst.
 */
@Component({
  selector: 'app-start-page',
  imports: [CdkContextMenuTrigger, CdkMenu, CdkMenuItem, DatePipe, Icon],
  templateUrl: './start-page.html',
  styleUrl: './start-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class StartPage {

  protected readonly system = inject(SystemStore);
  protected readonly repository = inject(RepositoryStore);
  private readonly router = inject(Router);
  private readonly dialog = inject(Dialog);
  protected readonly clipboard = inject(Clipboard);

  protected readonly gitProblem = computed(() => {
    const error = this.system.error();

    if (error !== null) {
      return describeError(error);
    }

    const info = this.system.gitInfo();

    if (info !== null && !info.supported) {
      return `Git ${info.version} is too old; this app needs at least ${info.minimum}.`;
    }

    return null;
  });

  protected readonly openProblem = errorText(this.repository.error);

  constructor() {

    void this.repository.loadRecent();
  }

  protected async open(): Promise<void> {

    if (await this.repository.chooseAndOpen()) {
      await this.router.navigateByUrl(START_VIEW);
    }
  }

  protected async clone(): Promise<void> {

    if (await cloneAndOpen(this.dialog, this.repository)) {
      await this.router.navigateByUrl(START_VIEW);
    }
  }

  protected async create(): Promise<void> {

    if (await createAndOpen(this.dialog, this.repository)) {
      await this.router.navigateByUrl(START_VIEW);
    }
  }

  protected groups(): void {

    void this.router.navigateByUrl('/groups');
  }

  protected async openRecent(recent: RecentRepository): Promise<void> {

    if (await this.repository.open(recent.path)) {
      await this.router.navigateByUrl(START_VIEW);
    }
  }

  protected forget(event: Event, recent: RecentRepository): void {

    event.stopPropagation();
    void this.repository.forgetRecent(recent.path);
  }
}
