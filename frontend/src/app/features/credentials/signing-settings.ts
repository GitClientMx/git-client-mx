import { ChangeDetectionStrategy, Component, WritableSignal, computed, effect, inject, output, signal, untracked } from '@angular/core';

import { ActionState } from '../../core/state/action-state';
import { RepositoryStore } from '../../core/state/repository-store';
import { SignatureStore } from '../../core/state/signature-store';
import { ToastStore } from '../../core/state/toast-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, GPGKey, SigningAction, SigningInfo, SigningKeySupport, SigningMethod, SigningPlan, SigningRequest, SigningScope, SSHKey } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { scopeText } from './credential-text';
import { keyTypeLabel } from './ssh-key-settings';
import { ChangedChecked, ChangedText } from '../../shared/ui/field-events';

/** Een verzoek met wat het verandert, om eerst te laten zien. */
interface Review {
  request: SigningRequest;
  plan: SigningPlan;
}

const TITLES: Record<SigningAction, string> = {
  [SigningAction.$zero]: '',
  [SigningAction.SigningEnable]: 'Turn on signing',
  [SigningAction.SigningDisable]: 'Turn off signing',
  [SigningAction.SigningVerify]: 'Verify your own signatures',
  [SigningAction.SigningEnableGPG]: 'Turn on signing with a GPG or X.509 key',
};

/**
 * Bij Instellingen, onder de SSH-sleutels: commits ondertekenen met een SSH-sleutel. De gebruiker
 * kiest een sleutel en of het voor deze repository of voor alle repositories geldt, en ziet eerst
 * wat er in de git-config verandert. Wie al met GPG ondertekent, houdt dat tot hij zelf kiest.
 * Optioneel maakt de app een allowed-signers-bestand in zijn eigen map, zodat Historie de eigen
 * commits als geverifieerd toont.
 */
