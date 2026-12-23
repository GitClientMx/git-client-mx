import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, signal } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { Resource } from '../../core/state/resource';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, BackendEvent, ForgeRepository, Operation, SyncOperation, SyncProgress } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { openDialog } from '../../shared/ui/open-dialog';
import { cloneUrlError, defaultLocation, folderNameError, joinPath, rememberLocation } from './new-repository';
import { ChangedChecked, InputText } from '../../shared/ui/field-events';
import { repositoryNameFromUrl } from '../../shared/paths';

/** Zoveel repositories toont de lijst; de rest vind je met het filter. */
const MAX_SHOWN = 50;

/** De grootste diepte van een shallow clone; zoals `MaxCloneDepth` in Go. */
const MAX_CLONE_DEPTH = 100_000;

/** Wat de dialoog nodig heeft: de map die vooraf ingevuld staat, en eventueel het adres (geplakt in het repository-menu). */
export interface CloneContext {
  location: string;
  url?: string;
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
  imports: [InputText, ChangedChecked],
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
          [attr.aria-describedby]="urlError() !== null ? 'clone-url-error' : null"
          [attr.aria-invalid]="urlError() !== null"
          (appInput)="url.set($event)"
        />
      </label>
      @if (urlError(); as error) {
        <p id="clone-url-error" class="dialog__hint dialog__error">{{ error }}</p>
      }

