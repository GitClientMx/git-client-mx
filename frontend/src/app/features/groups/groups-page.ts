import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { Router } from '@angular/router';

import { START_VIEW } from '../../core/start-view';
import { GroupFetchView, GroupStore } from '../../core/state/group-store';
import { Group, GroupFolder } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { confirm } from '../../shared/ui/confirm-dialog';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { Icon } from '../../shared/ui/icon';
import { PluralPipe } from '../../shared/ui/plural-pipe';
import { prompt } from '../../shared/ui/prompt-dialog';
import { fetchLabel, fetchSummary, folderProblem } from './groups-text';

/**
 * Groepen van repositories: een naam en een lijst mappen. Een groep open je in één keer als tabs, Fetch haalt alle repositories van
 * de groep op (met voortgang en een samenvatting per repository), en Across repositories toont wat er per repository speelt.
 * Een map die niet meer bestaat, wordt gemeld en blijft staan tot de gebruiker hem zelf haalt.
 */
@Component({
  selector: 'app-groups-page',
  imports: [ErrorBanner, Icon, PluralPipe],
  templateUrl: './groups-page.html',
  styleUrl: './groups-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class GroupsPage {

  protected readonly store = inject(GroupStore);
  private readonly dialog = inject(Dialog);
  private readonly router = inject(Router);

  protected readonly errorMessage = errorText(this.store.error, true);
  protected readonly fetchLabel = fetchLabel;
  protected readonly folderProblem = folderProblem;
  /** Wat het laatste openen als tabs niet kon openen, per groep. */
  protected readonly notOpened = signal<{ group: string; folders: GroupFolder[] } | null>(null);
  protected readonly fetchSummary = fetchSummary;

  constructor() {

    void this.store.load();
  }

  protected async create(): Promise<void> {

    const answer = await prompt(this.dialog, { title: 'New group', label: 'Name', confirm: 'Create' });

    if (answer !== null) {
      await this.store.create(answer.value);
    }
  }

  protected async rename(group: Group): Promise<void> {

    const answer = await prompt(this.dialog, { title: `Rename ${group.name}`, label: 'New name', value: group.name, confirm: 'Rename' });

    if (answer !== null) {
      await this.store.rename(group.name, answer.value);
    }
  }

  protected async remove(group: Group): Promise<void> {

    const sure = await confirm(this.dialog, {
      title: `Delete ${group.name}?`,
      message: 'The group is removed. The repositories in it stay where they are, and tabs that are open stay open.',
      confirm: 'Delete group',
      danger: true,
    });

    if (sure) {
      await this.store.remove(group.name);
    }
  }

  protected async addFolder(group: Group): Promise<void> {

    await this.store.addFolder(group.name);
  }

  protected async removeFolder(group: Group, folder: GroupFolder): Promise<void> {

    await this.store.removeFolder(group.name, folder.path);
  }

  protected async openAll(group: Group): Promise<void> {

    this.notOpened.set(null);

    const result = await this.store.openAll(group.name);

    if (result.skipped.length > 0) {
      this.notOpened.set({ group: group.name, folders: result.skipped });
    }

    if (result.opened > 0) {
      await this.router.navigateByUrl(START_VIEW);
    }
  }

  protected async fetch(group: Group): Promise<void> {

    await this.store.fetchGroup(group.name);
  }

  protected across(group: Group): void {

    void this.router.navigate(['/across'], { queryParams: { group: group.name } });
  }

  protected acrossTabs(): void {

    void this.router.navigate(['/across']);
  }

  /** Of de voortgang van het ophalen bij deze groep hoort. */
  protected fetchOf(group: Group): GroupFetchView | null {

    const view = this.store.fetch();

    return view !== null && view.group.toLowerCase() === group.name.toLowerCase() ? view : null;
  }
}
