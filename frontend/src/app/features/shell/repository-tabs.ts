import { CdkContextMenuTrigger, CdkMenu, CdkMenuItem } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';
import { Router } from '@angular/router';

import { OperationStore } from '../../core/state/operation-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { SyncStore } from '../../core/state/sync-store';
import { Repository } from '../../core/wails/backend';
import { Icon } from '../../shared/ui/icon';
import { CopyText } from '../../shared/ui/copy-text';
import { START_VIEW } from '../../core/start-view';

/**
 * De tabs met open repositories, boven de top bar; pas te zien vanaf twee. Klikken wisselt,
 * het kruisje of de middelste muisknop sluit, + opent er nog een. Tijdens een synchronisatie,
 * merge of rebase kan er niet gewisseld worden: die loopt in de actieve repository. Een
 * rechtsklik op een tab sluit hem, de andere of alle, of kopieert het pad.
 */
@Component({
  selector: 'app-repository-tabs',
  imports: [CdkContextMenuTrigger, CdkMenu, CdkMenuItem, Icon],
  template: `
    @if (repositories.tabs().length > 1) {
      <div class="repo-tabs" role="tablist" aria-label="Open repositories">
        @for (tab of repositories.tabs(); track tab.root) {
          <div
            class="repo-tab"
            [class.repo-tab--active]="tab.root === activeRoot()"
            [cdkContextMenuTriggerFor]="tabMenu"
            [cdkContextMenuTriggerData]="{ $implicit: tab }"
          >
            <button
              type="button"
              role="tab"
              class="repo-tab__name"
              [attr.aria-selected]="tab.root === activeRoot()"
              [disabled]="tab.root !== activeRoot() && locked()"
              [title]="locked() && tab.root !== activeRoot() ? 'Wait until the sync or operation has finished' : tab.root"
              (click)="activate(tab)"
              (auxclick)="onAuxClick($event, tab)"
            >
              <app-icon name="repository" [size]="14" />
              {{ tab.name }}
            </button>
            <button type="button" class="repo-tab__close" [attr.aria-label]="'Close ' + tab.name" [title]="'Close ' + tab.name" (click)="close(tab)">
              <app-icon name="close" [size]="12" />
            </button>
          </div>
        }
        <button type="button" class="repo-tabs__add" title="Open another repository" aria-label="Open another repository" [disabled]="locked()" (click)="openAnother()">
          <app-icon name="plus" [size]="14" />
        </button>
      </div>
    }

    <ng-template #tabMenu let-tab>
      <div class="menu" cdkMenu>
        <button type="button" class="menu__item" cdkMenuItem (cdkMenuItemTriggered)="close(tab)">
          <app-icon name="close" [size]="14" />
          <span>Close</span>
        </button>
        <!-- De andere sluiten maakt deze actief, en wisselen kan niet tijdens een synchronisatie. -->
        <button type="button" class="menu__item" cdkMenuItem [disabled]="tab.root !== activeRoot() && locked()" (cdkMenuItemTriggered)="closeOthers(tab)">
          <app-icon name="close" [size]="14" />
          <span>Close other tabs</span>
        </button>
        <button type="button" class="menu__item" cdkMenuItem [disabled]="locked()" (cdkMenuItemTriggered)="closeAll()">
          <app-icon name="close" [size]="14" />
          <span>Close all tabs</span>
        </button>
        <div class="menu__separator" role="separator"></div>
        <button type="button" class="menu__item" cdkMenuItem (cdkMenuItemTriggered)="copier.copy(tab.root, 'the folder path')">
          <app-icon name="copy" [size]="14" />
          <span>Copy path</span>
        </button>
      </div>
    </ng-template>
  `,
  styles: `
    .repo-tabs {
      display: flex;
      align-items: flex-end;
      gap: 2px;
      padding: var(--space-1) var(--space-2) 0;
      overflow-x: auto;
      border-bottom: 1px solid var(--color-border);
      background: var(--color-bg-sunken);
    }

    .repo-tab {
      display: flex;
      align-items: center;
      max-width: 220px;
      border: 1px solid transparent;
      border-bottom: none;
      border-radius: var(--radius-sm) var(--radius-sm) 0 0;
      color: var(--color-text-muted);

      &:hover {
        background: var(--color-bg-hover);
      }

      &--active,
      &--active:hover {
        border-color: var(--color-border);
        background: var(--color-bg-subtle);
        color: var(--color-text);
      }
    }

    .repo-tab__name {
      display: flex;
      align-items: center;
      gap: var(--space-1);
      min-width: 0;
      padding: var(--space-1) var(--space-1) var(--space-1) var(--space-2);
      overflow: hidden;
      border: none;
      background: none;
      color: inherit;
      font: inherit;
      text-overflow: ellipsis;
      white-space: nowrap;
      cursor: pointer;

      &:disabled {
        cursor: default;
        opacity: 0.6;
      }
    }

    .repo-tab__close,
    .repo-tabs__add {
      display: inline-flex;
      align-items: center;
      justify-content: center;
      width: 22px;
      height: 22px;
      margin-right: 2px;
      border: none;
      border-radius: var(--radius-sm);
      background: none;
      color: var(--color-text-muted);
      cursor: pointer;

      &:hover:not(:disabled) {
        background: var(--color-bg-hover);
        color: var(--color-text);
      }
    }

    .repo-tabs__add {
      align-self: center;
      margin-left: var(--space-1);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RepositoryTabs {

  protected readonly repositories = inject(RepositoryStore);
  private readonly sync = inject(SyncStore);
  private readonly operations = inject(OperationStore);
  private readonly router = inject(Router);
  protected readonly copier = inject(CopyText);

  protected readonly activeRoot = computed(() => this.repositories.repository()?.root ?? null);
  /** Wisselen kan niet terwijl er iets loopt in de actieve repository. */
  protected readonly locked = computed(() => this.sync.busy() || this.operations.busy());

  protected activate(tab: Repository): void {

    void this.repositories.activate(tab.root);
  }

  protected onAuxClick(event: MouseEvent, tab: Repository): void {

    if (event.button === 1) {
      event.preventDefault();
      void this.close(tab);
    }
  }

  protected async close(tab: Repository): Promise<void> {

    await this.repositories.close(tab.root);

    if (!this.repositories.isOpen()) {
      await this.router.navigateByUrl('/');
    }
  }

  /** Sluit alle tabs behalve deze, die dan actief is. */
  protected async closeOthers(tab: Repository): Promise<void> {

    await this.repositories.activate(tab.root);

    for (const other of this.repositories.tabs().filter((t) => t.root !== tab.root)) {
      await this.repositories.close(other.root);
    }
  }

  /** Sluit alle tabs en gaat naar het startscherm. */
  protected async closeAll(): Promise<void> {

    await this.repositories.closeAll();
    await this.router.navigateByUrl('/');
  }

  protected async openAnother(): Promise<void> {

    if (await this.repositories.chooseAndOpen()) {
      await this.router.navigateByUrl(START_VIEW);
    }
  }
}
