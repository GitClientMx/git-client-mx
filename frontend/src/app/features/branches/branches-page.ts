import { Clipboard } from '@angular/cdk/clipboard';
import { Dialog } from '@angular/cdk/dialog';
import { CdkContextMenuTrigger, CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { DatePipe, NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { Router } from '@angular/router';

import { BranchStore } from '../../core/state/branch-store';
import { OperationOutcome, OperationStore } from '../../core/state/operation-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { BranchInfo, TagInfo } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { confirm } from '../../shared/ui/confirm-dialog';
import { Icon } from '../../shared/ui/icon';
import { prompt } from '../../shared/ui/prompt-dialog';
import { confirmMerge } from './merge-dialog';
import { AskClaude } from '../assistant/ask-claude';
import { StashRetry } from '../stash/stash-retry';

/** De remote branches van één remote. */
interface RemoteGroup {
  remote: string;
  branches: BranchInfo[];
}

/**
 * De weergave Branches: lokale branches (wisselen, aanmaken, hernoemen, verwijderen), remote
 * branches (uitchecken) en tags. Elk ervan is in de huidige branch te mergen, of de huidige
 * branch erop te rebasen. Die acties staan per rij in een menu: de knop rechts, of een rechtsklik.
 */
@Component({
  selector: 'app-branches-page',
  imports: [CdkContextMenuTrigger, CdkMenu, CdkMenuItem, CdkMenuTrigger, DatePipe, NgTemplateOutlet, AskClaude, Icon, StashRetry],
  templateUrl: './branches-page.html',
  styleUrl: './branches-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class BranchesPage {

  protected readonly store = inject(BranchStore);
  protected readonly operations = inject(OperationStore);
  private readonly repositories = inject(RepositoryStore);
  private readonly dialog = inject(Dialog);
  private readonly clipboard = inject(Clipboard);
  private readonly router = inject(Router);

  protected readonly filter = signal('');

  protected readonly local = computed(() => this.store.local().filter((b) => this.matches(b.name)));
  protected readonly remoteGroups = computed<RemoteGroup[]>(() =>
    this.store.remotes().map((remote) => ({
      remote,
      branches: this.store.remote().filter((b) => b.name.startsWith(`${remote}/`) && this.matches(b.name)),
    })),
  );
  protected readonly tags = computed(() => this.store.tags().filter((t) => this.matches(t.name)));

  protected readonly errorMessage = computed(() => {
    const error = this.store.error();

    return error === null ? null : describeError(error);
  });
  protected readonly actionErrorMessage = computed(() => {
    const error = this.store.actionError();

    return error === null ? null : describeError(error);
  });
  protected readonly operationErrorMessage = computed(() => {
    const error = this.operations.error();

    return error === null ? null : describeError(error);
  });

  /** De naam van wat er nu uitgecheckt is: de branch, of HEAD als die los staat. */
  protected readonly current = computed(() => this.repositories.repository()?.head.branch || 'HEAD');
  /** Mergen en rebasen kan niet zonder commits, en niet terwijl er al iets loopt. */
  protected readonly canIntegrate = computed(
    () => this.repositories.repository()?.head.unborn === false && this.operations.operation() === null && !this.operations.busy() && !this.store.busy(),
  );

  constructor() {

    this.store.activate();
  }

  protected onFilter(event: Event): void {

    this.filter.set((event.target as HTMLInputElement).value.trim().toLowerCase());
  }

  protected switchTo(branch: BranchInfo): void {

    void this.store.switchTo(branch.name);
  }

  protected checkout(branch: BranchInfo): void {

    void this.store.checkoutRemote(branch.name);
  }

  /** Een nieuwe branch vanaf HEAD, of vanaf een branch of tag als die is meegegeven. */
  protected async create(from?: BranchInfo | TagInfo): Promise<void> {

    const result = await prompt(this.dialog, {
      title: from === undefined ? 'Nieuwe branch' : `Nieuwe branch vanaf ${from.name}`,
      label: 'Naam',
      confirm: 'Aanmaken',
      hint: 'Bijvoorbeeld feature/inloggen. Geen spaties.',
      checkbox: { label: 'Direct naar de nieuwe branch wisselen', value: true },
    });

    if (result !== null) {
      await this.store.create(result.value, from === undefined ? '' : startPoint(from), result.checked);
    }
  }

  protected async rename(branch: BranchInfo): Promise<void> {

    const result = await prompt(this.dialog, { title: `${branch.name} hernoemen`, label: 'Nieuwe naam', value: branch.name, confirm: 'Hernoemen' });

    if (result !== null && result.value !== branch.name) {
      await this.store.rename(branch.name, result.value);
    }
  }

  protected async delete(branch: BranchInfo): Promise<void> {

    const remote = branch.upstream !== '' && !branch.upstreamGone ? `Op de remote blijft ${branch.upstream} bestaan.` : 'Hij staat niet op een remote.';
    const ok = await confirm(this.dialog, {
      title: `${branch.name} verwijderen?`,
      message: `De branch verdwijnt lokaal. ${remote}`,
      confirm: 'Verwijderen',
      danger: true,
    });

    if (!ok || (await this.store.delete(branch.name, false)) !== 'not_merged') {
      return;
    }

    const force = await confirm(this.dialog, {
      title: `${branch.name} heeft commits die nergens anders staan`,
      message: 'Ze staan niet in de huidige branch en niet op de remote. Na verwijderen zijn ze alleen nog via de reflog terug te halen.',
      confirm: 'Toch verwijderen',
      danger: true,
    });

    if (force) {
      await this.store.delete(branch.name, true);
    }
  }

  /** Merget een branch of tag in de huidige branch, na een dialoog met de keuze voor --no-ff. */
  protected async merge(ref: BranchInfo | TagInfo): Promise<void> {

    const choice = await confirmMerge(this.dialog, ref.name, this.current());

    if (choice !== null) {
      await this.afterOperation(await this.operations.merge(ref.name, choice.noFF));
    }
  }

  /** Bouwt de huidige branch opnieuw op bovenop een branch of tag. */
  protected async rebase(onto: BranchInfo | TagInfo): Promise<void> {

    const current = this.current();
    const branch = this.store.local().find((b) => b.current);
    const pushed = branch !== undefined && branch.upstream !== '' && !branch.upstreamGone;
    const ok = await confirm(this.dialog, {
      title: `${current} rebasen op ${onto.name}?`,
      message:
        `De eigen commits van ${current} worden opnieuw toegepast bovenop ${onto.name}, en krijgen daarbij nieuwe hashes.` +
        (pushed ? `\nStaan ze al op ${branch.upstream}, dan is daarna een force push nodig; dat kan nog niet vanuit de app.` : ''),
      confirm: 'Rebasen',
    });

    if (ok) {
      await this.afterOperation(await this.operations.rebase(onto.name));
    }
  }

  /** De volledige naam, bij een remote branch met de remote ervoor (origin/main). */
  protected copyName(ref: BranchInfo | TagInfo): void {

    this.clipboard.copy(ref.name);
  }

  /** Bij conflicten naar Wijzigingen: daar staan ze, met de balk om verder te gaan. */
  private async afterOperation(outcome: OperationOutcome): Promise<void> {

    if (outcome === 'conflict') {
      await this.router.navigateByUrl('/changes');
    }
  }

  /** Een korte beschrijving van hoe een lokale branch zich tot zijn upstream verhoudt. */
  protected tracking(branch: BranchInfo): string {

    if (branch.upstream === '') {
      return 'geen upstream';
    }

    if (branch.upstreamGone) {
      return `${branch.upstream} is verwijderd`;
    }

    const parts = [branch.ahead > 0 ? `↑${branch.ahead}` : '', branch.behind > 0 ? `↓${branch.behind}` : ''].filter((part) => part !== '');

    return parts.length === 0 ? branch.upstream : `${branch.upstream} ${parts.join(' ')}`;
  }

  protected shortName(branch: BranchInfo, remote: string): string {

    return branch.name.slice(remote.length + 1);
  }

  private matches(name: string): boolean {

    const filter = this.filter();

    return filter === '' || name.toLowerCase().includes(filter);
  }
}

/** Een branch op zijn naam; een tag op zijn commit, zodat een tag nooit als optie of revisie-uitdrukking gelezen wordt. */
function startPoint(from: BranchInfo | TagInfo): string {

  return 'remote' in from ? from.name : from.commit;
}
