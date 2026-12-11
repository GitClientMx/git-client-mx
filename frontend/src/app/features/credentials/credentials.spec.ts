import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { SyncStore } from '../../core/state/sync-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { IdentityScope, LoginProblem } from '../../core/wails/backend';
import { describeError, remoteHost } from '../../core/wails/error-messages';
import { createFakeBackend, FakeBackend, identityInfo, login, logins, operation, provideFakeBackend, REPOSITORY, sshKey, sshKeys } from '../../testing/fake-backend';
import { AuthRetry } from './auth-retry';
import { CredentialTiles } from './credential-tiles';
import { loginUser, validEmail } from './credential-text';
import { IdentityFix } from './identity-fix';
import { IdentitySettings } from './identity-settings';
import { LoginSettings } from './login-settings';
import { freeName, validKeyName } from './ssh-key-dialog';
import { keyTypeLabel, SshKeySettings } from './ssh-key-settings';

function button(root: ParentNode, label: string): HTMLButtonElement | undefined {

  return [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === label);
}

function overlay(): HTMLElement {

  return document.querySelector('.cdk-overlay-container') as HTMLElement;
}

function setValue(input: HTMLInputElement | null | undefined, value: string): void {

  if (input) {
    input.value = value;
    input.dispatchEvent(new Event('input'));
  }
}

