import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';
import { Router } from '@angular/router';

import { OperationStore } from '../../core/state/operation-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { SyncStore } from '../../core/state/sync-store';
import { Repository } from '../../core/wails/backend';
import { Icon } from '../../shared/ui/icon';

/**
 * De tabs met open repositories, boven de top bar; pas te zien vanaf twee. Klikken wisselt,
 * het kruisje of de middelste muisknop sluit, + opent er nog een. Tijdens een synchronisatie,
 * merge of rebase kan er niet gewisseld worden: die loopt in de actieve repository.
 */
@Component({
  selector: 'app-repository-tabs',
  imports: [Icon],
  template: `
    @if (repositories.tabs().length > 1) {
      <div class="repo-tabs" role="tablist" aria-label="Open repositories">
        @for (tab of repositories.tabs(); track tab.root) {
          <div class="repo-tab" [class.repo-tab--active]="tab.root === activeRoot()">
            <button
              type="button"
              role="tab"
              class="repo-tab__name"
              [attr.aria-selected]="tab.root === activeRoot()"
              [disabled]="tab.root !== activeRoot() && locked()"
              [title]="locked() && tab.root !== activeRoot() ? 'Wacht tot de synchronisatie of bewerking klaar is' : tab.root"
              (click)="activate(tab)"
              (auxclick)="onAuxClick($event, tab)"
            >
              <app-icon name="repository" [size]="14" />
              {{ tab.name }}
            </button>
            <button type="button" class="repo-tab__close" [attr.aria-label]="tab.name + ' sluiten'" [title]="tab.name + ' sluiten'" (click)="close(tab)">
              <app-icon name="close" [size]="12" />
            </button>
          </div>
        }
        <button type="button" class="repo-tabs__add" title="Nog een repository openen" aria-label="Nog een repository openen" [disabled]="locked()" (click)="openAnother()">
          <app-icon name="plus" [size]="14" />
        </button>
      </div>
    }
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

  protected async openAnother(): Promise<void> {

    if (await this.repositories.chooseAndOpen()) {
      await this.router.navigateByUrl('/changes');
    }
  }
}
