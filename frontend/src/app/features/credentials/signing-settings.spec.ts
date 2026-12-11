import { ComponentFixture, TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { SignatureStore } from '../../core/state/signature-store';
import { AppError } from '../../core/wails/app-error';
import { SigningAction, SigningMethod, SigningScope } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY, sshKey, sshKeys } from '../../testing/fake-backend';
import { APP_ALLOWED_SIGNERS, signingConfig, signingInfo, signingPlan, sshSigningInfo } from '../../testing/fake-signing';
import { lastSuccessText } from '../../testing/toasts';
import { SigningSettings, signingState } from './signing-settings';

function button(root: ParentNode, label: string): HTMLButtonElement | undefined {

  return [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === label);
}

function radio(root: ParentNode, label: string): HTMLInputElement | undefined {

  const option = [...root.querySelectorAll('label')].find((l) => l.textContent?.includes(label));

  return option?.querySelector('input') ?? undefined;
}

const PUB = 'C:/Users/jan/.ssh/id_ed25519.pub';

describe('SigningSettings', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    backend.sshKeys.mockResolvedValue(sshKeys([sshKey(), sshKey({ name: 'id_work', encrypted: true, default: false })]));
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  async function render(withRepository = true): Promise<{ root: HTMLElement; fixture: ComponentFixture<SigningSettings> }> {

    if (withRepository) {
      await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    }

    const fixture = TestBed.createComponent(SigningSettings);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelector('[role="status"]')).not.toBeNull());
    await fixture.whenStable();

    return { root, fixture };
  }

  it('zet ondertekenen alleen in deze repository aan, en toont eerst wat er verandert', async () => {
    const plan = signingPlan({
      changes: [
        { key: 'gpg.format', old: '', new: 'ssh' },
        { key: 'user.signingkey', old: '', new: PUB },
        { key: 'commit.gpgsign', old: '', new: 'true' },
        { key: 'gpg.ssh.allowedSignersFile', old: '', new: APP_ALLOWED_SIGNERS },
      ],
      allowedSignersFile: APP_ALLOWED_SIGNERS,
      allowedSignersLine: 'jan@example.invalid namespaces="git" ssh-ed25519 AAAA',
    });
    backend.planSigning.mockResolvedValue(plan);
    backend.applySigning.mockResolvedValue(sshSigningInfo());
    const refresh = vi.spyOn(TestBed.inject(SignatureStore), 'refresh');
    const { root, fixture } = await render();

    expect(root.textContent).toContain('Commits in demo are not signed.');
    expect(backend.signing).toHaveBeenCalledWith(REPOSITORY.root);
    // Met een repository open: eerst alleen daar, nooit stil globaal.
    expect(radio(root, 'Only in demo')?.checked).toBe(true);
    expect(radio(root, 'All repositories')?.checked).toBe(false);

    button(root, 'Turn on signing…')?.click();
    await vi.waitFor(() => expect(root.querySelector('.plan')).not.toBeNull());
    await fixture.whenStable();

    const request = { action: SigningAction.SigningEnable, scope: SigningScope.SigningLocal, key: 'id_ed25519', format: '', replaceGPG: false, allowedSigners: true };

    expect(backend.planSigning).toHaveBeenCalledWith(REPOSITORY.root, request);
    expect(backend.applySigning).not.toHaveBeenCalled();

    const changes = root.querySelector('.plan__changes')?.textContent ?? '';

    expect(root.querySelector('.plan')?.textContent).toContain('In the config of demo:');
    expect(changes).toContain('user.signingkey');
    expect(changes).toContain(PUB);
    expect(changes).toContain('(not set)');
    expect(root.querySelector('.plan')?.textContent).toContain(APP_ALLOWED_SIGNERS);
    expect(root.querySelector('.plan__line')?.textContent).toContain('jan@example.invalid namespaces="git"');

    button(root, 'Apply')?.click();
    await vi.waitFor(() => expect(lastSuccessText()).toContain('Saved the signing settings.'));

    expect(backend.applySigning).toHaveBeenCalledWith(REPOSITORY.root, request);
    expect(root.textContent).toContain('Commits in demo are signed with the SSH key id_ed25519, from the config of this repository.');
    expect(root.querySelector('.plan')).toBeNull();
    expect(refresh).toHaveBeenCalled();
  });

  it('zet het globaal aan als de gebruiker dat kiest, met de gekozen sleutel en zijn passphrase-uitleg', async () => {
    backend.planSigning.mockResolvedValue(signingPlan({ scope: SigningScope.SigningGlobal, changes: [{ key: 'commit.gpgsign', old: '', new: 'true' }] }));
    const { root, fixture } = await render();

    radio(root, 'All repositories')?.dispatchEvent(new Event('change'));
    const select = root.querySelector('select') as HTMLSelectElement;

    select.value = 'id_work';
    select.dispatchEvent(new Event('change'));
    await fixture.whenStable();

    expect(root.textContent).toContain('id_work has a passphrase: the app asks for it at every commit, unless the key is in ssh-agent');

    button(root, 'Turn on signing…')?.click();
    await vi.waitFor(() => expect(root.querySelector('.plan')).not.toBeNull());

    expect(backend.planSigning).toHaveBeenCalledWith(REPOSITORY.root, expect.objectContaining({ scope: SigningScope.SigningGlobal, key: 'id_work' }));
    expect(root.querySelector('.plan')?.textContent).toContain('In your global git config:');
  });

  it('zonder repository alleen globaal', async () => {
    const { root } = await render(false);

    expect(backend.signing).toHaveBeenCalledWith('');
    expect(radio(root, 'Only in')).toBeUndefined();
    expect(radio(root, 'All repositories')?.checked).toBe(true);
    expect(root.textContent).toContain('Commits are not signed.');
  });

  it('laat GPG staan tot de gebruiker zelf kiest om het te vervangen', async () => {
    const gpg = signingConfig({ key: 'ABCDEF0123456789', sign: true, signSet: true });

    backend.signing.mockResolvedValue(signingInfo({ global: gpg, effective: gpg, signScope: 'global', method: SigningMethod.SigningGPG }));
    backend.planSigning.mockResolvedValue(signingPlan({ changes: [{ key: 'gpg.format', old: '', new: 'ssh' }], replacesGPG: true }));
    const { root, fixture } = await render();

    expect(root.textContent).toContain('are signed with GPG, from your global git config');
    expect(root.textContent).toContain('The app leaves that as it is');

    button(root, 'Turn on signing…')?.click();
    await vi.waitFor(() => expect(root.querySelector('.plan')).not.toBeNull());
    await fixture.whenStable();

    expect(root.querySelector('.plan')?.textContent).toContain('Tick "Replace GPG signing with this SSH key" to switch');
    expect(button(root, 'Apply')?.disabled).toBe(true);

    const replace = [...root.querySelectorAll('label')].find((l) => l.textContent?.includes('Replace GPG signing'))?.querySelector('input') as HTMLInputElement;

    replace.checked = true;
    replace.dispatchEvent(new Event('change'));
    await fixture.whenStable();
    // Een andere keuze maakt het getoonde plan ongeldig.
    expect(root.querySelector('.plan')).toBeNull();

    button(root, 'Turn on signing…')?.click();
    await vi.waitFor(() => expect(root.querySelector('.plan')).not.toBeNull());
    await fixture.whenStable();

    expect(backend.planSigning).toHaveBeenLastCalledWith(REPOSITORY.root, expect.objectContaining({ replaceGPG: true }));
    expect(button(root, 'Apply')?.disabled).toBe(false);
  });

  it('zet ondertekenen uit, en biedt verificatie aan als Historie de eigen commits niet kan verifiëren', async () => {
    backend.signing.mockResolvedValue(sshSigningInfo());
    backend.planSigning.mockResolvedValue(signingPlan({ changes: [{ key: 'commit.gpgsign', old: 'true', new: '' }] }));
    backend.applySigning.mockResolvedValue(signingInfo());
    const { root, fixture } = await render();

    expect(root.textContent).toContain('History shows your commits as signed, not verified');

    button(root, 'Set up verification…')?.click();
    await vi.waitFor(() => expect(backend.planSigning).toHaveBeenCalledWith(REPOSITORY.root, expect.objectContaining({ action: SigningAction.SigningVerify })));
    await fixture.whenStable();
    expect(root.querySelector('.plan h3')?.textContent).toBe('Verify your own signatures');

    button(root, 'Turn off…')?.click();
    await vi.waitFor(() => expect(root.querySelector('.plan h3')?.textContent).toBe('Turn off signing'));
    await fixture.whenStable();
    expect(root.querySelector('.plan__changes')?.textContent).toContain('(removed)');

    button(root, 'Apply')?.click();
    await vi.waitFor(() => expect(root.textContent).toContain('Commits in demo are not signed.'));
    expect(backend.applySigning).toHaveBeenCalledWith(REPOSITORY.root, expect.objectContaining({ action: SigningAction.SigningDisable, scope: SigningScope.SigningLocal }));
  });

  it('zoekt pas naar GPG-sleutels als de gebruiker erom vraagt, en zet ondertekenen met de gekozen sleutel aan', async () => {
    const fingerprint = '0123456789ABCDEF0123456789ABCDEF01234567';

    backend.gpgKeys.mockResolvedValue([
      { fingerprint: 'F'.repeat(40), user: 'Old <old@example.org>', created: new Date(), expires: new Date(), expired: true },
      { fingerprint, user: 'Jan <jan@example.org>', created: new Date(), expires: new Date(0), expired: false },
    ]);
    backend.planSigning.mockResolvedValue(
      signingPlan({
        changes: [
          { key: 'gpg.format', old: '', new: 'openpgp' },
          { key: 'user.signingkey', old: '', new: fingerprint },
          { key: 'commit.gpgsign', old: '', new: 'true' },
        ],
      }),
    );
    const { root, fixture } = await render();

    expect(backend.gpgKeys).not.toHaveBeenCalled();

    button(root, 'Find my keys')?.click();
    await vi.waitFor(() => expect(backend.gpgKeys).toHaveBeenCalledWith('openpgp'));
    await vi.waitFor(() => expect(root.textContent).toContain('Jan <jan@example.org> · 01234567'));
    expect(root.textContent).toContain('(expired)');

    // De eerste sleutel die niet verlopen is, staat gekozen.
    const turnOn = [...root.querySelectorAll<HTMLButtonElement>('button')].filter((b) => b.textContent?.trim() === 'Turn on signing…');

    expect(turnOn).toHaveLength(2);
    turnOn[1]?.click();
    await vi.waitFor(() =>
      expect(backend.planSigning).toHaveBeenCalledWith(
        REPOSITORY.root,
        expect.objectContaining({ action: SigningAction.SigningEnableGPG, scope: SigningScope.SigningLocal, key: fingerprint, format: 'openpgp' }),
      ),
    );
    await vi.waitFor(() => expect(root.querySelector('.plan')).not.toBeNull());
    await fixture.whenStable();
    expect(root.querySelector('.plan')?.textContent).toContain('Turn on signing with a GPG or X.509 key');
    expect(root.querySelector('.plan')?.textContent).toContain(`→ ${fingerprint}`);
  });

  it('zoekt voor X.509 bij gpgsm, en zegt het als er geen sleutel is', async () => {
    const { root } = await render();
    const select = root.querySelectorAll<HTMLSelectElement>('select')[1];

    select.value = 'x509';
    select.dispatchEvent(new Event('change'));
    button(root, 'Find my keys')?.click();

    await vi.waitFor(() => expect(backend.gpgKeys).toHaveBeenCalledWith('x509'));
    await vi.waitFor(() => expect(root.textContent).toContain('No secret keys found for gpgsm.'));
  });

  it('zet de sleutel waarmee je ondertekent als signing key bij de forge, na een klik', async () => {
    backend.signing.mockResolvedValue(sshSigningInfo());
    backend.signingKeySupport.mockResolvedValue({ supported: true, host: 'git.example.org', hasToken: true, page: 'https://git.example.org/user/settings/keys' });
    backend.addSigningKey.mockResolvedValue({ host: 'git.example.org', existing: false, page: 'https://git.example.org/user/settings/keys' });
    const { root } = await render();

    expect(backend.addSigningKey).not.toHaveBeenCalled();
    expect(root.textContent).toContain('git.example.org shows your commits as verified');
    button(root, 'Add id_ed25519 to git.example.org')?.click();

    await vi.waitFor(() => expect(backend.addSigningKey).toHaveBeenCalledWith(REPOSITORY.root, 'id_ed25519'));
    await vi.waitFor(() => expect(lastSuccessText()).toContain('Added id_ed25519 to git.example.org (https://git.example.org/user/settings/keys) as a signing key.'));
  });

  it('zegt het als de forge de sleutel al kent, en wijst naar de tokens zonder token', async () => {
    backend.signing.mockResolvedValue(sshSigningInfo());
    backend.signingKeySupport.mockResolvedValue({ supported: true, host: 'git.example.org', hasToken: true, page: '' });
    backend.addSigningKey.mockResolvedValue({ host: 'git.example.org', existing: true, page: '' });
    const { root } = await render();

    button(root, 'Add id_ed25519 to git.example.org')?.click();
    await vi.waitFor(() => expect(lastSuccessText()).toContain('git.example.org already has this key.'));
  });

  it('biedt het zetten van de sleutel niet aan zonder token, en niet zonder forge', async () => {
    backend.signing.mockResolvedValue(sshSigningInfo());
    backend.signingKeySupport.mockResolvedValue({ supported: true, host: 'git.example.org', hasToken: false, page: '' });
    const first = await render();

    expect(button(first.root, 'Add id_ed25519 to git.example.org')).toBeUndefined();
    expect(first.root.textContent).toContain('add a token for git.example.org under Forge tokens');
  });

  it('waarschuwt als de sleutel om mee te ondertekenen weg is', async () => {
    backend.signing.mockResolvedValue(sshSigningInfo({ keyName: '', keyFingerprint: '', keyProblem: 'missing' }));
    const { root } = await render();

    expect(root.querySelector('.notice--danger')?.textContent).toContain('The signing key no longer exists, so every commit fails.');
    expect(root.textContent).not.toContain('Set up verification');
  });

  it('toont een fout van de backend', async () => {
    backend.planSigning.mockRejectedValue(new AppError('signing_gpg', ''));
    const { root } = await render();

    button(root, 'Turn on signing…')?.click();
    await vi.waitFor(() => expect(root.querySelector('.error')?.textContent).toContain('Commits are signed with GPG here.'));
  });

  it('legt de fouten bij ondertekend committen uit', () => {
    expect(describeError(new AppError('signing_passphrase', ''))).toContain('passphrase of your SSH key');
    expect(describeError(new AppError('signing_program', ''))).toContain('ssh-keygen');
    expect(describeError(new AppError('signing_key_missing', ''))).toContain('no longer exists');
    expect(describeError(new AppError('signing_failed', ''))).toContain('could not sign');
  });

  it('vat het ondertekenen samen voor de tegel boven Credentials', () => {
    expect(signingState(signingInfo())).toEqual({ on: false, detail: 'commits are not signed' });
    expect(signingState(sshSigningInfo({ keyName: 'id_ed25519' })).on).toBe(true);
    expect(signingState(sshSigningInfo({ keyName: 'id_ed25519' })).detail).toMatch(/^id_ed25519 · /);
    expect(signingState(signingInfo({ method: SigningMethod.SigningGPG, effective: signingConfig({ format: 'x509' }) })).detail).toMatch(/^X\.509 · /);
  });
});
