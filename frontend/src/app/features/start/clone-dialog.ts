import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, signal } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, Operation, SyncOperation, SyncProgress } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { inputValue } from '../../shared/format';
import { openDialog } from '../../shared/ui/open-dialog';
import { cloneUrlError, defaultLocation, folderNameError, joinPath, rememberLocation, repositoryNameFromUrl } from './new-repository';

/** Wat de dialoog nodig heeft: de map die vooraf ingevuld staat. */
export interface CloneContext {
  location: string;
}

/**
 * Een repository klonen: een adres van elke forge (HTTPS, `ssh://`, `git@host:pad` of een lokaal pad),
 * de map waarin hij komt, de naam van de nieuwe map (standaard afgeleid uit het adres zoals git dat
 * doet) en of de submodules meekomen. Tijdens de clone toont de dialoog de voortgang van git en kan
 * hij afgebroken worden; de app ruimt dan op wat hij maakte. Aanmelden gaat via de credential
 * helper of de askpass-dialoog, zoals bij fetch. Klaar: de dialoog sluit met het pad van de nieuwe
 * werkmap.
 */
@Component({
  selector: 'app-clone-dialog',
  template: `
    <form class="dialog dialog--wide clone" (submit)="submit($event)">
      <h2 id="clone-title" class="dialog__title">Clone repository</h2>

      <label class="field">
        Address
        <input
          class="field__input mono"
          autocomplete="off"
          spellcheck="false"
          cdkFocusInitial
          placeholder="https://host/owner/repository.git or git@host:owner/repository.git"
          [value]="url()"
          [disabled]="running()"
          [attr.aria-invalid]="urlError() !== null"
          (input)="url.set(value($event))"
        />
      </label>
      @if (urlError(); as error) {
        <p class="dialog__hint dialog__error">{{ error }}</p>
      }

      <div class="field">
        <label for="clone-location">Location</label>
        <div class="clone__location">
          <input
            id="clone-location"
            class="field__input clone__path"
            autocomplete="off"
            spellcheck="false"
            placeholder="The folder the repository goes in"
            [value]="parent()"
            [disabled]="running()"
            (input)="parent.set(value($event))"
          />
          <button type="button" class="button" [disabled]="running()" (click)="choose()">Choose…</button>
        </div>
      </div>

      <label class="field">
        Folder name
        <input
          class="field__input"
          autocomplete="off"
          spellcheck="false"
          [value]="name()"
          [disabled]="running()"
          [attr.aria-invalid]="nameError() !== null"
          (input)="customName.set(value($event))"
        />
      </label>
      @if (nameError(); as error) {
        <p class="dialog__hint dialog__error">{{ error }}</p>
      }

      <label class="dialog__option">
        <input type="checkbox" [checked]="submodules()" [disabled]="running()" (change)="submodules.set($any($event.target).checked)" />
        Include submodules
      </label>

      @if (target(); as path) {
        <p class="dialog__hint">Clones into <span class="mono selectable">{{ path }}</span>. If the host asks you to sign in, git asks you here.</p>
      }

      @if (running()) {
        <div class="clone__progress" aria-live="polite">
          <span class="clone__phase" [title]="progress()?.text ?? ''">{{ progress()?.phase || 'Connecting…' }}</span>
          <progress class="clone__bar" max="100" aria-label="Clone progress" [attr.value]="percent()"></progress>
        </div>
      } @else if (problem(); as text) {
        <div class="clone__problem" role="alert">
          <p class="dialog__error">{{ text }}</p>
          @if (error()?.detail; as detail) {
            <p class="clone__detail mono selectable">{{ detail }}</p>
          }
          @if (canSignInAgain()) {
            <div class="button-row">
              <button
                type="button"
                class="button button--small"
                title="Forgets the saved login for this host and clones again, so git asks you to sign in"
                (click)="signInAgain()"
              >
                Sign in again
              </button>
            </div>
          }
        </div>
      } @else if (cancelled()) {
        <p class="dialog__hint" role="status">Clone canceled. The app removed what it had cloned so far.</p>
      }

      <div class="dialog__actions">
        @if (running()) {
          <button type="button" class="button" (click)="cancelClone()">Cancel clone</button>
          <button type="submit" class="button button--primary" disabled>Cloning…</button>
        } @else {
          <button type="button" class="button" (click)="ref.close(null)">Cancel</button>
          <button type="submit" class="button button--primary" [disabled]="!canSubmit()">Clone</button>
        }
      </div>
    </form>
  `,
  styles: `
    .clone {
      &__location {
        display: flex;
        gap: var(--space-2);
      }

      &__path {
        flex: 1;
        min-width: 0;
      }

      &__progress {
        display: flex;
        flex-direction: column;
        gap: var(--space-1);
      }

      &__phase {
        overflow: hidden;
        color: var(--color-text-muted);
        font-size: var(--font-size-sm);
        text-overflow: ellipsis;
        white-space: nowrap;
      }

      &__bar {
        width: 100%;
        height: 6px;
        accent-color: var(--color-accent);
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
export class CloneDialog {

  private readonly backend = inject(Backend);
  protected readonly ref = inject<DialogRef<string | null>>(DialogRef);
  protected readonly value = inputValue;

  protected readonly url = signal('');
  protected readonly parent = signal(inject<CloneContext>(DIALOG_DATA).location);
  /** De naam die de gebruiker zelf typte; zolang die er niet is, volgt de naam het adres. */
  protected readonly customName = signal<string | null>(null);
  protected readonly name = computed(() => this.customName() ?? repositoryNameFromUrl(this.url()));
  /** Ook de submodules ophalen (--recurse-submodules); zonder blijven hun mappen leeg tot Initialize. */
  protected readonly submodules = signal(true);

  protected readonly running = signal(false);
  protected readonly progress = signal<SyncProgress | null>(null);
  protected readonly error = signal<AppError | null>(null);
  protected readonly cancelled = signal(false);

  protected readonly urlError = computed(() => cloneUrlError(this.url().trim()));
  protected readonly nameError = computed(() => folderNameError(this.name()));
  protected readonly target = computed(() => {
    const parent = this.parent().trim();

    return parent === '' || this.name() === '' || this.nameError() !== null ? null : joinPath(parent, this.name());
  });
  protected readonly canSubmit = computed(() => this.url().trim() !== '' && this.urlError() === null && this.target() !== null && !this.running());
  protected readonly percent = computed(() => {
    const percent = this.progress()?.percent ?? -1;

    return percent < 0 ? null : percent;
  });
  protected readonly problem = computed(() => {
    const error = this.error();

    return error === null ? null : describeError(error);
  });
  /** Een HTTPS-host weigerde de login: vergeten en opnieuw proberen laat git opnieuw vragen. */
  protected readonly canSignInAgain = computed(() => {
    const error = this.error();

    return error?.code === 'auth_failed' && /^https?:\/\//i.test(error.remote);
  });

  private current: Operation<string> | null = null;

  constructor() {

    const stopListening = this.backend.onSyncProgress((progress) => {
      if (this.running() && progress.operation === SyncOperation.SyncClone) {
        this.progress.set(progress);
      }
    });

    inject(DestroyRef).onDestroy(() => {
      stopListening();
      // Weg terwijl git nog kloont (de app sluit het venster): dan ook git stoppen.
      this.current?.cancel();
    });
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

    if (this.canSubmit()) {
      await this.clone();
    }
  }

  protected cancelClone(): void {

    this.current?.cancel();
  }

  protected async signInAgain(): Promise<void> {

    const remote = this.error()?.remote ?? '';

    try {
      await this.backend.forgetLogin(remote);
    } catch (error) {
      this.error.set(toAppError(error));

      return;
    }

    await this.clone();
  }

  private async clone(): Promise<void> {

    const parent = this.parent().trim();
    const running = this.backend.cloneRepository(this.url().trim(), parent, this.name(), this.submodules());

    this.current = running;
    this.running.set(true);
    this.progress.set(null);
    this.error.set(null);
    this.cancelled.set(false);
    // Escape of klikken naast de dialoog zou hem sluiten terwijl git doorloopt.
    this.ref.disableClose = true;

    try {
      const path = await running.result;

      rememberLocation(parent);
      this.ref.close(path);
    } catch (error) {
      const appError = toAppError(error);

      if (appError.code === 'cancelled') {
        this.cancelled.set(true);
      } else {
        this.error.set(appError);
      }
    } finally {
      this.current = null;
      this.running.set(false);
      this.ref.disableClose = false;
    }
  }
}

/**
 * Laat de gebruiker een repository klonen en opent hem daarna als tab; hij staat dan ook in de
 * recente lijst.
 *
 * @returns of er een repository geopend is; `false` bij annuleren of als openen mislukte (de reden
 *          staat dan in `RepositoryStore.error`).
 */
export async function cloneAndOpen(dialog: Dialog, repositories: RepositoryStore): Promise<boolean> {

  const path = await openDialog<string | null, CloneContext>(dialog, CloneDialog, {
    data: { location: defaultLocation(repositories.recent()) },
    ariaLabelledBy: 'clone-title',
  });

  return typeof path === 'string' && repositories.open(path);
}
