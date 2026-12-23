import { Dialog } from '@angular/cdk/dialog';
import { CdkMenuItem } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, computed, inject, input } from '@angular/core';

import { ChangesStore } from '../../core/state/changes-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { TerminalStore } from '../../core/state/terminal-store';
import { ToastStore } from '../../core/state/toast-store';
import { Backend } from '../../core/wails/backend';
import { baseName } from '../../shared/paths';
import { confirm } from '../../shared/ui/confirm-dialog';
import { Icon } from '../../shared/ui/icon';

/** Waar het menu over gaat: een regel van de lijst of de boom. `path` is leeg bij de root van de repository. */
export interface MenuTarget {
  path: string;
  kind: string;
}

/**
 * De items van het menu van een regel in Browse: iets met de plek op schijf, dus in de werkmap, niet in de commit. Zet hem in
 * een `cdkMenu`. Verwijderen kan alleen op de nieuwste commit (`latest`); `beforeDelete` laat de pagina eerst weggaan uit wat
 * verdwijnt, zodat het opslaan van wat getypt is het bestand niet terugschrijft.
 */
@Component({
  selector: 'app-browse-item-menu',
  imports: [CdkMenuItem, Icon],
  template: `
    <button type="button" class="menu__item" cdkMenuItem (cdkMenuItemTriggered)="openTerminal()">
      <app-icon name="terminal" [size]="14" />
      <span>Open terminal here</span>
      <span class="menu__hint">In the terminal panel of the app</span>
    </button>
    <button type="button" class="menu__item" cdkMenuItem (cdkMenuItemTriggered)="openTerminalWindow()">
      <app-icon name="terminal" [size]="14" />
      <span>Open terminal window here</span>
      <span class="menu__hint">A real terminal window</span>
    </button>
    <button type="button" class="menu__item" cdkMenuItem (cdkMenuItemTriggered)="showInExplorer()">
      <app-icon name="folder" [size]="14" />
      <span>Show in Explorer</span>
    </button>
    <div class="menu__separator" role="separator"></div>
    <button
      type="button"
      class="menu__item menu__item--danger"
      cdkMenuItem
      [disabled]="!canDelete()"
      [attr.title]="canDelete() ? null : deleteHint()"
      (cdkMenuItemTriggered)="delete()"
    >
      <app-icon name="trash" [size]="14" />
      <span>Delete…</span>
      <span class="menu__hint">Moves it to the trash; Changes shows it as deleted</span>
    </button>
  `,
  styles: ':host { display: contents; }',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class BrowseItemMenu {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly dialog = inject(Dialog);
  private readonly changes = inject(ChangesStore);
  private readonly toasts = inject(ToastStore);
  private readonly terminals = inject(TerminalStore);

  private readonly root = computed(() => this.repositories.root() ?? '');

  readonly target = input.required<MenuTarget>();
  /** Of de commit in beeld de nieuwste is: alleen die staat op schijf. */
  readonly latest = input(false);
  readonly beforeDelete = input<(target: MenuTarget) => Promise<void>>(() => Promise.resolve());

  /** Alleen op de nieuwste commit, want alleen die staat op schijf; de root niet. */
  protected readonly canDelete = computed(() => this.latest() && this.target().path !== '');

  /** Waarom Delete niet kan, voor de title van de uitgeschakelde regel. */
  protected readonly deleteHint = computed(() =>
    this.target().path === '' ? 'The repository itself cannot be deleted here' : 'Only the latest commit is on disk: go back to the latest to delete',
  );

  /** Opent een gewone shell in de map van de regel, in het terminalpaneel van de app. */
  protected openTerminal(): void {

    void this.terminals.openShellAt(this.root(), this.target().path);
  }

  /** Opent een terminalvenster buiten de app in de map van de regel. */
  protected async openTerminalWindow(): Promise<void> {

    await this.attempt(() => this.backend.openTerminalWindow(this.root(), this.target().path));
  }

  protected async showInExplorer(): Promise<void> {

    await this.attempt(() => this.backend.showInExplorer(this.root(), this.target().path));
  }

  /** Zet de regel in de prullenbak, na een vraag. Git ziet het daarna als verwijderd bij Changes. */
  protected async delete(): Promise<void> {

    const target = this.target();

    if (!this.canDelete()) {
      return;
    }

    const name = baseName(target.path);
    const folder = target.kind === 'directory' || target.kind === 'submodule';
    const agreed = await confirm(this.dialog, {
      title: folder ? 'Delete folder' : 'Delete file',
      message: `Move ${name} to the trash?${folder ? ' Everything in it goes too.' : ''}
Git shows it as deleted under Changes, where you decide what to do with it.`,
      confirm: 'Delete',
      danger: true,
    });

    if (!agreed) {
      return;
    }

    const root = this.root();

    await this.beforeDelete()(target);

    if (await this.attempt(() => this.backend.deleteWorkingPath(root, target.path))) {
      this.toasts.success(`Moved ${name} to the trash. It shows as deleted in Changes.`);
      void this.changes.refresh();
    }
  }

  /** Voert een handeling uit; bij een fout komt er een melding en is het antwoord `false`. */
  private async attempt(action: () => Promise<void>): Promise<boolean> {

    try {
      await action();

      return true;
    } catch (error) {
      this.toasts.failure(error);

      return false;
    }
  }
}
