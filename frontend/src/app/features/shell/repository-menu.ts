import { Dialog } from '@angular/cdk/dialog';
import { CdkConnectedOverlay, CdkOverlayOrigin, ConnectedPosition } from '@angular/cdk/overlay';
import { ChangeDetectionStrategy, Component, ElementRef, computed, effect, inject, signal, untracked, viewChild } from '@angular/core';
import { Router } from '@angular/router';

import { ChangesStore } from '../../core/state/changes-store';
import { OperationStore } from '../../core/state/operation-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { SyncStore } from '../../core/state/sync-store';
import { SystemStore } from '../../core/state/system-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { RecentRepository } from '../../core/wails/backend';
import { START_VIEW } from '../../core/start-view';
import { plural } from '../../shared/format';
import { headLabel } from '../../shared/head-label';
import { Icon } from '../../shared/ui/icon';
import { cloneAndOpen } from '../start/clone-dialog';
import { createAndOpen } from '../start/new-repository-dialog';
import { cloneSource, letterOf, looksLikeAddress, menuRecent, toneOf } from './repository-choices';
import { TopBarMenus } from './top-bar-menus';

export { menuRecent } from './repository-choices';

const POSITIONS: ConnectedPosition[] = [
  { originX: 'start', originY: 'bottom', overlayX: 'start', overlayY: 'top', offsetY: 4 },
  { originX: 'start', originY: 'top', overlayX: 'start', overlayY: 'bottom', offsetY: -4 },
];

/** Een regel in het paneel: een recente repository, of het getypte adres klonen. */
type Choice = { kind: 'recent'; repository: RecentRepository } | { kind: 'clone'; url: string; name: string; from: string };

/**
 * De repository-knop links in de top bar (canvas D22): welke repository open is, en een paneel om een andere te openen.
 *
 * Bovenaan staat de open repository als kaart: de map, de branch, hoeveel er gewijzigd is en hoeveel worktrees er zijn,
 * met een knop om hem te sluiten. Daaronder de recente repositories met hun map, de laatst geopende eerst; het zoekveld filtert
 * ze, en een geplakt adres wordt een regel om te klonen. Onderaan de drie manieren om er een te openen: een map, een
 * kloon, of een nieuwe. Ctrl+O opent het paneel (zie TopBarMenus).
 */
