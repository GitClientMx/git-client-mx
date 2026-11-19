import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { inputValue } from '../../shared/format';
import { openDialog } from '../../shared/ui/open-dialog';
import { defaultLocation, folderNameError, joinPath, rememberLocation } from './new-repository';

/** Wat de dialoog nodig heeft: de map die vooraf ingevuld staat. */
export interface NewRepositoryContext {
  location: string;
}

/**
 * Een nieuwe repository: een map (bestaand of nieuw) en de eerste branch, standaard
 * `init.defaultBranch` uit de config of `main`. De app doet dan `git init`; bestanden die al in de
 * map staan, blijven staan. Klaar: de dialoog sluit met het pad.
 */
@Component({
  selector: 'app-new-repository-dialog',
  template: `
    <form class="dialog new-repository" (submit)="submit($event)">
      <h2 id="new-repository-title" class="dialog__title">New repository</h2>

      <div class="field">
        <label for="new-repository-location">Location</label>
        <div class="new-repository__location">
          <input
            id="new-repository-location"
            class="field__input new-repository__path"
            autocomplete="off"
            spellcheck="false"
            placeholder="The folder the repository goes in"
            [value]="parent()"
            [disabled]="creating()"
            (input)="parent.set(value($event))"
          />
          <button type="button" class="button" [disabled]="creating()" (click)="choose()">Choose…</button>
        </div>
      </div>

      <label class="field">
        Name
        <input
          class="field__input"
          autocomplete="off"
          spellcheck="false"
          cdkFocusInitial
          [value]="name()"
          [disabled]="creating()"
          [attr.aria-invalid]="nameError() !== null"
          (input)="name.set(value($event))"
        />
      </label>
      @if (nameError(); as error) {
        <p class="dialog__hint dialog__error">{{ error }}</p>
      }

      <label class="field">
        First branch
        <input
          class="field__input"
          autocomplete="off"
          spellcheck="false"
          [value]="branch()"
          [disabled]="creating()"
          [attr.aria-invalid]="branchError() !== null"
          (input)="customBranch.set(value($event))"
        />
      </label>
      @if (branchError(); as error) {
        <p class="dialog__hint dialog__error">{{ error }}</p>
      }

      @if (target(); as path) {
        <p class="dialog__hint">
          Runs git init in <span class="mono selectable">{{ path }}</span>, and creates that folder if it does not exist yet. Files already in it stay
          where they are; nothing is committed.
        </p>
      }

      @if (problem(); as text) {
        <div class="new-repository__problem" role="alert">
          <p class="dialog__error">{{ text }}</p>
          @if (error()?.detail; as detail) {
            <p class="new-repository__detail mono selectable">{{ detail }}</p>
          }
        </div>
      }

      <div class="dialog__actions">
        <button type="button" class="button" [disabled]="creating()" (click)="ref.close(null)">Cancel</button>
        <button type="submit" class="button button--primary" [disabled]="!canSubmit()">{{ creating() ? 'Creating…' : 'Create' }}</button>
      </div>
    </form>
  `,
  styles: `
    .new-repository {
      &__location {
        display: flex;
        gap: var(--space-2);
      }

      &__path {
        flex: 1;
        min-width: 0;
      }

      &__problem {
        display: flex;
        flex-direction: column;
        gap: var(--space-2);
      }

      &__detail {
        max-height: 120px;
        overflow: auto;
        color: var(--color-text-muted);
        font-size: var(--font-size-sm);
        white-space: pre-wrap;
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class NewRepositoryDialog {

  private readonly backend = inject(Backend);
  protected readonly ref = inject<DialogRef<string | null>>(DialogRef);
  protected readonly value = inputValue;

  protected readonly parent = signal(inject<NewRepositoryContext>(DIALOG_DATA).location);
  protected readonly name = signal('');
  /** De branch uit de config, zodra die gelezen is. */
  private readonly defaultBranch = signal('main');
  /** De branch die de gebruiker zelf typte; zolang die er niet is, staat de standaard er. */
  protected readonly customBranch = signal<string | null>(null);
  protected readonly branch = computed(() => this.customBranch() ?? this.defaultBranch());

  protected readonly creating = signal(false);
  protected readonly error = signal<AppError | null>(null);

  protected readonly nameError = computed(() => folderNameError(this.name().trim()));
  /** Alleen wat meteen te zien is; de rest van de regels van git controleert de backend. */
  protected readonly branchError = computed(() => (/\s/.test(this.branch().trim()) ? 'A branch name cannot contain spaces.' : null));
  protected readonly target = computed(() => {
    const parent = this.parent().trim();
    const name = this.name().trim();

    return parent === '' || name === '' || this.nameError() !== null ? null : joinPath(parent, name);
  });
  protected readonly canSubmit = computed(() => this.target() !== null && this.branch().trim() !== '' && this.branchError() === null && !this.creating());
  protected readonly problem = computed(() => {
    const error = this.error();

    return error === null ? null : describeError(error);
  });

  constructor() {

    void this.loadDefaultBranch();
  }

  protected async choose(): Promise<void> {

    try {
      const path = await this.backend.chooseDirectory('Choose the folder the repository goes in');

      if (path !== null) {
        this.parent.set(path);
      }
    } catch (error) {
      this.error.set(toAppError(error));
    }
  }

  protected async submit(event: Event): Promise<void> {

    event.preventDefault();

    if (!this.canSubmit()) {
      return;
    }

    const parent = this.parent().trim();

    this.creating.set(true);
    this.error.set(null);

    try {
      const path = await this.backend.initRepository(parent, this.name().trim(), this.branch().trim());

      rememberLocation(parent);
      this.ref.close(path);
    } catch (error) {
      this.error.set(toAppError(error));
    } finally {
      this.creating.set(false);
    }
  }

  private async loadDefaultBranch(): Promise<void> {

    try {
      this.defaultBranch.set(await this.backend.defaultBranch());
    } catch {
      // Dan blijft main staan; git init krijgt die mee.
    }
  }
}

/**
 * Laat de gebruiker een nieuwe repository maken en opent hem daarna als tab; hij staat dan ook in
 * de recente lijst.
 *
 * @returns of er een repository geopend is; `false` bij annuleren of als openen mislukte (de reden
 *          staat dan in `RepositoryStore.error`).
 */
export async function createAndOpen(dialog: Dialog, repositories: RepositoryStore): Promise<boolean> {

  const path = await openDialog<string | null, NewRepositoryContext>(dialog, NewRepositoryDialog, {
    data: { location: defaultLocation(repositories.recent()) },
    ariaLabelledBy: 'new-repository-title',
  });

  return typeof path === 'string' && repositories.open(path);
}
