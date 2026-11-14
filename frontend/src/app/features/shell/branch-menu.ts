import { Dialog } from '@angular/cdk/dialog';
import { CdkConnectedOverlay, CdkOverlayOrigin, ConnectedPosition } from '@angular/cdk/overlay';
import { ChangeDetectionStrategy, Component, ElementRef, computed, inject, signal, viewChild } from '@angular/core';
import { RouterLink } from '@angular/router';

import { BranchStore } from '../../core/state/branch-store';
import { OperationStore } from '../../core/state/operation-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { BranchInfo } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { headLabel } from '../../shared/head-label';
import { Icon } from '../../shared/ui/icon';
import { prompt } from '../../shared/ui/prompt-dialog';
import { AskClaude } from '../assistant/ask-claude';
import { StashRetry } from '../stash/stash-retry';

/** Het paneel komt onder de knop, links uitgelijnd; past dat niet, dan erboven. */
const POSITIONS: ConnectedPosition[] = [
  { originX: 'start', originY: 'bottom', overlayX: 'start', overlayY: 'top', offsetY: 4 },
  { originX: 'start', originY: 'top', overlayX: 'start', overlayY: 'bottom', offsetY: -4 },
];

/** Een branch in het paneel, met zijn plaats in de hele lijst (voor de pijltjes). */
interface Choice {
  branch: BranchInfo;
  index: number;
  /** Zoals hij in de lijst staat: bij een remote branch zonder de remote ervoor. */
  label: string;
  remote: boolean;
}

/** Een kop met zijn branches: Local, of de naam van een remote. */
interface Group {
  label: string;
  choices: Choice[];
}

/**
 * De branch-knop in de top bar: de huidige branch, en een paneel om snel te wisselen (met een
 * zoekveld) of een nieuwe branch te maken. Alles verder staat bij Branches.
 *
 * Het paneel toont de lokale branches en daaronder die van elke remote. Een remote branch kiezen
 * wisselt naar de lokale branch met dezelfde naam, of maakt er een die hem volgt (zoals Check out
 * bij Branches).
 *
 * Het zoekveld is een combobox: pijltjes kiezen een branch in de lijst, Enter wisselt, Escape
 * sluit.
 */
@Component({
  selector: 'app-branch-menu',
  imports: [CdkConnectedOverlay, CdkOverlayOrigin, RouterLink, Icon, AskClaude, StashRetry],
  templateUrl: './branch-menu.html',
  styleUrl: './menu.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class BranchMenu {

  protected readonly store = inject(BranchStore);
  private readonly repositories = inject(RepositoryStore);
  private readonly operations = inject(OperationStore);
  private readonly dialog = inject(Dialog);

  private readonly input = viewChild<ElementRef<HTMLInputElement>>('search');

  protected readonly positions = POSITIONS;
  protected readonly open = signal(false);
  protected readonly filter = signal('');
  protected readonly active = signal(0);

  protected readonly label = computed(() => {
    const head = this.repositories.repository()?.head;

    return head === undefined ? '' : headLabel(head);
  });
  /** Wisselen kan niet zonder commits, en niet midden in een merge of rebase. */
  protected readonly disabled = computed(() => this.repositories.repository()?.head.unborn !== false || this.operations.operation() !== null);
  /** Lokaal, dan per remote; het zoekveld filtert op de hele naam, dus ook op "origin/". */
  protected readonly groups = computed<Group[]>(() => {
    const filter = this.filter().toLowerCase();
    const matches = (branch: BranchInfo): boolean => branch.name.toLowerCase().includes(filter);
    const groups: Group[] = [];
    let index = 0;

    const local = this.store.local().filter(matches);

    if (local.length > 0) {
      groups.push({ label: 'Local', choices: local.map((branch) => ({ branch, index: index++, label: branch.name, remote: false })) });
    }

    for (const remote of this.store.remotes()) {
      const branches = this.store.remote().filter((branch) => branch.name.startsWith(`${remote}/`) && matches(branch));

      if (branches.length > 0) {
        groups.push({ label: remote, choices: branches.map((branch) => ({ branch, index: index++, label: branch.name.slice(remote.length + 1), remote: true })) });
      }
    }

    return groups;
  });
  /** Alle branches in de volgorde van het paneel. */
  protected readonly choices = computed(() => this.groups().flatMap((group) => group.choices));
  protected readonly errorMessage = computed(() => {
    const error = this.store.actionError();

    return error === null ? null : describeError(error);
  });

  protected toggle(): void {

    if (this.open()) {
      this.close();

      return;
    }

    this.filter.set('');
    this.active.set(0);
    this.store.dismissActionError();
    this.store.activate();
    void this.store.load();
    this.open.set(true);
  }

  protected close(): void {

    this.open.set(false);
  }

  /** Het zoekveld krijgt de focus zodra het paneel er is. */
  protected focusSearch(): void {

    this.input()?.nativeElement.focus();
  }

  protected onInput(event: Event): void {

    this.filter.set((event.target as HTMLInputElement).value);
    this.active.set(0);
  }

  protected onKeydown(event: KeyboardEvent): void {

    const count = this.choices().length;

    switch (event.key) {
      case 'ArrowDown':
        event.preventDefault();
        this.moveTo(count === 0 ? 0 : (this.active() + 1) % count);
        break;
      case 'ArrowUp':
        event.preventDefault();
        this.moveTo(count === 0 ? 0 : (this.active() - 1 + count) % count);
        break;
      case 'Enter': {
        event.preventDefault();

        const choice = this.choices()[this.active()];

        if (choice !== undefined) {
          void this.choose(choice);
        }

        break;
      }
      case 'Escape':
        event.preventDefault();
        this.close();
        break;
    }
  }

  /** Kiest de branch met de pijltjes, en houdt hem in beeld als de lijst langer is dan het paneel. */
  private moveTo(index: number): void {

    this.active.set(index);
    document.getElementById(this.optionId(index))?.scrollIntoView?.({ block: 'nearest' });
  }

  /**
   * Wisselt naar de gekozen branch. Een remote branch gaat via de lokale branch met dezelfde
   * naam: staat die er al en is hij de huidige, dan valt er niets te wisselen.
   */
  protected async choose(choice: Choice): Promise<void> {

    const local = choice.remote ? this.store.local().find((branch) => branch.name === choice.label) : choice.branch;

    if (local?.current) {
      this.close();

      return;
    }

    // Lukt het niet (git weigert om lokale wijzigingen), dan blijft het paneel open met de melding.
    const switched = choice.remote ? await this.store.checkoutRemote(choice.branch.name) : await this.store.switchTo(choice.branch.name);

    if (switched) {
      this.close();
    }
  }

  protected ariaLabel(choice: Choice): string {

    if (choice.remote) {
      return `${choice.branch.name}, remote branch`;
    }

    return choice.branch.current ? `${choice.branch.name}, current branch` : choice.branch.name;
  }

  protected async create(): Promise<void> {

    this.close();

    const result = await prompt(this.dialog, {
      title: 'New branch',
      label: 'Name',
      confirm: 'Create',
      hint: 'From the current commit. For example feature/login. No spaces.',
      checkbox: { label: 'Switch to the new branch right away', value: true },
    });

    if (result !== null) {
      await this.store.create(result.value, '', result.checked);
    }
  }

  protected optionId(index: number): string {

    return `branch-option-${index}`;
  }
}