      <div class="clone__pick">
        <button type="button" class="button button--small" [disabled]="running()" [attr.aria-expanded]="picking()" (click)="togglePicker()">
          Pick from a forge…
        </button>
      </div>
      @if (picking()) {
        <div class="clone__picker" role="group" aria-label="Repositories on a forge">
          <div class="clone__host">
            <label class="field">
              Host
              <input
                class="field__input"
                autocomplete="off"
                spellcheck="false"
                placeholder="github.com"
                [value]="host()"
                (appInput)="host.set($event)"
              />
            </label>
            <button type="button" class="button" [disabled]="host().trim() === '' || loadingList()" (click)="loadList()">Load my repositories</button>
          </div>
          @if (listProblem(); as text) {
            <p class="dialog__error" role="alert">{{ text }}</p>
          }
          @if (repositories(); as all) {
            <input class="field__input" aria-label="Filter repositories" placeholder="Filter" [value]="filter()" (appInput)="filter.set($event)" />
            <ul class="clone__list" aria-label="Your repositories">
              @for (item of shown(); track item.name) {
                <li class="clone__item">
                  <button type="button" class="clone__choice" (click)="pick(item, false)">
                    <span class="mono">{{ item.name }}</span>
                    @if (item.private) { <span class="clone__tag">private</span> }
                    @if (item.fork) { <span class="clone__tag">fork</span> }
                    @if (item.archived) { <span class="clone__tag">archived</span> }
                    @if (item.description) { <span class="clone__meta">{{ item.description }}</span> }
                  </button>
                  @if (item.sshUrl) {
                    <button type="button" class="button button--small" [attr.aria-label]="'Use the SSH address of ' + item.name" (click)="pick(item, true)">SSH</button>
                  }
                </li>
              } @empty {
                <li class="dialog__hint">{{ all.length === 0 ? 'This account has no repositories.' : 'No repository matches the filter.' }}</li>
              }
            </ul>
            @if (hiddenCount() > 0) {
              <p class="dialog__hint">{{ hiddenCount() }} more match; type in the filter to narrow the list.</p>
            }
          }
        </div>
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
            (appInput)="parent.set($event)"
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
          [attr.aria-describedby]="nameError() !== null ? 'clone-name-error' : null"
          [attr.aria-invalid]="nameError() !== null"
          (appInput)="customName.set($event)"
        />
      </label>
      @if (nameError(); as error) {
        <p id="clone-name-error" class="dialog__hint dialog__error">{{ error }}</p>
      }

      <label class="dialog__option">
        <input type="checkbox" [checked]="submodules()" [disabled]="running()" (appChecked)="submodules.set($event)" />
        Include submodules
      </label>

      <fieldset class="clone__size">
        <legend class="dialog__hint">For large repositories</legend>
        <label class="dialog__option">
          <input type="checkbox" [checked]="blobless()" [disabled]="running()" (appChecked)="blobless.set($event)" />
          Download file contents only when needed (partial clone)
        </label>
        @if (blobless()) {
          <p class="dialog__hint">
            Git gets the whole history now, but the contents of files only when you need them: when you check out, open a diff or run a blame.
            The clone is faster and smaller, but those actions need a connection to the server later.
          </p>
        }
        <label class="dialog__option">
          <input type="checkbox" [checked]="shallow()" [disabled]="running()" (appChecked)="shallow.set($event)" />
          Only the most recent history (shallow clone)
        </label>
        @if (shallow()) {
          <label class="field clone__depth">
            Number of commits
            <input
              class="field__input"
              type="number"
              min="1"
              [max]="maxDepth"
              [value]="depth()"
              [disabled]="running()"
              [attr.aria-describedby]="depthError() !== null ? 'clone-depth-error' : null"
              [attr.aria-invalid]="depthError() !== null"
              (appInput)="depth.set(+$event)"
            />
          </label>
          @if (depthError(); as error) {
            <p id="clone-depth-error" class="dialog__hint dialog__error">{{ error }}</p>
          } @else {
            <p class="dialog__hint">
              Only the last {{ depth() }} commits of one branch come along. Older History, Blame and comparing with old commits are limited, and you
              can fetch more later.
            </p>
          }
        }
      </fieldset>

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
    @use '../../../styles/text';

    .clone {
      &__size {
        display: flex;
        flex-direction: column;
        gap: var(--space-1);
        margin: 0;
        padding: 0;
        border: 0;
      }

      &__depth {
        max-width: 12rem;
      }

      &__picker {
        display: flex;
        flex-direction: column;
        gap: var(--space-2);
        padding: var(--space-2);
        border: 1px solid var(--color-border);
        border-radius: var(--radius-sm);
      }

      &__host {
        display: flex;
        align-items: flex-end;
        gap: var(--space-2);
      }

      &__list {
        max-height: 220px;
        margin: 0;
        padding: 0;
        overflow: auto;
        list-style: none;
      }

      &__item {
        display: flex;
        align-items: center;
        gap: var(--space-2);
      }

      &__choice {
        display: flex;
        flex: 1;
        flex-wrap: wrap;
        align-items: baseline;
        gap: var(--space-1) var(--space-2);
        min-width: 0;
        padding: var(--space-1) var(--space-2);
        border: 0;
        background: transparent;
        color: inherit;
        font: inherit;
        text-align: left;
        cursor: pointer;

        &:hover,
        &:focus-visible {
          background: var(--color-bg-subtle);
        }
      }

      &__tag {
        padding: 0 var(--space-1);
        border: 1px solid var(--color-border);
        border-radius: var(--radius-sm);
        color: var(--color-text-muted);
        font-size: var(--font-size-sm);
      }

      &__meta {
        flex-basis: 100%;
        overflow: hidden;
        color: var(--color-text-muted);
        font-size: var(--font-size-sm);
        text-overflow: ellipsis;
        white-space: nowrap;
      }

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
        @extend %detail-output;
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CloneDialog {

  private readonly backend = inject(Backend);
  protected readonly ref = inject<DialogRef<string | null>>(DialogRef);

  protected readonly url = signal(inject<CloneContext>(DIALOG_DATA).url ?? '');
  protected readonly parent = signal(inject<CloneContext>(DIALOG_DATA).location);
  /** De naam die de gebruiker zelf typte; zolang die er niet is, volgt de naam het adres. */
  protected readonly customName = signal<string | null>(null);
  protected readonly name = computed(() => this.customName() ?? repositoryNameFromUrl(this.url()));
  /** Ook de submodules ophalen (--recurse-submodules); zonder blijven hun mappen leeg tot Initialize. */
  protected readonly submodules = signal(true);
  /** De inhoud van bestanden pas ophalen als git hem nodig heeft (--filter=blob:none). */
  protected readonly blobless = signal(false);
  /** Alleen de laatste commits ophalen (--depth). */
  protected readonly shallow = signal(false);
  protected readonly depth = signal(50);
  protected readonly maxDepth = MAX_CLONE_DEPTH;
  protected readonly depthError = computed(() => {
    if (!this.shallow()) {
      return null;
    }

    const depth = this.depth();

    return Number.isInteger(depth) && depth >= 1 && depth <= MAX_CLONE_DEPTH ? null : `Give a whole number from 1 to ${MAX_CLONE_DEPTH}.`;
  });

  protected readonly running = signal(false);
  protected readonly progress = signal<SyncProgress | null>(null);
  protected readonly error = signal<AppError | null>(null);
  protected readonly cancelled = signal(false);

  /** Het kiezen uit de repositories bij een forge. */
  protected readonly picking = signal(false);
  protected readonly host = signal('github.com');
  /** De repositories van de gebruiker bij de host; alleen het antwoord op de laatste vraag telt. */
  private readonly list = new Resource<ForgeRepository[] | null>(null, { clearOnError: true });
  protected readonly repositories = this.list.value;
  protected readonly filter = signal('');
  protected readonly loadingList = this.list.loading;
  private readonly listError = this.list.error;
  protected readonly listProblem = computed(() => {
    const error = this.listError();

    return error === null ? null : describeError(error);
  });
  /** Wat het filter laat zien; de lijst toont er hoogstens MAX_SHOWN van. */
  private readonly matching = computed(() => {
    const words = this.filter().toLowerCase().split(/\s+/).filter((word) => word !== '');

    return (this.repositories() ?? []).filter((item) => words.every((word) => `${item.name} ${item.description}`.toLowerCase().includes(word)));
  });
  protected readonly shown = computed(() => this.matching().slice(0, MAX_SHOWN));
  protected readonly hiddenCount = computed(() => Math.max(0, this.matching().length - MAX_SHOWN));

  protected readonly urlError = computed(() => cloneUrlError(this.url().trim()));
  protected readonly nameError = computed(() => folderNameError(this.name()));
  protected readonly target = computed(() => {
    const parent = this.parent().trim();

    return parent === '' || this.name() === '' || this.nameError() !== null ? null : joinPath(parent, this.name());
  });
  protected readonly canSubmit = computed(
    () => this.url().trim() !== '' && this.urlError() === null && this.target() !== null && this.depthError() === null && !this.running(),
  );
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

    const stopListening = this.backend.on(BackendEvent.SyncProgress, (progress) => {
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

  /** Opent of sluit het kiezen uit een forge; de eerste keer met de host waar de gebruiker al een token voor heeft. */
  protected async togglePicker(): Promise<void> {

    this.picking.update((open) => !open);

    if (!this.picking() || this.repositories() !== null) {
      return;
    }

    try {
      const withToken = (await this.backend.forgeAccounts('')).find((account) => account.hasToken);

      if (withToken !== undefined) {
        this.host.set(withToken.host);
      }
    } catch {
      // Zonder lijst blijft de standaardhost staan; de gebruiker kan hem zelf typen.
    }
  }

  protected async loadList(): Promise<void> {

    const host = this.host().trim();

    this.list.reset();
    await this.list.load(() => this.backend.forgeRepositories(host));
  }

  /** Kiest een repository: het adres komt in het veld, de naam van de map volgt. */
  protected pick(item: ForgeRepository, ssh: boolean): void {

    this.url.set(ssh ? item.sshUrl : item.cloneUrl);
    this.customName.set(null);
    this.picking.set(false);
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
    const running = this.backend.cloneRepository(this.url().trim(), parent, this.name(), {
      submodules: this.submodules(),
      blobless: this.blobless(),
      depth: this.shallow() ? this.depth() : 0,
    });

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
 *          komt dan in een toast).
 */
export async function cloneAndOpen(dialog: Dialog, repositories: RepositoryStore, url = ''): Promise<boolean> {

  const path = await openDialog<string | null, CloneContext>(dialog, CloneDialog, {
    data: { location: defaultLocation(repositories.recent()), url },
    ariaLabelledBy: 'clone-title',
  });

  return typeof path === 'string' && repositories.open(path);
}