describe('credentials', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend), provideRouter([])] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  describe('hulpfuncties', () => {
    it('haalt de host uit een URL of uit gebruiker@host', () => {
      expect(remoteHost('https://jan@github.com/team/repo.git/')).toBe('github.com');
      expect(remoteHost('http://192.168.1.33:3000/jan/repo.git')).toBe('192.168.1.33:3000');
      expect(remoteHost('git@codeberg.org')).toBe('codeberg.org');
      expect(remoteHost('ssh://git@example.invalid:2222/repo.git')).toBe('example.invalid:2222');
    });

    it('meldt een geweigerde login met de host, en bij SSH de sleutel', () => {
      expect(describeError(new AppError('auth_failed', '', { remote: 'https://github.com/team/repo.git/' }))).toContain('github.com did not accept your login');
      expect(describeError(new AppError('auth_failed', '', { remote: 'git@github.com' }))).toContain('github.com did not accept your SSH key');
      expect(describeError(new AppError('auth_failed', ''))).toBe('The remote did not accept your login.');
    });

    it('says there is no login, not that it was refused, when git found none to try', () => {
      const none = new AppError('auth_failed', "fatal: could not read Username for 'https://github.com': terminal prompts disabled", { remote: 'https://github.com' });
      const wrong = new AppError('auth_failed', "fatal: Authentication failed for 'https://github.com/team/repo.git/'", { remote: 'https://github.com/team/repo.git/' });

      expect(describeError(none)).toBe('There is no saved login for github.com, or signing in was not finished. Try again and sign in when git asks.');
      expect(describeError(wrong)).toContain('github.com did not accept your login');
    });

    it('neemt de remote over uit een Wails-fout', () => {
      const error = toAppError(new Error('x', { cause: { code: 'auth_failed', detail: 'fatal: …', remote: 'https://github.com' } }));

      expect(error.code).toBe('auth_failed');
      expect(error.remote).toBe('https://github.com');
      expect(toAppError(new Error('x', { cause: { code: 'git_failed' } })).remote).toBe('');
    });

    it('controleert e-mailadressen en sleutelnamen zoals de backend', () => {
      expect(validEmail('jan@example.invalid')).toBe(true);
      expect(validEmail(' jan@example.invalid ')).toBe(true);
      expect(validEmail('jan')).toBe(false);
      expect(validEmail('jan de vries@example.invalid')).toBe(false);
      expect(validEmail('<jan@example.invalid>')).toBe(false);

      expect(validKeyName('id_ed25519')).toBe(true);
      expect(validKeyName('github.com')).toBe(true);
      expect(validKeyName('../id')).toBe(false);
      expect(validKeyName('.verborgen')).toBe(false);
      expect(validKeyName('sleutel.pub')).toBe(false);
      expect(validKeyName('sleutel.')).toBe(false);

      // Apparaten van Windows, ook met extensie; namen die er alleen op lijken mogen wel.
      for (const device of ['NUL', 'nul', 'CON', 'aux.key', 'COM1', 'lpt9.pub', 'prn']) {
        expect(validKeyName(device), device).toBe(false);
      }

      for (const name of ['console', 'nullable', 'com10', 'auxiliary']) {
        expect(validKeyName(name), name).toBe(true);
      }
    });

    it('stelt een vrije naam voor', () => {
      expect(freeName([])).toBe('id_ed25519');
      expect(freeName(['id_ed25519', 'id_ed25519_2'])).toBe('id_ed25519_3');
    });

    it('beschrijft sleuteltypes en logins in woorden', () => {
      expect(keyTypeLabel({ type: 'ssh-ed25519', bits: 0 })).toBe('Ed25519');
      expect(keyTypeLabel({ type: 'ssh-rsa', bits: 4096 })).toBe('RSA 4096');
      expect(keyTypeLabel({ type: 'ecdsa-sha2-nistp256', bits: 256 })).toBe('ECDSA 256');
      expect(keyTypeLabel({ type: 'sk-ssh-ed25519@openssh.com', bits: 0 })).toBe('Ed25519 (security key)');

      expect(loginUser(login())).toBe('jan');
      expect(loginUser(login({ username: 'OAUTH_USER', oauth: true }))).toBe('Signed in with the browser');
      expect(loginUser(login({ username: '', oauth: true }))).toBe('Signed in with the browser');
      expect(loginUser(login({ oauth: true }))).toBe('jan, signed in with the browser');
    });
  });

  describe('IdentitySettings', () => {
    async function render(): Promise<HTMLElement> {

      const fixture = TestBed.createComponent(IdentitySettings);
      const root = fixture.nativeElement as HTMLElement;

      await vi.waitFor(() => expect(root.querySelector('form')).not.toBeNull());
      await fixture.whenStable();

      return root;
    }

    it('bewaart een andere globale naam', async () => {
      const root = await render();
      const save = button(root, 'Save');

      expect(root.querySelector<HTMLInputElement>('input')?.value).toBe('Jan');
      expect(save?.disabled).toBe(true);

      setValue(root.querySelector<HTMLInputElement>('input'), 'Jan de Vries');
      await vi.waitFor(() => expect(save?.disabled).toBe(false));
      save?.click();

      await vi.waitFor(() => expect(backend.setIdentity).toHaveBeenCalledWith('', IdentityScope.IdentityGlobal, 'Jan de Vries', 'jan@example.invalid'));
    });

    it('waarschuwt zonder naam en weigert een adres zonder @', async () => {
      backend.identity.mockResolvedValue(identityInfo({ global: { name: '', email: '' }, effective: { name: '', email: '' }, nameScope: '', emailScope: '' }));
      const root = await render();

      expect(root.querySelector('.notice')?.textContent).toContain('committing fails');

      const [name, email] = root.querySelectorAll<HTMLInputElement>('input');

      setValue(name, 'Jan');
      setValue(email, 'jan');
      await vi.waitFor(() => expect(email.getAttribute('aria-invalid')).toBe('true'));
      expect(button(root, 'Save')?.disabled).toBe(true);
    });

    it('zet een eigen identiteit in de repository, en haalt hem weer weg', async () => {
      await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
      const root = await render();

      expect(backend.identity).toHaveBeenLastCalledWith(REPOSITORY.root);
      expect(root.textContent).toContain('from your global git config');

      root.querySelector<HTMLInputElement>('input[type="checkbox"]')?.click();
      await vi.waitFor(() => expect(root.querySelector('form[aria-label="Identity in this repository"]')).not.toBeNull());

      const local = root.querySelector('form[aria-label="Identity in this repository"]') as HTMLElement;
      const [, email] = local.querySelectorAll<HTMLInputElement>('input');

      setValue(email, 'jan@werk.invalid');
      await vi.waitFor(() => expect(button(local, 'Save')?.disabled).toBe(false));
      button(local, 'Save')?.click();
      await vi.waitFor(() => expect(backend.setIdentity).toHaveBeenCalledWith(REPOSITORY.root, IdentityScope.IdentityLocal, 'Jan', 'jan@werk.invalid'));

      // Met een eigen identiteit: uitvinken haalt hem weg.
      const own = { name: 'Jan', email: 'jan@werk.invalid' };

      backend.identity.mockResolvedValue(identityInfo({ local: own, effective: own, nameScope: 'local', emailScope: 'local' }));
      const again = await render();

      expect(again.textContent).toContain('from the config of this repository');
      again.querySelector<HTMLInputElement>('input[type="checkbox"]')?.click();
      await vi.waitFor(() => expect(backend.setIdentity).toHaveBeenCalledWith(REPOSITORY.root, IdentityScope.IdentityLocal, '', ''));
    });
  });

  describe('LoginSettings', () => {
    async function render(): Promise<HTMLElement> {

      const fixture = TestBed.createComponent(LoginSettings);
      const root = fixture.nativeElement as HTMLElement;

      await vi.waitFor(() => expect(root.querySelector('.head')).not.toBeNull());
      await fixture.whenStable();

      return root;
    }

    it('toont de logins en verwijdert er een na bevestiging', async () => {
      const root = await render();
      const items = root.querySelectorAll('.list__item');

      expect(items.length).toBe(2);
      expect(items[0].textContent).toContain('https://github.com');
      expect(items[0].textContent).toContain('jan');
      expect(items[1].textContent).toContain('Signed in with the browser');
      expect(root.textContent).toContain('Git Credential Manager keeps them in Windows Credential Manager');

      root.querySelector<HTMLButtonElement>('[aria-label="Remove login for https://github.com"]')?.click();
      await vi.waitFor(() => expect(button(overlay(), 'Remove')).toBeDefined());
      button(overlay(), 'Remove')?.click();

      await vi.waitFor(() => expect(backend.removeLogin).toHaveBeenCalledWith('git:https://github.com'));
      expect(backend.logins).toHaveBeenCalledTimes(2);
    });

    it('legt uit waarom de lijst er niet is', async () => {
      backend.logins.mockResolvedValue(logins({ helpers: [], manager: false, problem: LoginProblem.LoginProblemNoHelper, logins: [] }));
      const root = await render();

      expect(root.querySelector('.notice')?.textContent).toContain('git config --global credential.helper manager');
      expect(root.querySelector('.list')).toBeNull();
    });

    it('waarschuwt bij een git zonder de beveiligingsfixes voor logins', async () => {
      expect((await render()).querySelector('.notice--danger')).toBeNull();

      backend.logins.mockResolvedValue(logins({ gitVersion: '2.45.1.windows.1', outdated: true }));
      const root = await render();

      expect(root.querySelector('.notice--danger')?.textContent).toContain('Your git (2.45.1.windows.1) is missing security fixes');
      expect(root.querySelectorAll('.list__item').length).toBe(2);
    });

    it('bewaart een token uit de dialoog', async () => {
      const root = await render();

      button(root, 'Add login…')?.click();
      await vi.waitFor(() => expect(overlay().querySelector('form')).not.toBeNull());

      const [address, user, secret] = overlay().querySelectorAll<HTMLInputElement>('input');

      setValue(address, 'codeberg.org');
      setValue(secret, 'token');
      // Met een token is de gebruikersnaam nodig.
      await vi.waitFor(() => expect(button(overlay(), 'Save')?.disabled).toBe(true));
      setValue(user, 'jan');
      await vi.waitFor(() => expect(button(overlay(), 'Save')?.disabled).toBe(false));
      button(overlay(), 'Save')?.click();

      await vi.waitFor(() => expect(backend.saveLogin).toHaveBeenCalledWith('codeberg.org', 'jan', 'token'));
      await vi.waitFor(() => expect(overlay().querySelector('form')).toBeNull());
      await vi.waitFor(() => expect(backend.logins).toHaveBeenCalledTimes(2));
    });

    it('meldt aan zonder wachtwoord, en meldt annuleren in de dialoog', async () => {
      backend.signIn.mockReturnValueOnce(operation('', new AppError('aborted', '')));
      const root = await render();

      button(root, 'Add login…')?.click();
      await vi.waitFor(() => expect(overlay().querySelector('form')).not.toBeNull());
      setValue(overlay().querySelector<HTMLInputElement>('input'), 'https://github.com');
      await vi.waitFor(() => expect(button(overlay(), 'Sign in')?.disabled).toBe(false));
      expect(overlay().textContent).toContain('Git Credential Manager signs you in');

      button(overlay(), 'Sign in')?.click();
      await vi.waitFor(() => expect(overlay().querySelector('[role="alert"]')?.textContent).toContain('canceled'));
      expect(backend.signIn).toHaveBeenCalledWith('https://github.com', '');

      button(overlay(), 'Sign in')?.click();
      await vi.waitFor(() => expect(overlay().querySelector('form')).toBeNull());
      expect(backend.signIn).toHaveBeenCalledTimes(2);
    });
  });

  describe('SshKeySettings', () => {
    async function render(): Promise<HTMLElement> {

      const fixture = TestBed.createComponent(SshKeySettings);
      const root = fixture.nativeElement as HTMLElement;

      await vi.waitFor(() => expect(root.querySelector('.head')).not.toBeNull());
      await fixture.whenStable();

      return root;
    }

    it('toont de sleutels met waarvoor ze dienen', async () => {
      backend.sshKeys.mockResolvedValue(
        sshKeys([
          sshKey({ encrypted: true }),
          sshKey({ name: 'codeberg', default: false, hosts: ['codeberg.org'] }),
          sshKey({ name: 'los', default: false, hasPrivate: false }),
        ]),
      );
      const root = await render();
      const items = root.querySelectorAll('.list__item');

      expect(items.length).toBe(3);
      expect(items[0].textContent).toContain('passphrase');
      expect(items[0].textContent).toContain('ssh tries it for every host');
      expect(items[1].textContent).toContain('For codeberg.org');
      expect(items[2].querySelector('.list__warning')?.textContent).toContain('private key is missing');
    });

    it('maakt een sleutel met het e-mailadres als commentaar', async () => {
      const root = await render();

      button(root, 'New key…')?.click();
      await vi.waitFor(() => expect(overlay().querySelector('form')).not.toBeNull());

      const [name, comment, passphrase] = overlay().querySelectorAll<HTMLInputElement>('input');

      expect(name.value).toBe('id_ed25519_2');
      expect(comment.value).toBe('jan@example.invalid');

      setValue(passphrase, 'geheim');
      await vi.waitFor(() => expect(overlay().querySelectorAll('input').length).toBe(4));
      expect(button(overlay(), 'Create')?.disabled).toBe(true);
      setValue(overlay().querySelectorAll<HTMLInputElement>('input')[3], 'geheim');
      await vi.waitFor(() => expect(button(overlay(), 'Create')?.disabled).toBe(false));
      button(overlay(), 'Create')?.click();

      await vi.waitFor(() => expect(backend.generateSshKey).toHaveBeenCalledWith('id_ed25519_2', 'jan@example.invalid', 'geheim'));
      await vi.waitFor(() => expect(overlay().textContent).toContain('Key created'));
      expect(overlay().textContent).toContain('IdentityFile ~/.ssh/id_ed25519_2');

      button(overlay(), 'Done')?.click();
      await vi.waitFor(() => expect(backend.sshKeys).toHaveBeenCalledTimes(2));
    });

    it('zet een sleutel na bevestiging in de prullenbak', async () => {
      const root = await render();

      root.querySelector<HTMLButtonElement>('[aria-label="Remove id_ed25519"]')?.click();
      await vi.waitFor(() => expect(button(overlay(), 'Move to Recycle Bin')).toBeDefined());
      button(overlay(), 'Move to Recycle Bin')?.click();

      await vi.waitFor(() => expect(backend.removeSshKey).toHaveBeenCalledWith('id_ed25519'));
    });
  });

  describe('AuthRetry', () => {
    @Component({
      imports: [AuthRetry],
      template: '<app-auth-retry [error]="error()" />',
    })
    class Host {

      readonly error = signal<AppError | null>(null);
    }

    function render(error: AppError): HTMLElement {

      const fixture = TestBed.createComponent(Host);

      fixture.componentInstance.error.set(error);
      fixture.detectChanges();

      return fixture.nativeElement as HTMLElement;
    }

    it('vergeet bij HTTPS de login en probeert opnieuw', async () => {
      const retry = vi.spyOn(TestBed.inject(SyncStore), 'retry').mockResolvedValue();
      const root = render(new AppError('auth_failed', 'fatal: Authentication failed', { remote: 'https://github.com/team/repo.git/' }));

      button(root, 'Sign in again')?.click();
      await vi.waitFor(() => expect(overlay().textContent).toContain('The app forgets the saved login (jan)'));
      button(overlay(), 'Sign in again')?.click();

      await vi.waitFor(() => expect(retry).toHaveBeenCalled());
      expect(backend.forgetLogin).toHaveBeenCalledWith('https://github.com/team/repo.git/');
    });

    it('noemt de login ook als hoofdletters en poort in de remote anders zijn', async () => {
      const root = render(new AppError('auth_failed', '', { remote: 'https://JAN@GitHub.com:443/team/repo.git/' }));

      button(root, 'Sign in again')?.click();
      await vi.waitFor(() => expect(overlay().textContent).toContain('Sign in to github.com again?'));
      expect(overlay().textContent).toContain('The app forgets the saved login (jan)');
    });

    it('stuurt bij SSH naar de sleutels', () => {
      const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
      const root = render(new AppError('auth_failed', '', { remote: 'git@github.com' }));

      expect(button(root, 'Sign in again')).toBeUndefined();
      button(root, 'SSH keys')?.click();

      expect(navigate).toHaveBeenCalledWith(['/settings'], { queryParams: { section: 'ssh-keys' } });
    });

    it('is er niet bij een andere fout', () => {
      expect(render(new AppError('git_failed', '')).querySelector('button')).toBeNull();
    });
  });

  describe('IdentityFix', () => {
    @Component({
      imports: [IdentityFix],
      template: '<app-identity-fix [error]="error()" (saved)="saved = true" />',
    })
    class Host {

      readonly error = signal<AppError | null>(new AppError('no_identity', ''));
      saved = false;
    }

    it('vult naam en adres in, alleen voor deze repository', async () => {
      await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
      backend.identity.mockResolvedValue(identityInfo({ global: { name: '', email: '' }, effective: { name: '', email: '' } }));
      const fixture = TestBed.createComponent(Host);

      fixture.detectChanges();
      button(fixture.nativeElement as HTMLElement, 'Set name and email')?.click();
      await vi.waitFor(() => expect(overlay().querySelector('form')).not.toBeNull());

      const [name, email, , onlyHere] = overlay().querySelectorAll<HTMLInputElement>('input');

      setValue(name, 'Jan');
      setValue(email, 'jan@werk.invalid');
      onlyHere.click();
      await vi.waitFor(() => expect(button(overlay(), 'Save')?.disabled).toBe(false));
      button(overlay(), 'Save')?.click();

      await vi.waitFor(() => expect(fixture.componentInstance.saved).toBe(true));
      expect(backend.setIdentity).toHaveBeenCalledWith(REPOSITORY.root, IdentityScope.IdentityLocal, 'Jan', 'jan@werk.invalid');
    });
  });

  describe('CredentialTiles', () => {
    it('toont per kaart hoe het ervoor staat en springt erheen', async () => {

      const fixture = TestBed.createComponent(CredentialTiles);
      const root = fixture.nativeElement as HTMLElement;
      const jumps: string[] = [];
      fixture.componentInstance.jump.subscribe((id) => jumps.push(id));
      await fixture.whenStable();
      expect([...root.querySelectorAll('.tile__number')].map((n) => n.textContent?.trim())).toEqual(['…', '…', '…', '…']);

      fixture.componentRef.setInput('logins', 1);
      fixture.componentRef.setInput('keys', 3);
      fixture.componentRef.setInput('forges', { withToken: 2, total: 3 });
      fixture.componentRef.setInput('signing', { on: true, detail: 'id_ed25519 · all repositories' });
      await fixture.whenStable();

      const tiles = [...root.querySelectorAll<HTMLButtonElement>('.tile')];
      expect(tiles.map((tile) => [...tile.querySelectorAll('span')].map((span) => span.textContent?.trim()).join(' '))).toEqual([
        '1 HTTPS login',
        '3 SSH keys',
        '2 of 3 forges with a token',
        'Signing on id_ed25519 · all repositories',
      ]);
      expect(root.querySelector('.tile__state--on')).not.toBeNull();

      tiles.forEach((tile) => tile.click());
      expect(jumps).toEqual(['credentials', 'ssh-keys', 'forges', 'signing']);
    });
  });
});