@Component({
  selector: 'app-repository-menu',
  imports: [CdkConnectedOverlay, CdkOverlayOrigin, Icon],
  templateUrl: './repository-menu.html',
  styleUrls: ['./menu.scss', './panel.scss', './repository-menu.scss'],
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RepositoryMenu {

  protected readonly repositories = inject(RepositoryStore);
  protected readonly system = inject(SystemStore);
  private readonly changes = inject(ChangesStore);
  private readonly worktrees = inject(WorktreeStore);
  private readonly sync = inject(SyncStore);
  private readonly operations = inject(OperationStore);
  private readonly router = inject(Router);
  private readonly dialog = inject(Dialog);

  private readonly input = viewChild<ElementRef<HTMLInputElement>>('search');

  protected readonly positions = POSITIONS;
  protected readonly open = signal(false);
  protected readonly filter = signal('');
  protected readonly active = signal(0);

  /** Alles sluiten wacht tot een synchronisatie of bewerking in de actieve repository klaar is. */
  protected readonly locked = computed(() => this.sync.busy() || this.operations.busy());
  protected readonly disabled = computed(() => !this.system.gitUsable() || this.repositories.opening());

  /** De recente repositories zonder de open repository, gefilterd op wat er getypt is. */
  protected readonly recent = computed(() => menuRecent(this.repositories.recent(), this.repositories.repository()?.root, this.address() === null ? this.filter() : ''));
  /** Het getypte, als het een adres is om te klonen. */
  protected readonly address = computed(() => (looksLikeAddress(this.filter()) ? this.filter().trim() : null));
  protected readonly choices = computed<Choice[]>(() => {
    const address = this.address();
    const clone: Choice[] = address === null ? [] : [{ kind: 'clone', url: address, ...cloneSource(address) }];

    return [...clone, ...this.recent().map((repository): Choice => ({ kind: 'recent', repository }))];
  });
  protected readonly chosen = computed(() => this.choices()[this.active()] ?? null);

  /** De kaart bovenaan: de open repository en hoe hij erbij staat. */
  protected readonly card = computed(() => {
    const repo = this.repositories.repository();

    if (repo === null) {
      return null;
    }

    const changed = this.changes.status()?.files.length ?? 0;
    const others = this.worktrees.worktrees().filter((worktree) => !worktree.current).length;
    const parts = [headLabel(repo.head), changed === 0 ? 'nothing changed' : plural(changed, 'changed file'), others > 0 ? plural(others, 'worktree') : ''];

    return { name: repo.name, root: repo.root, sub: parts.filter((part) => part !== '').join(' · '), letter: letterOf(repo.name), tone: toneOf(repo.name) };
  });

  constructor() {

    const menus = inject(TopBarMenus);
    let seen = untracked(menus.repository);

    // Ctrl+O of de palette: het paneel gaat open.
    effect(() => {
      const count = menus.repository();

      if (count !== seen) {
        seen = count;
        untracked(() => {
          if (!this.open() && !this.disabled()) {
            this.toggle();
          }
        });
      }
    });
  }

  protected toggle(): void {

    if (this.open()) {
      this.close();

      return;
    }

    this.filter.set('');
    this.active.set(0);
    void this.repositories.loadRecent();
    this.open.set(true);
  }

  protected close(): void {

    this.open.set(false);
  }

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

        const choice = this.chosen();

        if (choice !== null) {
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

  private moveTo(index: number): void {

    this.active.set(index);
    document.getElementById(this.optionId(index))?.scrollIntoView?.({ block: 'nearest' });
  }

  protected async choose(choice: Choice): Promise<void> {

    this.close();

    if (choice.kind === 'clone') {
      await this.openNew((dialog, repositories) => cloneAndOpen(dialog, repositories, choice.url));

      return;
    }

    await this.router.navigateByUrl((await this.repositories.open(choice.repository.path)) ? START_VIEW : '/');
  }

  protected async chooseFolder(): Promise<void> {

    this.close();

    if (await this.repositories.chooseAndOpen()) {
      await this.router.navigateByUrl(START_VIEW);
    } else if (this.repositories.error() !== null) {
      // Het startscherm toont de fout.
      await this.router.navigateByUrl('/');
    }
  }

  protected clone(): Promise<void> {

    return this.openNew((dialog, repositories) => cloneAndOpen(dialog, repositories));
  }

  protected create(): Promise<void> {

    return this.openNew(createAndOpen);
  }

  /** Kloont of maakt een repository met `create`, en gaat daarna naar de werkbak in zijn tab. */
  private async openNew(create: (dialog: Dialog, repositories: RepositoryStore) => Promise<boolean>): Promise<void> {

    this.close();

    if (await create(this.dialog, this.repositories)) {
      await this.router.navigateByUrl(START_VIEW);
    }
  }

  /** Sluit de actieve tab; is er geen andere, dan naar het startscherm. */
  protected async closeRepository(): Promise<void> {

    this.close();
    await this.repositories.close();

    if (!this.repositories.isOpen()) {
      await this.router.navigateByUrl('/');
    }
  }

  /** Sluit alle tabs in één keer en gaat naar het startscherm. */
  protected async closeAll(): Promise<void> {

    this.close();
    await this.repositories.closeAll();
    await this.router.navigateByUrl('/');
  }

  /** Of een recente repository al in een tab open staat. */
  protected inTab(path: string): boolean {

    return this.repositories.tabs().some((tab) => tab.root === path);
  }

  protected readonly letterOf = letterOf;
  protected readonly toneOf = toneOf;

  protected optionId(index: number): string {

    return `repository-option-${index}`;
  }
}
