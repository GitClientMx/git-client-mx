import { Dialog } from '@angular/cdk/dialog';
import { CdkMenuItem } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, computed, inject, input } from '@angular/core';

import { ChangesStore } from '../../core/state/changes-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { TerminalStore } from '../../core/state/terminal-store';
import { ToastStore } from '../../core/state/toast-store';
import { Backend } from '../../core/wails/backend';
import { baseName, splitPath } from '../../shared/paths';
import { confirm } from '../../shared/ui/confirm-dialog';
import { Icon } from '../../shared/ui/icon';
import { prompt } from '../../shared/ui/prompt-dialog';

/** Waar het menu over gaat: een regel van de lijst of de boom. `path` is leeg bij de root van de repository. */
export interface MenuTarget {
  path: string;
  kind: string;
}

/**
 * De items van het menu van een regel in Browse: iets met de plek op schijf, dus in de werkmap, niet in de commit. Zet hem in
 * een `cdkMenu`. Een nieuw bestand en verwijderen kan alleen op de nieuwste commit (`latest`); `beforeDelete` laat de pagina
 * eerst weggaan uit wat verdwijnt, zodat het opslaan van wat getypt is het bestand niet terugschrijft.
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
    <button
      type="button"
      class="menu__item"
      cdkMenuItem
      [disabled]="!canCreate()"
      [attr.title]="canCreate() ? null : createHint()"
      (cdkMenuItemTriggered)="createFile()"
    >
      <app-icon name="file" [size]="14" />
      <span>New file…</span>
      <span class="menu__hint">An empty file in this folder; Changes shows it as new</span>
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

  /** Alleen op de nieuwste commit, want alleen die staat op schijf; ook in de root mag een bestand bij komen. */
  protected readonly canCreate = computed(() => this.latest());

  /** Waarom New file niet kan, voor de title van de uitgeschakelde regel. */
  protected readonly createHint = computed(() => 'Only the latest commit is on disk: go back to the latest to create a file');

  /** De map waarin een nieuw bestand komt: de regel zelf als dat een map is, anders de map van het bestand. */
  private readonly createDir = computed(() => {
    const target = this.target();

    return target.path === '' || target.kind === 'directory' || target.kind === 'submodule' ? target.path : splitPath(target.path).dir;
  });

  /** Vraagt een naam en maakt een leeg bestand in de map van de regel; de backend houdt het pad binnen het project. */
  protected async createFile(): Promise<void> {

    if (!this.canCreate()) {
      return;
    }

    const dir = this.createDir();
    const answered = await prompt(this.dialog, {
      title: 'New file',
      label: dir === '' ? 'Name of the new file, in the repository root' : `Name of the new file, in ${dir}`,
      confirm: 'Create',
      hint: 'The file stays inside the project. Changes shows it as a new file.',
    });

    if (answered === null) {
      return;
    }

    if (await this.attempt(() => this.backend.createFile(this.root(), dir, answered.value))) {
      this.toasts.success(`Created ${answered.value}. It shows as a new file in Changes.`);
      void this.changes.refresh();
    }
  }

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