@Component({
  selector: 'app-signing-settings',
  imports: [ChangedText, ChangedChecked],
  template: `
    <p class="hint">
      Sign your commits with an SSH key, so others can check that they really come from you. Git then signs every commit it makes, also for a
      revert, cherry-pick, merge or rebase.
    </p>

    @if (info(); as current) {
      <p role="status" class="signing-state" [class.signing-state--on]="current.method !== methods.SigningOff">{{ status() }}</p>
      @if (keyWarning(); as warning) {
        <p class="notice notice--danger">{{ warning }}</p>
      }
      @if (current.method === methods.SigningGPG) {
        <p class="notice">You sign commits with GPG. The app leaves that as it is, unless you choose to replace it with SSH below.</p>
      }

      <fieldset class="choice" [disabled]="busy()">
        <legend class="hint">Where</legend>
        @if (repositories.repository(); as repository) {
          <label class="check">
            <input type="radio" name="signing-scope" [checked]="scope() === scopes.SigningLocal" (change)="choose(scopes.SigningLocal)" />
            Only in {{ repository.name }}
          </label>
        }
        <label class="check">
          <input type="radio" name="signing-scope" [checked]="scope() === scopes.SigningGlobal" (change)="choose(scopes.SigningGlobal)" />
          All repositories (your global git config)
        </label>
      </fieldset>

      @if (keys().length === 0) {
        <p class="hint">You have no SSH keys yet. Make one under SSH keys first.</p>
      } @else {
        <div class="row">
          <label class="field">
            SSH key
            <select class="field__input" [disabled]="busy()" (appChange)="chooseKey($event)">
              @for (item of keys(); track item.name) {
                <option [value]="item.name" [selected]="item.name === key()">{{ item.name }} · {{ typeLabel(item) }}</option>
              }
            </select>
          </label>
          <button type="button" class="button button--primary" [disabled]="busy() || key() === ''" (click)="review(actions.SigningEnable)">
            Turn on signing…
          </button>
          @if (current.method !== methods.SigningOff) {
            <button type="button" class="button" [disabled]="busy()" (click)="review(actions.SigningDisable)">Turn off…</button>
          }
        </div>
        @if (selectedKey(); as selected) {
          @if (!selected.hasPrivate) {
            <p class="notice">The private key of {{ selected.name }} is missing: git can only sign with it through ssh-agent.</p>
          } @else if (selected.encrypted) {
            <p class="hint">{{ selected.name }} has a passphrase: the app asks for it at every commit, unless the key is in ssh-agent (ssh-add).</p>
          }
        }
        @if (gpgHere()) {
          <label class="check">
            <input type="checkbox" [checked]="replaceGpg()" [disabled]="busy()" (appChecked)="toggle(replaceGpg, $event)" />
            Replace GPG signing with this SSH key
          </label>
        }
        @if (offerAllowedSigners()) {
          <label class="check">
            <input type="checkbox" [checked]="allowedSigners()" [disabled]="busy()" (appChecked)="toggle(allowedSigners, $event)" />
            Also show my own commits as verified in History (the app writes an allowed signers file in its own folder)
          </label>
        }
      }

      <details class="more" [open]="current.method === methods.SigningGPG">
      <summary class="more__summary">Or sign with a GPG or X.509 key</summary>
      <p class="hint">
        For a key you already have in GPG (OpenPGP) or in gpgsm (X.509). The app only looks for your keys when you ask, and never changes them.
      </p>
      <div class="row">
        <label class="field">
          Type
          <select class="field__input" [disabled]="busy()" (appChange)="chooseGpgFormat($event)">
            <option value="openpgp" [selected]="gpgFormat() === 'openpgp'">GPG (OpenPGP)</option>
            <option value="x509" [selected]="gpgFormat() === 'x509'">X.509 (gpgsm)</option>
          </select>
        </label>
        <button type="button" class="button" [disabled]="busy()" (click)="findGpgKeys()">Find my keys</button>
      </div>
      @if (gpgKeys(); as found) {
        @if (found.length === 0) {
          <p class="hint">
            No secret keys found for {{ gpgFormat() === 'x509' ? 'gpgsm' : 'gpg' }}. Create one first, for example with <span class="mono">gpg --full-generate-key</span>.
          </p>
        } @else {
          <div class="row">
            <label class="field">
              Key
              <select class="field__input" [disabled]="busy()" (appChange)="chooseGpgKey($event)">
                @for (item of found; track item.fingerprint) {
                  <option [value]="item.fingerprint" [selected]="item.fingerprint === gpgKey()">{{ gpgLabel(item) }}</option>
                }
              </select>
            </label>
            <button type="button" class="button button--primary" [disabled]="busy() || gpgKey() === ''" (click)="review(actions.SigningEnableGPG)">
              Turn on signing…
            </button>
          </div>
        }
      }

      </details>

      @if (offerVerify()) {
        <p class="hint">
          History shows your commits as signed, not verified: git needs an allowed signers file to verify SSH signatures.
          <button type="button" class="link" [disabled]="busy()" (click)="review(actions.SigningVerify)">Set up verification…</button>
        </p>
      }

      @if (pending(); as current) {
        <section class="plan" aria-labelledby="signing-plan-title">
          <h3 id="signing-plan-title" class="subtitle">{{ title(current) }}</h3>
          @if (current.plan.changes.length === 0 && current.plan.allowedSignersLine === '') {
            <p class="hint">Nothing changes: this is already set.</p>
          } @else {
            @if (current.plan.changes.length > 0) {
              <p class="hint">In {{ where(current.plan.scope) }}:</p>
              <dl class="plan__changes">
                @for (change of current.plan.changes; track change.key) {
                  <dt class="mono">{{ change.key }}</dt>
                  <dd class="mono selectable">{{ change.old || '(not set)' }} → {{ change.new || '(removed)' }}</dd>
                }
              </dl>
            }
            @if (current.plan.allowedSignersLine) {
              <p class="hint">
                The app adds this line to <span class="mono selectable">{{ current.plan.allowedSignersFile }}</span>:
              </p>
              <p class="plan__line mono selectable">{{ current.plan.allowedSignersLine }}</p>
            }
            @if (current.plan.replacesGPG && !current.request.replaceGPG) {
              <p class="notice">Commits are signed with GPG here. Tick "Replace GPG signing with this SSH key" to switch.</p>
            }
          }
          <div class="row">
            <button type="button" class="button button--primary" [disabled]="busy() || !applicable(current)" (click)="apply(current)">Apply</button>
            <button type="button" class="button" [disabled]="busy()" (click)="pending.set(null)">Cancel</button>
          </div>
        </section>
      }

      @if (uploadable(); as support) {
        <p class="hint">
          {{ support.host }} shows your commits as verified once the public key of {{ current.keyName }} is added there as a signing key.
          @if (support.hasToken) {
            <button type="button" class="link" [disabled]="busy()" (click)="addKeyToForge(support)">Add {{ current.keyName }} to {{ support.host }}</button>
          } @else {
            To do that from here, add a token for {{ support.host }} under Forge tokens.
          }
        </p>
      } @else {
        <p class="hint">Hosts such as GitHub, GitLab and Codeberg show your commits as verified once you add the public key there as a signing key.</p>
      }

      <p aria-live="polite">
        @if (errorMessage(); as message) {
          <span class="error">{{ message }}</span>
        }
      </p>
    } @else if (errorMessage(); as message) {
      <p class="error" role="alert">{{ message }}</p>
    } @else {
      <p class="hint">Loading…</p>
    }
  `,
  styleUrls: ['./credentials.scss', './signing-settings.scss'],
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SigningSettings {

  private readonly backend = inject(Backend);
  private readonly signatures = inject(SignatureStore);
  private readonly toasts = inject(ToastStore);
  protected readonly repositories = inject(RepositoryStore);

  protected readonly methods = SigningMethod;
  protected readonly scopes = SigningScope;
  protected readonly actions = SigningAction;

  protected readonly info = signal<SigningInfo | null>(null);
  /** Of commits ondertekend worden en waarmee, voor de tegel boven de pagina. */
  readonly state = output<{ on: boolean; detail: string }>();
  protected readonly keys = signal<SSHKey[]>([]);
  protected readonly scope = signal<SigningScope>(SigningScope.SigningGlobal);
  protected readonly key = signal('');
  protected readonly replaceGpg = signal(false);
  /** Of de forge achter de remote een signing key aanneemt; `null` zonder repository of zonder antwoord. */
  protected readonly keySupport = signal<SigningKeySupport | null>(null);
  protected readonly gpgFormat = signal<'openpgp' | 'x509'>('openpgp');
  /** De sleutels die gpg of gpgsm meldde; `null` zolang de gebruiker er niet naar vroeg. */
  protected readonly gpgKeys = signal<GPGKey[] | null>(null);
  protected readonly gpgKey = signal('');
  protected readonly allowedSigners = signal(true);
  /** Het verzoek dat de gebruiker nu bekijkt, met wat het verandert. */
  protected readonly pending = signal<Review | null>(null);
  private readonly action = new ActionState();
  /** Waarom lezen niet lukte; los van de fout van een actie, want lezen loopt buiten een actie. */
  private readonly loadError = signal<AppError | null>(null);

  protected readonly busy = this.action.busy;
  protected readonly error = computed(() => this.action.error() ?? this.loadError());

  protected readonly errorMessage = errorText(this.error, true);
  protected readonly selectedKey = computed(() => this.keys().find((key) => key.name === this.key()) ?? null);

  /** Wat er nu geldt, in een zin. */
  protected readonly status = computed(() => {
    const info = this.info();
    const repository = this.repositories.repository();

    if (info === null) {
      return '';
    }

    const where = repository === null ? 'Commits' : `Commits in ${repository.name}`;
    const from = scopeText(info.signScope);

    switch (info.method) {
      case SigningMethod.SigningSSH:
        return `${where} are signed with the SSH key ${info.keyName || info.keyFingerprint || info.effective.key}, from ${from}.`;
      case SigningMethod.SigningGPG:
        return `${where} are signed with ${info.effective.format === 'x509' ? 'X.509' : 'GPG'}, from ${from}.`;
      default:
        return `${where} are not signed.`;
    }
  });

  /** Bij SSH: een sleutel die git niet kan gebruiken, want dan mislukt elke commit. */
  protected readonly keyWarning = computed(() => {
    const info = this.info();

    if (info?.method !== SigningMethod.SigningSSH) {
      return null;
    }

    switch (info.keyProblem) {
      case 'missing':
        return 'The signing key no longer exists, so every commit fails. Choose another key below, or turn signing off.';
      case 'no_public':
        return 'There is no public key (.pub) next to the signing key. Git can still sign, but the app cannot show which key it is.';
      case 'invalid':
        return 'The signing key cannot be read as an SSH key.';
      default:
        return null;
    }
  });

  /** In de gekozen scope (of, in de repository, vanuit een andere scope) wordt met GPG ondertekend. */
  protected readonly gpgHere = computed(() => {
    const info = this.info();

    if (info === null) {
      return false;
    }

    const config = this.scope() === SigningScope.SigningGlobal ? info.global : info.effective;

    return config.format !== 'ssh' && (config.key !== '' || config.sign);
  });

  /** De forge waar de sleutel waarmee je nu ondertekent als signing key bij kan: SSH-ondertekenen en een forge die dat kent. */
  protected readonly uploadable = computed(() => {
    const support = this.keySupport();

    return support?.supported === true && this.info()?.method === SigningMethod.SigningSSH && (this.info()?.keyName ?? '') !== '' ? support : null;
  });

  /** Een allowed-signers-bestand aanbieden: alleen als git er geen ander gebruikt. */
  protected readonly offerAllowedSigners = computed(() => {
    const info = this.info();

    return info !== null && (!info.allowedSignersExists || info.effective.allowedSigners === info.appAllowedSigners) && !info.allowedSignersHasKey;
  });

  /** Ondertekend met SSH, maar Historie kan de eigen commits nog niet verifiëren. */
  protected readonly offerVerify = computed(() => {
    const info = this.info();

    return info?.method === SigningMethod.SigningSSH && info.keyProblem === '' && this.offerAllowedSigners();
  });

  constructor() {

    // Bij een andere repository (of geen) opnieuw lezen.
    effect(() => {
      const root = this.repositories.repository()?.root ?? '';

      untracked(() => void this.load(root));
    });

    effect(() => {
      const info = this.info();

      if (info !== null) {
        this.state.emit(signingState(info));
      }
    });
  }

  /** Zet de publieke sleutel als signing key bij de forge; alleen na een klik. */
  protected async addKeyToForge(support: SigningKeySupport): Promise<void> {

    const root = this.repositories.repository()?.root ?? '';
    const name = this.info()?.keyName ?? '';

    this.loadError.set(null);

    await this.action.run(async () => {
      const result = await this.backend.addSigningKey(root, name);
      const where = result.page === '' ? support.host : `${support.host} (${result.page})`;

      this.toasts.success(result.existing ? `${support.host} already has this key.` : `Added ${name} to ${where} as a signing key.`);
    });
  }

  protected typeLabel(key: SSHKey): string {

    return keyTypeLabel(key);
  }

  protected title(review: Review): string {

    return TITLES[review.request.action];
  }

  protected where(scope: SigningScope): string {

    const repository = this.repositories.repository();

    return scope === SigningScope.SigningGlobal || repository === null ? 'your global git config' : `the config of ${repository.name}`;
  }

  protected choose(scope: SigningScope): void {

    this.scope.set(scope);
    this.pending.set(null);
  }

  protected chooseGpgFormat(format: string): void {

    this.gpgFormat.set(format === 'x509' ? 'x509' : 'openpgp');
    this.gpgKeys.set(null);
    this.gpgKey.set('');
    this.pending.set(null);
  }

  protected chooseGpgKey(fingerprint: string): void {

    this.gpgKey.set(fingerprint);
    this.pending.set(null);
  }

  /** Een regel in de lijst: wie, en de laatste acht tekens van de vingerafdruk; een verlopen sleutel zegt dat. */
  protected gpgLabel(key: GPGKey): string {

    return `${key.user || 'unnamed'} · ${key.fingerprint.slice(-8)}${key.expired ? ' (expired)' : ''}`;
  }

  /** Vraagt gpg of gpgsm om de geheime sleutels; pas dan start de app dat programma. */
  protected async findGpgKeys(): Promise<void> {

    this.loadError.set(null);
    this.pending.set(null);

    await this.action.run(async () => {
      const keys = await this.backend.gpgKeys(this.gpgFormat());

      this.gpgKeys.set(keys);
      this.gpgKey.set((keys.find((key) => !key.expired) ?? keys[0])?.fingerprint ?? '');
    });
  }

  protected chooseKey(name: string): void {

    this.key.set(name);
    this.pending.set(null);
  }

  protected toggle(target: WritableSignal<boolean>, checked: boolean): void {

    target.set(checked);
    this.pending.set(null);
  }

  protected applicable(review: Review): boolean {

    const plan = review.plan;

    return (plan.changes.length > 0 || plan.allowedSignersLine !== '') && (!plan.replacesGPG || review.request.replaceGPG);
  }

  /** Vraagt wat het verzoek verandert, en toont dat; er verandert nog niets. */
  protected async review(action: SigningAction): Promise<void> {

    const root = this.repositories.repository()?.root ?? '';
    const request: SigningRequest = {
      action,
      scope: this.scope(),
      key: action === SigningAction.SigningEnable ? this.key() : action === SigningAction.SigningEnableGPG ? this.gpgKey() : '',
      format: action === SigningAction.SigningEnableGPG ? this.gpgFormat() : '',
      replaceGPG: this.replaceGpg(),
      allowedSigners: action === SigningAction.SigningEnable && this.offerAllowedSigners() && this.allowedSigners(),
    };

    this.loadError.set(null);

    await this.action.run(async () => {
      this.pending.set({ request, plan: await this.backend.planSigning(root, request) });
    });
  }

  protected async apply(review: Review): Promise<void> {

    const root = this.repositories.repository()?.root ?? '';

    this.loadError.set(null);

    await this.action.run(async () => {
      this.info.set(await this.backend.applySigning(root, review.request));
      this.pending.set(null);
      this.toasts.success('Saved the signing settings.');
      this.signatures.refresh();
    });
  }

  private async load(root: string): Promise<void> {

    this.loadError.set(null);
    this.action.clear();
    this.pending.set(null);
    this.keySupport.set(null);
    // Zonder repository kan alleen globaal; met een repository eerst alleen daar.
    this.scope.set(root === '' ? SigningScope.SigningGlobal : SigningScope.SigningLocal);

    try {
      const [info, keys] = await Promise.all([this.backend.signing(root), this.backend.sshKeys()]);

      this.info.set(info);
      this.keys.set(keys.keys);
      this.key.set(defaultKey(info, keys.keys));

      if (root !== '') {
        // Of de forge de sleutel kan aannemen; geen antwoord is geen fout, dan staat de uitleg er gewoon.
        this.keySupport.set(await this.backend.signingKeySupport(root).catch(() => null));
      }
    } catch (error) {
      this.loadError.set(toAppError(error));
    }
  }
}

/** De sleutel die al ondertekent, anders een sleutel met privédeel die ssh vanzelf probeert, anders de eerste. */
function defaultKey(info: SigningInfo, keys: SSHKey[]): string {

  const preferred = keys.find((key) => key.name === info.keyName) ?? keys.find((key) => key.hasPrivate && key.default) ?? keys[0];

  return preferred?.name ?? '';
}

/** Of commits ondertekend worden, en waarmee en voor welke repositories, in een paar woorden. */
export function signingState(info: SigningInfo): { on: boolean; detail: string } {

  switch (info.method) {
    case SigningMethod.SigningSSH:
      return { on: true, detail: `${info.keyName || 'SSH key'} · ${scopeText(info.signScope)}` };
    case SigningMethod.SigningGPG:
      return { on: true, detail: `${info.effective.format === 'x509' ? 'X.509' : 'GPG'} · ${scopeText(info.signScope)}` };
    default:
      return { on: false, detail: 'commits are not signed' };
  }
}
