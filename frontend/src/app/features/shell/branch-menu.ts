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

/**
 * De branch-knop in de top bar: de huidige branch, en een paneel om snel te wisselen (met een
 * zoekveld) of een nieuwe branch te maken. Alles verder staat bij Branches.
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
  protected readonly branches = computed(() => {
    const filter = this.filter().toLowerCase();

    return this.store.local().filter((b) => b.name.toLowerCase().includes(filter));
  });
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

    const count = this.branches().length;

    switch (event.key) {
      case 'ArrowDown':
        event.preventDefault();
        this.active.set(count === 0 ? 0 : (this.active() + 1) % count);
        break;
      case 'ArrowUp':
        event.preventDefault();
        this.active.set(count === 0 ? 0 : (this.active() - 1 + count) % count);
        break;
      case 'Enter': {
        event.preventDefault();

        const branch = this.branches()[this.active()];

        if (branch !== undefined) {
          void this.switchTo(branch);
        }

        break;
      }
      case 'Escape':
        event.preventDefault();
        this.close();
        break;
    }
  }

  protected async switchTo(branch: BranchInfo): Promise<void> {

    if (branch.current) {
      this.close();

      return;
    }

    // Lukt het niet (git weigert om lokale wijzigingen), dan blijft het paneel open met de melding.
    if (await this.store.switchTo(branch.name)) {
      this.close();
    }
  }

  protected async create(): Promise<void> {

    this.close();

    const result = await prompt(this.dialog, {
      title: 'Nieuwe branch',
      label: 'Naam',
      confirm: 'Aanmaken',
      hint: 'Vanaf de huidige commit. Bijvoorbeeld feature/inloggen. Geen spaties.',
      checkbox: { label: 'Direct naar de nieuwe branch wisselen', value: true },
    });

    if (result !== null) {
      await this.store.create(result.value, '', result.checked);
    }
  }

  protected optionId(index: number): string {

    return `branch-option-${index}`;
  }
}
