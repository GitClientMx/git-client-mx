import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, signal } from '@angular/core';

import { SyncStore } from '../../core/state/sync-store';
import { toAppError } from '../../core/wails/app-error';
import { Backend, Remote, RemoteCheck } from '../../core/wails/backend';
import { describeErrorDetailed } from '../../core/wails/error-messages';
import { ChangedChecked, InputText } from '../../shared/ui/field-events';
import { Icon } from '../../shared/ui/icon';
import { openDialog } from '../../shared/ui/open-dialog';
import { forgeOf, parseAddress, suggestName } from './remote-text';

/** Waarmee Add remote opent. */
export interface AddRemoteContext {
  root: string;
  remotes: readonly Remote[];
  /** De huidige branch, die de nieuwe remote kan gaan volgen; leeg zonder. */
  branch: string;
  /** Een naam die al ingevuld staat, zoals upstream; leeg voor de voorgestelde. */
  name: string;
}

/** Wat de controle van het adres zegt. */
type Check = { state: 'idle' } | { state: 'checking' } | { state: 'done'; result: RemoteCheck } | { state: 'refused'; text: string };

/** Hoe lang na de laatste toets het adres gecontroleerd wordt. */
const CHECK_DELAY = 600;

/**
 * Add remote (canvas D35): eerst het adres. De dialoog zegt welke forge en welk project het is, controleert dat de server
 * antwoordt (git ls-remote), stelt een naam voor, en kan de branches meteen ophalen en de huidige branch de nieuwe laten volgen.
 */
@Component({
  selector: 'app-add-remote-dialog',
  imports: [ChangedChecked, Icon, InputText],
  templateUrl: './add-remote-dialog.html',
  styleUrl: './remote-dialogs.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AddRemoteDialog {

  private readonly backend = inject(Backend);
  private readonly sync = inject(SyncStore);

  protected readonly context = inject<AddRemoteContext>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<string | null>>(DialogRef);

  protected readonly address = signal('');
  protected readonly typedName = signal(this.context.name);
  protected readonly fetchNow = signal(true);
  protected readonly follow = signal(false);
  protected readonly check = signal<Check>({ state: 'idle' });
  protected readonly busy = signal(false);
  protected readonly error = signal<string | null>(null);

  /** Wat de server zei; `null` zolang er gecontroleerd wordt of als het adres geweigerd is. */
  protected readonly result = computed(() => {
    const check = this.check();

    return check.state === 'done' ? check.result : null;
  });
  /** Waarom het adres niet kan; `null` als het kan. */
  protected readonly refused = computed(() => {
    const check = this.check();

    return check.state === 'refused' ? check.text : null;
  });
  protected readonly parsed = computed(() => parseAddress(this.address()));
  protected readonly forge = computed(() => forgeOf(this.parsed().host));
  protected readonly suggestion = computed(() => suggestName(this.address(), this.context.remotes));
  protected readonly name = computed(() => this.typedName().trim() || this.suggestion().name);
  /** De branch op de server die de huidige kan volgen: de standaardbranch, als de controle die gaf. */
  protected readonly followTarget = computed(() => {
    const branch = this.result()?.defaultBranch ?? '';

    return this.context.branch !== '' && branch !== '' ? `${this.name()}/${branch}` : '';
  });
  /** De git-commando's die Add doet, onderaan als uitleg. */
  protected readonly commands = computed(() => `git remote add ${this.name()} …${this.fetchNow() ? ` · then git fetch ${this.name()}` : ''}`);

  private timer: ReturnType<typeof setTimeout> | undefined;
  private generation = 0;

  constructor() {

    inject(DestroyRef).onDestroy(() => clearTimeout(this.timer));
  }

  protected setAddress(value: string): void {

    this.address.set(value);
    this.error.set(null);
    clearTimeout(this.timer);

    const address = value.trim();
    const generation = ++this.generation;

    if (address === '') {
      this.check.set({ state: 'idle' });

      return;
    }

    this.check.set({ state: 'checking' });
    this.timer = setTimeout(() => void this.runCheck(address, generation), CHECK_DELAY);
  }

  protected async submit(event: Event): Promise<void> {

    event.preventDefault();

    const address = this.address().trim();
    const name = this.name();

    if (address === '' || this.busy()) {
      return;
    }

    this.busy.set(true);
    this.error.set(null);

    try {
      await this.backend.addRemote(this.context.root, name, address);
    } catch (error) {
      const appError = toAppError(error);

      this.error.set(appError.code === 'invalid_argument' && appError.detail ? `Not added: ${appError.detail}.` : describeErrorDetailed(appError));
      this.busy.set(false);

      return;
    }

    const target = this.followTarget();
    const fetched = this.fetchNow() && (await this.sync.fetchRemote(name));

    if (fetched && this.follow() && target !== '') {
      try {
        await this.backend.followRemote(this.context.root, this.context.branch, target);
      } catch {
        // De remote staat er en is opgehaald; de branch volgt dan gewoon nog wat hij volgde.
      }
    }

    this.ref.close(name);
  }

  private async runCheck(address: string, generation: number): Promise<void> {

    let check: Check;

    try {
      check = { state: 'done', result: await this.backend.checkRemote(this.context.root, address) };
    } catch (error) {
      const appError = toAppError(error);

      check = { state: 'refused', text: appError.code === 'invalid_argument' && appError.detail ? appError.detail : describeErrorDetailed(appError) };
    }

    if (generation === this.generation) {
      this.check.set(check);
    }
  }
}

/** Opent Add remote; geeft de naam van de nieuwe remote, of `null` als er niets bijkwam. */
export async function addRemote(dialog: Dialog, context: AddRemoteContext): Promise<string | null> {

  return (await openDialog<string | null, AddRemoteContext>(dialog, AddRemoteDialog, {
    data: context,
    ariaLabelledBy: 'add-remote-title',
    ariaDescribedBy: 'add-remote-message',
    autoFocus: 'first-tabbable',
  })) ?? null;
}
