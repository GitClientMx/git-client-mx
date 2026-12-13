import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, ForgeRepository, LinkResult, PublishHost, PublishInput, PublishOwner, PublishResult, StarterTemplate } from '../../core/wails/backend';
import { describeForgeAction } from '../../core/wails/error-messages';
import { confirm } from '../../shared/ui/confirm-dialog';
import { openDialog } from '../../shared/ui/open-dialog';
import { ChangedText, InputText } from '../../shared/ui/field-events';

/** Wat de dialoog nodig heeft: de repository en de naam die vooraf ingevuld staat. */
export interface PublishContext {
  root: string;
  name: string;
  branch: string;
}

/** Het grootste aantal tekens dat de beschrijving mag hebben; GitHub, de strengste, neemt er 350. */
export const MAX_DESCRIPTION = 350;

/** Een naam zoals alle forges hem aannemen: letters, cijfers, punten, streepjes en underscores, niet beginnend met een leesteken. */
const NAME_PATTERN = /^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$/;

/** De naam van de map als voorstel voor de naam van de repository. */
export function suggestedName(folder: string): string {

  return folder.trim().replace(/[^A-Za-z0-9._-]+/g, '-').replace(/^[^A-Za-z0-9]+/, '').slice(0, 100);
}

/** Wat er mis is met de naam, of `null`. */
export function publishNameError(name: string): string | null {

  if (name.trim() === '') {
    return null;
  }

  if (name.trim().endsWith('.git')) {
    return 'The name cannot end in .git.';
  }

  return NAME_PATTERN.test(name.trim()) ? null : 'Use letters, digits, dots, dashes and underscores, starting with a letter or digit.';
}

/**
 * De tekst van de bevestiging: zegt wat er gebeurt en waar, en of de repository voor iedereen te lezen wordt.
 * Niets gaat naar de forge voordat de gebruiker hierop klikt.
 */
export function publishConfirmation(host: string, owner: string, name: string, isPrivate: boolean, branch: string, files: string[] = []): string {

  const visibility = isPrivate ? 'a private repository, which only you and the people you invite can read' : 'a PUBLIC repository: everyone on the internet can read it';

  const verb = files.length === 1 ? 'is' : 'are';
  const added =
    files.length === 0 ? '' : `${files.join(' and ')} ${verb} added in a commit of their own (a file that exists already stays as it is), and that commit is pushed too.\n\n`;

  return (
    `This creates ${owner}/${name.trim()} on ${host} as ${visibility}.\n\n` +
    added +
    `Then origin is set to it and ${branch} is pushed, with upstream. If the push fails, the empty repository stays on ${host}; the app deletes nothing there.`
  );
}

/**
 * Een lokale repository zonder remote publiceren: de gebruiker kiest een host waarvoor een token in de kluis staat, de eigenaar
 * (zichzelf of een organisatie of groep), een naam, of de repository privé is (standaard ja) en een beschrijving. Na een
 * bevestiging maakt de app de repository aan, zet origin en pusht de huidige branch. Lukt de push niet, dan zegt het
 * resultaat dat de lege repository op de forge staat.
 */
