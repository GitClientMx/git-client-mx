import { Dialog } from '@angular/cdk/dialog';
import { CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';

import { UndoStore, describeBlocked, describeRedo, describeUndo } from '../../core/state/undo-store';
import { UndoItem } from '../../core/wails/backend';
import { Icon } from '../../shared/ui/icon';
import { openTimeline } from './timeline-dialog';

/** Zoveel acties staan er in het menu. */
const MAX_ITEMS = 12;

/**
 * De knop Ongedaan maken in de top bar: een menu met de laatste acties die terug kunnen. Een
 * actie die niet meer kan, staat er grijs bij, met de reden. Daaronder wat opnieuw kan.
 */
@Component({
  selector: 'app-undo-menu',
  imports: [CdkMenu, CdkMenuItem, CdkMenuTrigger, DatePipe, Icon],
  template: `
    <button type="button" class="undo-trigger" [cdkMenuTriggerFor]="menu" title="Undo" aria-label="Undo" (cdkMenuOpened)="undo.load()">
      <app-icon name="undo" />
    </button>

    <ng-template #menu>
      <div class="menu" cdkMenu>
        <div class="menu__heading" aria-hidden="true">Undo</div>
        @for (item of items(); track item.id) {
          <button
            type="button"
            class="menu__item"
            cdkMenuItem
            [disabled]="item.blocked !== '' || undo.busy()"
            [title]="item.blocked ? '' : effect(item)"
            (cdkMenuItemTriggered)="undo.undo(item)"
          >
            <span>{{ item.title }}</span>
            <span class="menu__hint">{{ item.at | date: 'd MMM, HH:mm' }}{{ item.blocked ? ' · ' + blocked(item) : '' }}</span>
          </button>
        } @empty {
          <p class="menu__hint undo-empty">Nothing to undo yet.</p>
        }
        @if (redoItems().length > 0) {
          <div class="menu__heading" aria-hidden="true">Redo</div>
          @for (item of redoItems(); track item.id) {
            <button
              type="button"
              class="menu__item"
              cdkMenuItem
              [disabled]="item.blocked !== '' || undo.busy()"
              [title]="item.blocked ? '' : redoEffect(item)"
              (cdkMenuItemTriggered)="undo.redo(item)"
            >
              <span>{{ item.title }}</span>
              <span class="menu__hint">{{ item.at | date: 'd MMM, HH:mm' }}{{ item.blocked ? ' · ' + blocked(item) : '' }}</span>
            </button>
          }
        }
        <div class="menu__separator" role="separator"></div>
        <button type="button" class="menu__item" cdkMenuItem (cdkMenuItemTriggered)="showTimeline()">
          <span>Action timeline…</span>
          <span class="menu__hint">Everything you can undo or redo, in order</span>
        </button>
      </div>
    </ng-template>
  `,
  styles: `
    .undo-trigger {
      display: inline-flex;
      align-items: center;
      justify-content: center;
      width: 32px;
      height: 32px;
      border: 1px solid transparent;
      border-radius: var(--radius-sm);
      background: none;
      color: var(--color-text-muted);
      cursor: pointer;

      &:hover,
      &[aria-expanded='true'] {
        border-color: var(--color-border);
        background: var(--color-bg-hover);
        color: var(--color-text);
      }
    }

    .undo-empty {
      padding: var(--space-1) var(--space-2);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class UndoMenu {

  protected readonly undo = inject(UndoStore);
  protected readonly effect = describeUndo;
  protected readonly redoEffect = describeRedo;
  protected readonly items = computed(() => this.undo.items().slice(0, MAX_ITEMS));
  protected readonly redoItems = computed(() => this.undo.redoItems().slice(0, MAX_ITEMS));

  private readonly dialog = inject(Dialog);

  protected showTimeline(): void {

    void openTimeline(this.dialog);
  }

  protected blocked(item: UndoItem): string {

    return describeBlocked(item.blocked);
  }
}
