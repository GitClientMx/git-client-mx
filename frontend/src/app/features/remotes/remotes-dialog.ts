import { Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, Remote } from '../../core/wails/backend';
import { describeErrorDetailed } from '../../core/wails/error-messages';
import { inputValue } from '../../shared/format';
import { confirm } from '../../shared/ui/confirm-dialog';
import { Icon } from '../../shared/ui/icon';
import { openDialog } from '../../shared/ui/open-dialog';
import { prompt } from '../../shared/ui/prompt-dialog';
import { publishRepository } from '../publish/publish-dialog';

/**
 * De remotes van de repository: het adres wijzigen, hernoemen, verwijderen en toevoegen. Bij een fork staan naast `origin`
 * ook `upstream` en soms nog een. Elke wijziging gaat meteen door; wat de backend weigert (een naam die niet kan, een adres
 * met een wachtwoord) staat in de dialoog, met de invoer nog zoals die was.
 */
@Component({
  selector: 'app-remotes-dialog',
  imports: [Icon],
  template: `
    <div class="dialog dialog--wide remotes">
      <h2 id="remotes-title" class="dialog__title">Remotes</h2>
      <p id="remotes-message" class="dialog__message">
        A remote is a copy of the repository on a server. A fork usually has two: <code>origin</code> (your copy) and
        <code>upstream</code> (the project you forked from).
      </p>

      @if (!loaded()) {
        <p class="dialog__hint">Loading…</p>
      } @else if (remotes().length === 0) {
        <p class="dialog__hint">This repository has no remotes yet.</p>
        <div>
          <button type="button" class="button button--small" [disabled]="busy() || !canPublish()" (click)="publish()">Publish to…</button>
          <span class="dialog__hint">Creates the repository on a forge, sets origin and pushes the current branch.</span>
        </div>
      }

      @for (remote of remotes(); track remote.name) {
        <div class="remotes__row">
          <code class="remotes__name">{{ remote.name }}</code>
          <input
            class="field__input"
            autocomplete="off"
            spellcheck="false"
            [attr.aria-label]="'Address of ' + remote.name"
            [value]="draftOf(remote)"
            (input)="draft(remote, $event)"
          />
          <button type="button" class="button button--small" [disabled]="busy() || !changed(remote)" (click)="saveAddress(remote)">Save address</button>
          <button type="button" class="button button--small" [disabled]="busy()" [attr.aria-label]="'Rename ' + remote.name" (click)="rename(remote)">Rename…</button>
          <button type="button" class="button button--small" [disabled]="busy()" [attr.aria-label]="'Remove ' + remote.name" (click)="remove(remote)">
            <app-icon name="trash" [size]="14" />
          </button>
          @if (remote.pushUrl !== '') {
            <span class="remotes__push">Pushes to {{ remote.pushUrl }}</span>
          }
        </div>
      }

      <form class="remotes__add" (submit)="add($event)">
        <input
          class="field__input remotes__newname"
          autocomplete="off"
          spellcheck="false"
          aria-label="Name of the new remote"
          [placeholder]="suggestedName()"
          [value]="newName()"
          (input)="newName.set(value($event))"
        />
        <input
          class="field__input"
          autocomplete="off"
          spellcheck="false"
          aria-label="Address of the new remote"
          placeholder="https://codeberg.org/owner/repository.git"
          [value]="newAddress()"
          (input)="newAddress.set(value($event))"
        />
        <button type="submit" class="button button--small" [disabled]="busy() || newAddress().trim() === ''">
          <app-icon name="plus" [size]="14" />
          Add remote
        </button>
      </form>

      <p class="dialog__hint">
        Adding does not fetch anything: use Fetch afterwards to get its branches. Put no password or token in an address; add a login
        with Manage logins instead. Removing a remote deletes its remote branches here, and nothing on the server.
      </p>
      @if (error(); as error) {
        <p class="dialog__error" role="alert">{{ error }}</p>
      }
      <div class="dialog__actions">
        <button type="button" class="button button--primary" (click)="ref.close()">Close</button>
      </div>
    </div>
  `,
  styles: `
    .remotes__row {
      display: grid;
      grid-template-columns: 7rem 1fr auto auto auto;
      align-items: center;
      gap: var(--space-2);
    }

    .remotes__name {
      overflow: hidden;
      text-overflow: ellipsis;
    }

    .remotes__push {
      grid-column: 2 / -1;
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    .remotes__add {
      display: grid;
      grid-template-columns: 7rem 1fr auto;
      align-items: center;
      gap: var(--space-2);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RemotesDialog {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly dialog = inject(Dialog);

  protected readonly ref = inject<DialogRef<void>>(DialogRef);
  protected readonly value = inputValue;

  protected readonly remotes = signal<Remote[]>([]);
  protected readonly loaded = signal(false);
  protected readonly busy = signal(false);
  protected readonly error = signal<string | null>(null);
  protected readonly newName = signal('');
  protected readonly newAddress = signal('');
  /** Het adres zoals de gebruiker het typte, per remote; ontbreekt als hij het niet veranderde. */
  private readonly drafts = signal<Record<string, string>>({});

  /** De naam die erin komt als de gebruiker niets typt: `origin`, en daarna `upstream`. */
  protected readonly suggestedName = computed(() => (this.remotes().some((remote) => remote.name === 'origin') ? 'upstream' : 'origin'));

  constructor() {

    void this.run(() => this.backend.remotes(this.root()));
  }

  protected draftOf(remote: Remote): string {

    return this.drafts()[remote.name] ?? remote.url;
  }

  protected draft(remote: Remote, event: Event): void {

    const address = inputValue(event);

    this.drafts.update((drafts) => ({ ...drafts, [remote.name]: address }));
  }

  protected changed(remote: Remote): boolean {

    const typed = this.drafts()[remote.name];

    return typed !== undefined && typed.trim() !== remote.url;
  }

  protected async saveAddress(remote: Remote): Promise<void> {

    await this.run(() => this.backend.setRemoteUrl(this.root(), remote.name, this.draftOf(remote).trim()));
  }

  protected async rename(remote: Remote): Promise<void> {

    const answer = await prompt(this.dialog, {
      title: `Rename ${remote.name}`,
      label: 'New name',
      value: remote.name,
      confirm: 'Rename',
      hint: 'Its remote branches and the upstreams of your branches follow the new name.',
    });

    if (answer !== null && answer.value.trim() !== remote.name) {
      await this.run(() => this.backend.renameRemote(this.root(), remote.name, answer.value.trim()));
    }
  }

  protected async remove(remote: Remote): Promise<void> {

    const ok = await confirm(this.dialog, {
      title: `Remove ${remote.name}?`,
      message:
        `${remote.name} is removed from this repository, with its remote branches and the upstream of every branch that follows it. ` +
        'Nothing on the server changes, and adding it again and fetching brings the branches back.',
      confirm: 'Remove',
      danger: true,
    });

    if (ok) {
      await this.run(() => this.backend.removeRemote(this.root(), remote.name));
    }
  }

  /** Publish to… kan alleen op een branch met een commit; de backend controleert het ook. */
  protected canPublish(): boolean {

    const head = this.repositories.repository()?.head;

    return head !== undefined && !head.detached && !head.unborn;
  }

  protected async publish(): Promise<void> {

    const repository = this.repositories.repository();

    if (repository === null) {
      return;
    }

    const result = await publishRepository(this.dialog, { root: repository.root, name: repository.name, branch: repository.head.branch });

    if (result !== null) {
      await this.run(() => this.backend.remotes(repository.root));
    }
  }

  protected async add(event: Event): Promise<void> {

    event.preventDefault();

    const name = this.newName().trim() || this.suggestedName();

    if (await this.run(() => this.backend.addRemote(this.root(), name, this.newAddress().trim()))) {
      this.newName.set('');
      this.newAddress.set('');
    }
  }

  private root(): string {

    return this.repositories.repository()?.root ?? '';
  }

  /** Voert een wijziging uit en toont de lijst daarna; `false` als de backend het weigerde (de reden staat in `error`). */
  private async run(action: () => Promise<Remote[]>): Promise<boolean> {

    this.busy.set(true);
    this.error.set(null);

    try {
      this.remotes.set(await action());
      this.drafts.set({});
      this.loaded.set(true);

      return true;
    } catch (error) {
      this.error.set(errorText(toAppError(error)));
      this.loaded.set(true);

      return false;
    } finally {
      this.busy.set(false);
    }
  }
}

/** Een geweigerde invoer zegt zelf wat er mis is, zoals: use letters, digits, - and _ (at most 64). */
function errorText(error: AppError): string {

  return error.code === 'invalid_argument' && error.detail ? `Not done: ${error.detail}.` : describeErrorDetailed(error);
}

/** Opent de dialoog met de remotes van de repository in de tab. */
export async function editRemotes(dialog: Dialog): Promise<void> {

  await openDialog<void>(dialog, RemotesDialog, { ariaLabelledBy: 'remotes-title', ariaDescribedBy: 'remotes-message' });
}