@Component({
  selector: 'app-publish-dialog',
  imports: [InputText, ChangedText],
  template: `
    <form class="dialog publish" (submit)="submit($event)">
      <h2 id="publish-title" class="dialog__title">Publish to…</h2>

      @if (linked(); as done) {
        <div class="publish__result" role="status">
          <p>
            origin is set to <span class="mono selectable">{{ done.remoteUrl }}</span
            >.
          </p>
          @if (done.fetched) {
            @if (done.canPush && !pushed()) {
              <p class="dialog__hint">
                {{ done.name }} is still empty, so its page shows no files. Push {{ done.branch }} to put your commits there; origin becomes its upstream.
              </p>
            } @else if (pushed()) {
              <p role="status">Pushed {{ done.branch }} to {{ done.name }}.</p>
            } @else {
              <p class="dialog__hint">The branches of {{ done.name }} are fetched. Nothing was created or pushed.</p>
            }
            @if (pushProblem(); as text) {
              <p class="dialog__error" role="alert">{{ text }}</p>
            }
          } @else {
            <p class="dialog__error">The branches could not be fetched yet: {{ done.fetchError }}</p>
            <p class="dialog__hint">origin is set, so you can fix the cause and fetch again.</p>
          }
        </div>
        <div class="dialog__actions">
          @if (done.canPush && !pushed()) {
            <button type="button" class="button button--primary" [disabled]="pushing()" (click)="pushLinked()">
              {{ pushing() ? 'Pushing…' : 'Push ' + done.branch }}
            </button>
          }
          <button type="button" class="button" [class.button--primary]="!done.canPush || pushed()" [disabled]="pushing()" (click)="ref.close(linked())">Close</button>
        </div>
      } @else if (result(); as done) {
        <div class="publish__result" role="status">
          @if (done.pushed || pushed()) {
            <p>
              Published {{ done.branch }} to <span class="mono selectable">{{ done.name }}</span
              >{{ done.private ? ' (private)' : ' (public)' }}.
            </p>
          } @else {
            <p class="dialog__error">
              The repository {{ done.name }} was created, but {{ done.branch }} was not pushed: {{ done.pushError }}
            </p>
            <p class="dialog__hint">
              The empty repository stays on the forge; the app deleted nothing.
              @if (done.remoteSet) {
                origin is set, so you can fix the cause and push again.
              } @else {
                origin is not set: add a remote with the address below under Repository → Remotes, then push.
              }
            </p>
          }
          @if (pushProblem(); as text) {
            <p class="dialog__error" role="alert">{{ text }}</p>
          }
          @if (done.added.length > 0) {
            <p class="dialog__hint">Added {{ done.added.join(' and ') }} in a commit.</p>
          }
          @if (done.skipped.length > 0) {
            <p class="dialog__hint">{{ done.skipped.join(' and ') }} already existed and was left as it is.</p>
          }
          <p class="dialog__hint mono selectable">{{ done.url }}</p>
        </div>
        <div class="dialog__actions">
          @if (!done.pushed && !pushed() && done.remoteSet) {
            <button type="button" class="button button--primary" [disabled]="pushing()" (click)="pushLinked()">
              {{ pushing() ? 'Pushing…' : 'Push ' + done.branch }}
            </button>
          }
          <button type="button" class="button" [class.button--primary]="done.pushed || pushed() || !done.remoteSet" [disabled]="pushing()" (click)="ref.close(result())">Close</button>
        </div>
      } @else if (!loaded()) {
        <p class="dialog__hint">Loading…</p>
        <div class="dialog__actions">
          <button type="button" class="button" (click)="ref.close(null)">Cancel</button>
        </div>
      } @else if (hosts().length === 0) {
        @if (problem(); as text) {
          <p class="dialog__error" role="alert">{{ text }}</p>
        }
        <p class="dialog__hint">
          No forge has a token yet. Add one under Settings → Credentials → Forge tokens (GitHub, GitLab, Bitbucket, Azure DevOps, Forgejo, Gitea or Codeberg), then publish.
        </p>
        <div class="dialog__actions">
          <button type="button" class="button" (click)="ref.close(null)">Close</button>
        </div>
      } @else {
        <div class="publish__modes" role="group" aria-label="What to publish to">
          <button type="button" class="button" [class.button--primary]="mode() === 'new'" [disabled]="busy()" (click)="chooseMode('new')">New repository</button>
          <button type="button" class="button" [class.button--primary]="mode() === 'existing'" [disabled]="busy()" (click)="chooseMode('existing')">
            Existing repository
          </button>
        </div>

        <label class="field">
          Host
          <select class="field__input" [disabled]="busy()" (appChange)="chooseHost($event)">
            @for (host of hosts(); track host.host) {
              <option [value]="host.host" [selected]="host.host === hostName()" [disabled]="!host.supported">
                {{ host.host }}{{ host.supported ? '' : ' (not supported)' }}
              </option>
            }
          </select>
        </label>
        @if (hostNote(); as note) {
          <p class="dialog__hint">{{ note }}</p>
        }

        @if (mode() === 'existing') {
          <label class="field">
            Repository on {{ hostName() }}
            <select class="field__input" [disabled]="busy() || repositories().length === 0" (appChange)="repository.set($event)">
              @for (item of repositories(); track item.name) {
                <option [value]="item.name" [selected]="item.name === repository()">{{ item.name }}{{ item.private ? ' (private)' : '' }}</option>
              }
            </select>
          </label>
          <p class="dialog__hint">
            origin is set to this repository and its branches are fetched. Nothing is created on {{ hostName() }} and nothing is pushed.
          </p>
        } @else {
        <label class="field">
          Owner
          <select class="field__input" [disabled]="busy() || owners().length === 0" (appChange)="owner.set($event)">
            @for (item of owners(); track item.path) {
              <option [value]="item.path" [selected]="item.path === owner()">{{ ownerLabel(item) }}</option>
            }
          </select>
        </label>

        <label class="field">
          Name
          <input
            class="field__input"
            autocomplete="off"
            spellcheck="false"
            cdkFocusInitial
            [value]="name()"
            [disabled]="busy()"
            [attr.aria-describedby]="nameError() !== null ? 'publish-name-error' : null"
            [attr.aria-invalid]="nameError() !== null"
            (appInput)="name.set($event)"
          />
        </label>
        @if (nameError(); as text) {
          <p id="publish-name-error" class="dialog__hint dialog__error">{{ text }}</p>
        }

        <label class="field">
          Description
          <textarea
            class="field__input"
            rows="2"
            [attr.maxlength]="maxDescription"
            [value]="description()"
            [disabled]="busy()"
            (appInput)="description.set($event)"
          ></textarea>
        </label>

        <label class="publish__private">
          <input type="checkbox" [checked]="isPrivate()" [disabled]="busy()" (change)="isPrivate.set(!isPrivate())" />
          Private repository
        </label>
        @if (!isPrivate()) {
          <p class="dialog__hint dialog__error">Everyone on the internet will be able to read this repository.</p>
        }

        <label class="publish__private">
          <input type="checkbox" [checked]="readme()" [disabled]="busy()" (change)="readme.set(!readme())" />
          Add a README.md
        </label>

        <label class="field">
          .gitignore
          <select class="field__input" [disabled]="busy()" (appChange)="gitignore.set($event)">
            <option value="" [selected]="gitignore() === ''">None</option>
            @for (item of gitignores(); track item.id) {
              <option [value]="item.id" [selected]="item.id === gitignore()">{{ item.name }}</option>
            }
          </select>
        </label>
        @if (templatesProblem(); as text) {
          <p class="dialog__hint dialog__error">The .gitignore templates could not be loaded: {{ text }}</p>
        }

        <p class="dialog__hint">
          The repository is created empty. Then origin is set to it and {{ context.branch }} is pushed with upstream, using the login git has
          for {{ hostName() }}.
        </p>
        }

        @if (problem(); as text) {
          <div class="publish__problem" role="alert">
            <p class="dialog__error">{{ text }}</p>
          </div>
        }

        <div class="dialog__actions">
          <button type="button" class="button" [disabled]="busy()" (click)="ref.close(null)">Cancel</button>
          <button type="submit" class="button button--primary" [disabled]="!canSubmit()">
            {{ busy() ? (mode() === 'existing' ? 'Linking…' : 'Publishing…') : mode() === 'existing' ? 'Link…' : 'Publish…' }}
          </button>
        </div>
      }
    </form>
  `,
  styles: `
    .publish {
      &__modes {
        display: flex;
        gap: var(--space-2);
      }

      &__private {
        display: flex;
        align-items: center;
        gap: var(--space-2);
      }

      &__result,
      &__problem {
        display: flex;
        flex-direction: column;
        gap: var(--space-2);
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PublishDialog {

  private readonly backend = inject(Backend);
  private readonly dialog = inject(Dialog);
  protected readonly ref = inject<DialogRef<PublishResult | LinkResult | null>>(DialogRef);
  protected readonly context = inject<PublishContext>(DIALOG_DATA);
  protected readonly maxDescription = MAX_DESCRIPTION;

  protected readonly loaded = signal(false);
  protected readonly hosts = signal<PublishHost[]>([]);
  protected readonly hostName = signal('');
  protected readonly owners = signal<PublishOwner[]>([]);
  protected readonly owner = signal('');
  protected readonly name = signal(suggestedName(this.context.name));
  protected readonly description = signal('');
  protected readonly isPrivate = signal(true);
  protected readonly readme = signal(false);
  protected readonly gitignore = signal('');
  protected readonly gitignores = signal<StarterTemplate[]>([]);
  protected readonly templatesError = signal<AppError | null>(null);

  protected readonly mode = signal<'new' | 'existing'>('new');
  protected readonly repositories = signal<ForgeRepository[]>([]);
  protected readonly repository = signal('');
  protected readonly linked = signal<LinkResult | null>(null);
  protected readonly pushing = signal(false);
  protected readonly pushed = signal(false);
  protected readonly pushError = signal<AppError | null>(null);

  protected readonly busy = signal(false);
  protected readonly error = signal<AppError | null>(null);
  protected readonly result = signal<PublishResult | null>(null);

  private readonly host = computed(() => this.hosts().find((candidate) => candidate.host === this.hostName()) ?? null);
  protected readonly hostNote = computed(() => this.host()?.note || null);
  protected readonly nameError = computed(() => publishNameError(this.name()));
  protected readonly canSubmit = computed(() => {
    if (this.host()?.supported !== true || this.busy()) {
      return false;
    }

    if (this.mode() === 'existing') {
      return this.repository() !== '';
    }

    return this.owner() !== '' && this.name().trim() !== '' && this.nameError() === null;
  });
  protected readonly problem = computed(() => {
    const error = this.error();

    return error === null ? null : describeForgeAction(error);
  });

  protected readonly templatesProblem = computed(() => {
    const error = this.templatesError();

    return error === null ? null : describeForgeAction(error);
  });
  protected readonly pushProblem = computed(() => {
    const error = this.pushError();

    return error === null ? null : describeForgeAction(error);
  });

  constructor() {

    void this.load();
  }

  protected ownerLabel(item: PublishOwner): string {

    if (!item.group) {
      return `${item.path} (you)`;
    }

    return `${item.path} (${this.host()?.ownerName ?? 'organization'})`;
  }

  protected async chooseHost(host: string): Promise<void> {

    this.hostName.set(host);
    this.owners.set([]);
    this.owner.set('');
    this.repositories.set([]);
    this.repository.set('');
    this.error.set(null);

    if (this.host()?.supported !== true) {
      return;
    }

    try {
      if (this.mode() === 'existing') {
        const repositories = await this.backend.forgeRepositories(host);

        if (this.hostName() === host) {
          this.repositories.set(repositories);
          this.repository.set(this.suggestedRepository(repositories));
        }

        return;
      }

      const owners = await this.backend.publishOwners(host);

      if (this.hostName() === host) {
        this.owners.set(owners);
        this.owner.set(owners[0]?.path ?? '');
      }
    } catch (error) {
      this.error.set(toAppError(error));
    }
  }

  protected async chooseMode(mode: 'new' | 'existing'): Promise<void> {

    if (this.mode() === mode) {
      return;
    }

    this.mode.set(mode);

    if (this.hostName() !== '') {
      await this.chooseHost(this.hostName());
    }
  }

  /** De repository met de naam van de map, als de forge hem kent; anders de eerste. */
  private suggestedRepository(repositories: ForgeRepository[]): string {

    const wanted = suggestedName(this.context.name).toLowerCase();
    const match = repositories.find((candidate) => candidate.name.split('/').pop()?.toLowerCase() === wanted);

    return (match ?? repositories[0])?.name ?? '';
  }

  protected async submit(event: Event): Promise<void> {

    event.preventDefault();

    if (!this.canSubmit()) {
      return;
    }

    if (this.mode() === 'existing') {
      await this.link();

      return;
    }

    const input: PublishInput = {
      host: this.hostName(),
      owner: this.owner(),
      name: this.name().trim(),
      description: this.description().trim(),
      private: this.isPrivate(),
      readme: this.readme(),
      gitignore: this.gitignore(),
    };
    const agreed = await confirm(this.dialog, {
      title: input.private ? 'Publish privately?' : 'Publish publicly?',
      message: publishConfirmation(input.host, input.owner, input.name, input.private, this.context.branch, this.starterFiles(input)),
      confirm: input.private ? 'Create and push' : 'Create public repository',
      danger: !input.private,
    });

    if (!agreed) {
      return;
    }

    this.busy.set(true);
    this.error.set(null);

    try {
      this.result.set(await this.backend.publishRepository(this.context.root, input));
    } catch (error) {
      this.error.set(toAppError(error));
    } finally {
      this.busy.set(false);
    }
  }

  /** Pusht de huidige branch naar de lege forge-repository, met upstream (de gewone push zet die als hij er nog geen heeft). */
  protected async pushLinked(): Promise<void> {

    this.pushing.set(true);
    this.pushError.set(null);

    try {
      await this.backend.push(this.context.root).result;
      this.pushed.set(true);
    } catch (error) {
      this.pushError.set(toAppError(error));
    } finally {
      this.pushing.set(false);
    }
  }

  /** De sjablonen voor de .gitignore. Lukt het ophalen niet, dan blijft alleen "None" over en zegt de dialoog waarom. */
  private async loadTemplates(): Promise<void> {

    try {
      this.gitignores.set((await this.backend.starterTemplates()).gitignores);
    } catch (error) {
      this.templatesError.set(toAppError(error));
    }
  }

  /** De bestanden die de app erbij zet: de README.md en de .gitignore, voor zover de gebruiker ze vroeg. */
  private starterFiles(input: PublishInput): string[] {

    return [...(input.readme ? ['README.md'] : []), ...(input.gitignore !== '' ? ['.gitignore'] : [])];
  }

  private async link(): Promise<void> {

    this.busy.set(true);
    this.error.set(null);

    try {
      this.linked.set(await this.backend.linkRepository(this.context.root, this.hostName(), this.repository()));
    } catch (error) {
      this.error.set(toAppError(error));
    } finally {
      this.busy.set(false);
    }
  }

  private async load(): Promise<void> {

    try {
      const hosts = await this.backend.publishHosts();

      await this.loadTemplates();

      this.hosts.set(hosts);

      const first = hosts.find((candidate) => candidate.supported);

      if (first !== undefined) {
        await this.chooseHost(first.host);
      } else if (hosts.length > 0) {
        this.hostName.set(hosts[0].host);
      }
    } catch (error) {
      this.error.set(toAppError(error));
    } finally {
      this.loaded.set(true);
    }
  }
}

/**
 * Opent Publish to… voor de repository op `root`.
 *
 * @returns wat er gebeurde (aangemaakt en gepusht, of een bestaande repository gekoppeld), of `null` als de gebruiker annuleerde.
 */
export async function publishRepository(dialog: Dialog, context: PublishContext): Promise<PublishResult | LinkResult | null> {

  const result = await openDialog<PublishResult | LinkResult | null, PublishContext>(dialog, PublishDialog, {
    data: context,
    ariaLabelledBy: 'publish-title',
  });

  return result ?? null;
}
