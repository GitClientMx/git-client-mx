import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, StarterTemplates } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { openDialog } from '../../shared/ui/open-dialog';
import { defaultLocation, folderNameError, joinPath, rememberLocation } from './new-repository';
import { ChangedText, InputText } from '../../shared/ui/field-events';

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
  imports: [InputText, ChangedText],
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
            (appInput)="parent.set($event)"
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
          [attr.aria-describedby]="nameError() !== null ? 'new-repository-name-error' : null"
          [attr.aria-invalid]="nameError() !== null"
          (appInput)="name.set($event)"
        />
      </label>
      @if (nameError(); as error) {
        <p id="new-repository-name-error" class="dialog__hint dialog__error">{{ error }}</p>
      }

      <label class="field">
        First branch
        <input
          class="field__input"
          autocomplete="off"
          spellcheck="false"
          [value]="branch()"
          [disabled]="creating()"
          [attr.aria-describedby]="branchError() !== null ? 'new-repository-branch-error' : null"
          [attr.aria-invalid]="branchError() !== null"
          (appInput)="customBranch.set($event)"
        />
      </label>
      @if (branchError(); as error) {
        <p id="new-repository-branch-error" class="dialog__hint dialog__error">{{ error }}</p>
      }

      <label class="field">
        .gitignore
        <select class="field__input" [disabled]="creating()" (appChange)="gitignore.set($event)">
          <option value="" [selected]="gitignore() === ''">None</option>
          @for (template of templates().gitignores; track template.id) {
            <option [value]="template.id" [selected]="gitignore() === template.id">{{ template.name }}</option>
          }
        </select>
      </label>

      <label class="field">
        License
        <select class="field__input" [disabled]="creating()" (appChange)="license.set($event)">
          <option value="" [selected]="license() === ''">None</option>
          @for (template of templates().licenses; track template.id) {
            <option [value]="template.id" [selected]="license() === template.id">{{ template.name }}</option>
          }
        </select>
      </label>

      @if (needsHolder()) {
        <div class="new-repository__holder">
          <label class="field new-repository__holder-name">
            Copyright holder
            <input
              class="field__input"
              autocomplete="off"
              spellcheck="false"
              [value]="holder()"
              [disabled]="creating()"
              [attr.aria-describedby]="holderError() !== null ? 'new-repository-holder-error' : null"
              [attr.aria-invalid]="holderError() !== null"
              (appInput)="customHolder.set($event)"
            />
          </label>
          <label class="field new-repository__year">
            Year
            <input class="field__input" inputmode="numeric" autocomplete="off" [value]="year()" [disabled]="creating()" (appInput)="year.set($event)" />
          </label>
        </div>
        @if (holderError(); as error) {
          <p id="new-repository-holder-error" class="dialog__hint dialog__error">{{ error }}</p>
        }
      }

      @if (gitignore() !== '' || license() !== '') {
        <p class="dialog__hint">
          The files are made next to git init and not committed; a file that is already in the folder stays as it is. The licenses are the
          official texts (Apache 2.0, GPL 3.0 and MPL 2.0 as published, MIT with your name). The .gitignore templates were written for this
          app, from the usual patterns of each ecosystem, and are free to use under the license of the app.
        </p>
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
    @use '../../../styles/text';

    .new-repository {
      &__location {
        display: flex;
        gap: var(--space-2);
      }

      &__holder {
        display: flex;
        gap: var(--space-2);
      }

      &__holder-name {
        flex: 1;
        min-width: 0;
      }

      &__year {
        width: 96px;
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
        @extend %detail-output;
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class NewRepositoryDialog {

  private readonly backend = inject(Backend);
  protected readonly ref = inject<DialogRef<string | null>>(DialogRef);

  protected readonly parent = signal(inject<NewRepositoryContext>(DIALOG_DATA).location);
  protected readonly name = signal('');
  /** De branch uit de config, zodra die gelezen is. */
  private readonly defaultBranch = signal('main');
  /** De branch die de gebruiker zelf typte; zolang die er niet is, staat de standaard er. */
  protected readonly customBranch = signal<string | null>(null);
  protected readonly branch = computed(() => this.customBranch() ?? this.defaultBranch());

  /** De sjablonen van de app; leeg tot ze gelezen zijn. */
  protected readonly templates = signal<StarterTemplates>({ gitignores: [], licenses: [], holder: '' });
  protected readonly gitignore = signal('');
  protected readonly license = signal('');
  /** De naam die de gebruiker typte; zolang die er niet is, staat de naam uit git er. */
  protected readonly customHolder = signal<string | null>(null);
  protected readonly holder = computed(() => this.customHolder() ?? this.templates().holder);
  protected readonly year = signal(String(new Date().getFullYear()));
  /** Alleen de MIT-licentie heeft een naam en een jaar nodig; de andere zijn de officiële tekst. */
  protected readonly needsHolder = computed(() => this.license() === 'MIT');
  protected readonly holderError = computed(() => {
    if (!this.needsHolder()) {
      return null;
    }

    if (this.holder().trim() === '') {
      return 'Fill in the name of the copyright holder.';
    }

    return /^\d{4}$/.test(this.year().trim()) ? null : 'Use a year of four digits.';
  });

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
  protected readonly canSubmit = computed(() => this.target() !== null && this.branch().trim() !== '' && this.branchError() === null && this.holderError() === null && !this.creating());
  protected readonly problem = computed(() => {
    const error = this.error();

    return error === null ? null : describeError(error);
  });

  constructor() {

    void this.loadDefaultBranch();
    void this.loadTemplates();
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
      const path = await this.backend.initRepository(parent, this.name().trim(), this.branch().trim(), {
        gitignore: this.gitignore(),
        license: this.license(),
        holder: this.needsHolder() ? this.holder().trim() : '',
        year: this.needsHolder() ? Number(this.year().trim()) : 0,
      });

      rememberLocation(parent);
      this.ref.close(path);
    } catch (error) {
      this.error.set(toAppError(error));
    } finally {
      this.creating.set(false);
    }
  }

  private async loadTemplates(): Promise<void> {

    try {
      this.templates.set(await this.backend.starterTemplates());
    } catch {
      // Zonder sjablonen blijven de lijsten op "None": de repository maken kan nog.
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
 *          komt dan in een toast).
 */
export async function createAndOpen(dialog: Dialog, repositories: RepositoryStore): Promise<boolean> {

  const path = await openDialog<string | null, NewRepositoryContext>(dialog, NewRepositoryDialog, {
    data: { location: defaultLocation(repositories.recent()) },
    ariaLabelledBy: 'new-repository-title',
  });

  return typeof path === 'string' && repositories.open(path);
}
