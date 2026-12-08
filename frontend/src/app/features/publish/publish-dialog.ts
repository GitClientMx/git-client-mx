import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, PublishHost, PublishInput, PublishOwner, PublishResult } from '../../core/wails/backend';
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
export function publishConfirmation(host: string, owner: string, name: string, isPrivate: boolean, branch: string): string {

  const visibility = isPrivate ? 'a private repository, which only you and the people you invite can read' : 'a PUBLIC repository: everyone on the internet can read it';

  return (
    `This creates ${owner}/${name.trim()} on ${host} as ${visibility}.\n\n` +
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

      @if (result(); as done) {
        <div class="publish__result" role="status">
          @if (done.pushed) {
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
          <p class="dialog__hint mono selectable">{{ done.url }}</p>
        </div>
        <div class="dialog__actions">
          <button type="button" class="button button--primary" (click)="ref.close(result())">Close</button>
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

        <p class="dialog__hint">
          The repository is created empty. Then origin is set to it and {{ context.branch }} is pushed with upstream, using the login git has
          for {{ hostName() }}.
        </p>

        @if (problem(); as text) {
          <div class="publish__problem" role="alert">
            <p class="dialog__error">{{ text }}</p>
          </div>
        }

        <div class="dialog__actions">
          <button type="button" class="button" [disabled]="busy()" (click)="ref.close(null)">Cancel</button>
          <button type="submit" class="button button--primary" [disabled]="!canSubmit()">{{ busy() ? 'Publishing…' : 'Publish…' }}</button>
        </div>
      }
    </form>
  `,
  styles: `
    .publish {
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
  protected readonly ref = inject<DialogRef<PublishResult | null>>(DialogRef);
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

  protected readonly busy = signal(false);
  protected readonly error = signal<AppError | null>(null);
  protected readonly result = signal<PublishResult | null>(null);

  private readonly host = computed(() => this.hosts().find((candidate) => candidate.host === this.hostName()) ?? null);
  protected readonly hostNote = computed(() => this.host()?.note || null);
  protected readonly nameError = computed(() => publishNameError(this.name()));
  protected readonly canSubmit = computed(
    () => this.host()?.supported === true && this.owner() !== '' && this.name().trim() !== '' && this.nameError() === null && !this.busy(),
  );
  protected readonly problem = computed(() => {
    const error = this.error();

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
    this.error.set(null);

    if (this.host()?.supported !== true) {
      return;
    }

    try {
      const owners = await this.backend.publishOwners(host);

      if (this.hostName() === host) {
        this.owners.set(owners);
        this.owner.set(owners[0]?.path ?? '');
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

    const input: PublishInput = {
      host: this.hostName(),
      owner: this.owner(),
      name: this.name().trim(),
      description: this.description().trim(),
      private: this.isPrivate(),
    };
    const agreed = await confirm(this.dialog, {
      title: input.private ? 'Publish privately?' : 'Publish publicly?',
      message: publishConfirmation(input.host, input.owner, input.name, input.private, this.context.branch),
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

  private async load(): Promise<void> {

    try {
      const hosts = await this.backend.publishHosts();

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
 * @returns wat er gebeurde, of `null` als de gebruiker annuleerde.
 */
export async function publishRepository(dialog: Dialog, context: PublishContext): Promise<PublishResult | null> {

  const result = await openDialog<PublishResult | null, PublishContext>(dialog, PublishDialog, {
    data: context,
    ariaLabelledBy: 'publish-title',
  });

  return result ?? null;
}
