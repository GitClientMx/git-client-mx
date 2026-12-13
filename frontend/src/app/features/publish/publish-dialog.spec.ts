import { Dialog } from '@angular/cdk/dialog';
import { ApplicationRef } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { AppError } from '../../core/wails/app-error';
import { ForgeRepository, LinkResult, PublishResult } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend } from '../../testing/fake-backend';
import { publishConfirmation, publishNameError, publishRepository, suggestedName } from './publish-dialog';

const HOSTS = [
  { host: 'github.com', kind: 'github', supported: true, ownerName: 'organization', note: '' },
  { host: 'git.example.org', kind: '', supported: false, ownerName: '', note: 'The app does not know what kind of forge this is.' },
];

const OWNERS = [
  { path: 'me', group: false },
  { path: 'team', group: true },
];

function result(overrides: Partial<PublishResult> = {}): PublishResult {

  return {
    name: 'me/app',
    url: 'https://github.com/me/app',
    remoteUrl: 'https://github.com/me/app.git',
    private: true,
    branch: 'main',
    created: true,
    remoteSet: true,
    pushed: true,
    pushError: '',
    added: [],
    skipped: [],
    ...overrides,
  };
}

describe('PublishDialog', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    backend.publishHosts.mockResolvedValue(HOSTS);
    backend.publishOwners.mockResolvedValue(OWNERS);
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  /** Opent de dialoog; het resultaat zit in een object, anders wacht `await` tot hij sluit. */
  async function open(): Promise<{ closed: Promise<PublishResult | LinkResult | null> }> {

    const closed = publishRepository(TestBed.inject(Dialog), { root: 'C:\\code\\my app', name: 'my app', branch: 'main' });

    await vi.waitFor(() => expect(dialog()).not.toBeNull());
    await vi.waitFor(() => expect(dialog()?.querySelector('select')).not.toBeNull());
    await settle();

    return { closed };
  }

  function settle(): Promise<void> {

    return TestBed.inject(ApplicationRef).whenStable();
  }

  function dialog(): HTMLElement | null {

    return document.querySelector<HTMLElement>('.publish');
  }

  function text(root: ParentNode = document.body): string {

    return root.textContent?.replace(/\s+/g, ' ') ?? '';
  }

  function button(label: string): HTMLButtonElement | undefined {

    return [...document.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === label);
  }

  async function type(selector: string, value: string): Promise<void> {

    const field = dialog()!.querySelector<HTMLInputElement | HTMLTextAreaElement>(selector)!;

    field.value = value;
    field.dispatchEvent(new Event('input'));
    await settle();
  }

  async function choose(index: number, value: string): Promise<void> {

    const select = dialog()!.querySelectorAll<HTMLSelectElement>('select')[index];

    select.value = value;
    select.dispatchEvent(new Event('change'));
    await settle();
  }

  async function pressPublish(): Promise<void> {

    (dialog() as HTMLFormElement).requestSubmit();
    await vi.waitFor(() => expect(document.querySelector('app-confirm-dialog .dialog__title')).not.toBeNull());
    await settle();
  }

  function repository(name: string): ForgeRepository {

    return { name, description: '', private: true, fork: false, archived: false, cloneUrl: `https://github.com/${name}.git`, sshUrl: '', updated: new Date(0) };
  }

  it('koppelt een bestaande repository: kiest die met de naam van de map en zet alleen origin', async () => {
    backend.forgeRepositories.mockResolvedValue([repository('me/other'), repository('me/my-app')]);
    backend.linkRepository.mockResolvedValue({ name: 'me/my-app', remoteUrl: 'https://github.com/me/my-app.git', fetched: true, fetchError: '', canPush: false, branch: 'main' });
    const { closed } = await open();

    button('Existing repository')!.click();
    await vi.waitFor(() => expect(backend.forgeRepositories).toHaveBeenCalledWith('github.com'));
    await settle();

    expect(text(dialog()!)).toContain('Nothing is created on github.com and nothing is pushed.');
    expect(button('Link…')!.disabled).toBe(false);

    button('Link…')!.click();

    await vi.waitFor(() => expect(text(dialog()!)).toContain('origin is set to https://github.com/me/my-app.git'));
    expect(backend.linkRepository).toHaveBeenCalledWith('C:\\code\\my app', 'github.com', 'me/my-app');
    expect(backend.publishRepository).not.toHaveBeenCalled();
    expect(text(dialog()!)).toContain('The branches of me/my-app are fetched.');

    button('Close')!.click();
    await expect(closed).resolves.toMatchObject({ name: 'me/my-app', fetched: true });
  });

  it('biedt een push aan als de gekoppelde forge-repository leeg is, en pusht pas na een klik', async () => {
    backend.forgeRepositories.mockResolvedValue([repository('me/my-app')]);
    backend.linkRepository.mockResolvedValue({ name: 'me/my-app', remoteUrl: 'https://github.com/me/my-app.git', fetched: true, fetchError: '', canPush: true, branch: 'main' });
    backend.push.mockReturnValue({ result: Promise.resolve(), cancel: () => undefined });
    await open();

    button('Existing repository')!.click();
    await vi.waitFor(() => expect(button('Link…')!.disabled).toBe(false));
    button('Link…')!.click();

    await vi.waitFor(() => expect(button('Push main')).toBeDefined());
    expect(text(dialog()!)).toContain('me/my-app is still empty');
    expect(backend.push).not.toHaveBeenCalled();

    button('Push main')!.click();

    await vi.waitFor(() => expect(text(dialog()!)).toContain('Pushed main to me/my-app.'));
    expect(backend.push).toHaveBeenCalledWith('C:\\code\\my app');
    expect(button('Push main')).toBeUndefined();
  });

  it('toont de fout van de push en laat de knop staan om opnieuw te proberen', async () => {
    backend.forgeRepositories.mockResolvedValue([repository('me/my-app')]);
    backend.linkRepository.mockResolvedValue({ name: 'me/my-app', remoteUrl: 'https://github.com/me/my-app.git', fetched: true, fetchError: '', canPush: true, branch: 'main' });
    backend.push.mockImplementation(() => ({ result: Promise.reject(new AppError('invalid_argument', 'nope')), cancel: () => undefined }));
    await open();

    button('Existing repository')!.click();
    await vi.waitFor(() => expect(button('Link…')!.disabled).toBe(false));
    button('Link…')!.click();
    await vi.waitFor(() => expect(button('Push main')).toBeDefined());
    button('Push main')!.click();

    await vi.waitFor(() => expect(dialog()!.querySelector('[role="alert"]')).not.toBeNull());
    expect(button('Push main')!.disabled).toBe(false);
  });

  it('zegt dat origin staat als het ophalen na het koppelen mislukte', async () => {
    backend.forgeRepositories.mockResolvedValue([repository('me/my-app')]);
    backend.linkRepository.mockResolvedValue({ name: 'me/my-app', remoteUrl: 'https://github.com/me/my-app.git', fetched: false, fetchError: 'auth_failed', canPush: false, branch: 'main' });
    await open();

    button('Existing repository')!.click();
    await vi.waitFor(() => expect(button('Link…')!.disabled).toBe(false));
    button('Link…')!.click();

    await vi.waitFor(() => expect(text(dialog()!)).toContain('The branches could not be fetched yet: auth_failed'));
    expect(text(dialog()!)).toContain('origin is set, so you can fix the cause and fetch again.');
  });

  it('toont de reden als koppelen mislukt en laat de keuze staan', async () => {
    backend.forgeRepositories.mockResolvedValue([repository('me/my-app')]);
    backend.linkRepository.mockRejectedValue(new AppError('invalid_argument', 'this repository already has a remote'));
    await open();

    button('Existing repository')!.click();
    await vi.waitFor(() => expect(button('Link…')!.disabled).toBe(false));
    button('Link…')!.click();

    await vi.waitFor(() => expect(dialog()!.querySelector('[role="alert"]')).not.toBeNull());
    expect(button('Link…')).toBeDefined();
  });

  it('toont de hosts met een token, de eigenaren van de gekozen host en de naam van de map', async () => {
    await open();

    const hosts = [...dialog()!.querySelectorAll('select')[0].options];

    expect(hosts.map((option) => option.value)).toEqual(['github.com', 'git.example.org']);
    // Een host die de app niet kent, is te zien maar niet te kiezen.
    expect(hosts[1].disabled).toBe(true);
    expect(backend.publishOwners).toHaveBeenCalledWith('github.com');
    expect([...dialog()!.querySelectorAll('select')[1].options].map((option) => option.textContent?.trim())).toEqual(['me (you)', 'team (organization)']);
    expect(dialog()!.querySelector<HTMLInputElement>('input')!.value).toBe('my-app');
    expect(dialog()!.querySelector<HTMLInputElement>('input[type="checkbox"]')!.checked).toBe(true);
  });

  it('vraagt eerst een bevestiging die zegt wat er gebeurt en waar, en stuurt dan pas naar de forge', async () => {
    backend.publishRepository.mockResolvedValue(result({ name: 'team/app' }));
    const { closed } = await open();

    await choose(1, 'team');
    await type('textarea', '  My app  ');
    await pressPublish();

    expect(backend.publishRepository).not.toHaveBeenCalled();
    expect(text(document.querySelector('app-confirm-dialog')!)).toContain('private repository');
    expect(text(document.querySelector('app-confirm-dialog')!)).toContain('team/my-app on github.com');
    expect(text(document.querySelector('app-confirm-dialog')!)).toContain('main is pushed');

    button('Create and push')!.click();

    await vi.waitFor(() => expect(text(dialog()!)).toContain('Published main to team/app (private).'));
    expect(backend.publishRepository).toHaveBeenCalledWith('C:\\code\\my app', {
      host: 'github.com',
      owner: 'team',
      name: 'my-app',
      description: 'My app',
      private: true,
      readme: false,
      gitignore: '',
    });

    button('Close')!.click();
    await expect(closed).resolves.toMatchObject({ name: 'team/app', pushed: true });
  });

  it('zegt in de bevestiging dat de repository publiek wordt', async () => {
    backend.publishRepository.mockResolvedValue(result({ private: false }));
    await open();

    dialog()!.querySelector<HTMLInputElement>('input[type="checkbox"]')!.click();
    await settle();

    expect(text(dialog()!)).toContain('Everyone on the internet will be able to read this repository.');

    await pressPublish();

    expect(text(document.querySelector('app-confirm-dialog')!)).toContain('PUBLIC repository: everyone on the internet can read it');
    expect(text(document.querySelector('app-confirm-dialog')!)).toContain('me/my-app on github.com');
    expect(button('Create public repository')).toBeDefined();

    button('Create public repository')!.click();

    await vi.waitFor(() => expect(backend.publishRepository).toHaveBeenCalledWith('C:\\code\\my app', expect.objectContaining({ private: false })));
  });

  it('stuurt niets als de gebruiker de bevestiging annuleert', async () => {
    await open();
    await pressPublish();

    [...document.querySelectorAll<HTMLButtonElement>('app-confirm-dialog button')].find((b) => b.textContent?.trim() === 'Cancel')!.click();
    await settle();

    expect(backend.publishRepository).not.toHaveBeenCalled();
    expect(dialog()).not.toBeNull();
  });

  it('stuurt de keuze voor een README en een .gitignore mee, noemt ze in de bevestiging en meldt wat er is toegevoegd', async () => {
    backend.publishRepository.mockResolvedValue(result({ added: ['.gitignore'], skipped: ['README.md'] }));
    await open();

    const checkbox = dialog()!.querySelectorAll<HTMLInputElement>('input[type="checkbox"]')[1];
    checkbox.click();
    await choose(2, 'Go');
    await pressPublish();

    expect(text(document.querySelector('app-confirm-dialog')!)).toContain('README.md and .gitignore are added in a commit of their own');

    button('Create and push')!.click();

    await vi.waitFor(() => expect(text(dialog()!)).toContain('Added .gitignore in a commit.'));
    expect(text(dialog()!)).toContain('README.md already existed and was left as it is.');
    expect(backend.publishRepository).toHaveBeenCalledWith('C:\\code\\my app', expect.objectContaining({ readme: true, gitignore: 'Go' }));
  });

  it('zegt dat de .gitignore-sjablonen niet geladen konden worden, en laat de rest werken', async () => {
    backend.starterTemplates.mockRejectedValue(new AppError('invalid_argument', 'templates broke'));
    await open();

    expect(text(dialog()!)).toContain('The .gitignore templates could not be loaded');
    expect([...dialog()!.querySelectorAll('select')[2].options].map((option) => option.value)).toEqual(['']);
    expect(button('Publish…')!.disabled).toBe(false);
  });

  it('vraagt standaard geen README en geen .gitignore', async () => {
    await open();

    expect(dialog()!.querySelectorAll<HTMLInputElement>('input[type="checkbox"]')[1].checked).toBe(false);
    expect(dialog()!.querySelectorAll<HTMLSelectElement>('select')[2].value).toBe('');
    await pressPublish();

    expect(text(document.querySelector('app-confirm-dialog')!)).not.toContain('added in a commit');
  });

  it('zegt dat de lege repository blijft staan als de push mislukte', async () => {
    backend.publishRepository.mockResolvedValue(result({ pushed: false, pushError: 'auth_failed' }));
    await open();
    await pressPublish();

    button('Create and push')!.click();

    await vi.waitFor(() => expect(text(dialog()!)).toContain('was created, but main was not pushed: auth_failed'));
    expect(text(dialog()!)).toContain('The empty repository stays on the forge; the app deleted nothing.');
  });

  it('biedt een nieuwe push aan als de eerste mislukte, en meldt het resultaat daarna', async () => {
    backend.publishRepository.mockResolvedValue(result({ pushed: false, pushError: 'auth_failed' }));
    backend.push.mockReturnValue({ result: Promise.resolve(), cancel: () => undefined });
    await open();
    await pressPublish();

    button('Create and push')!.click();
    await vi.waitFor(() => expect(button('Push main')).toBeDefined());
    button('Push main')!.click();

    await vi.waitFor(() => expect(text(dialog()!)).toContain('Published main to'));
    expect(backend.push).toHaveBeenCalledWith('C:\\code\\my app');
    expect(button('Push main')).toBeUndefined();
  });

  it('biedt geen push aan zolang origin niet gezet is', async () => {
    backend.publishRepository.mockResolvedValue(result({ remoteSet: false, pushed: false, pushError: 'origin could not be set' }));
    await open();
    await pressPublish();

    button('Create and push')!.click();

    await vi.waitFor(() => expect(text(dialog()!)).toContain('origin is not set'));
    expect(button('Push main')).toBeUndefined();
  });

  it('zegt niet dat origin gezet is als dat mislukte', async () => {
    backend.publishRepository.mockResolvedValue(result({ remoteSet: false, pushed: false, pushError: 'origin could not be set' }));
    await open();
    await pressPublish();

    button('Create and push')!.click();

    await vi.waitFor(() => expect(text(dialog()!)).toContain('origin is not set'));
    expect(text(dialog()!)).not.toContain('origin is set');
  });

  it('toont de reden als de forge het weigert, en laat de invoer staan', async () => {
    backend.publishRepository.mockRejectedValue(new AppError('forge_rejected', 'a repository with this name already exists under this owner'));
    await open();
    await type('input', 'taken');
    await pressPublish();

    button('Create and push')!.click();

    await vi.waitFor(() => expect(text(dialog()!)).toContain('a repository with this name already exists under this owner'));
    expect(dialog()!.querySelector<HTMLInputElement>('input')!.value).toBe('taken');
    expect(button('Publish…')!.disabled).toBe(false);
  });

  it('weigert een ongeldige naam voor er iets gebeurt', async () => {
    await open();
    await type('input', 'a b');

    expect(text(dialog()!)).toContain('Use letters, digits, dots, dashes and underscores');
    expect(button('Publish…')!.disabled).toBe(true);
  });

  it('wijst naar Instellingen als er geen host met een token is', async () => {
    backend.publishHosts.mockResolvedValue([]);

    publishRepository(TestBed.inject(Dialog), { root: 'C:\\code\\app', name: 'app', branch: 'main' }).catch(() => undefined);

    await vi.waitFor(() => expect(document.querySelector('.publish')).not.toBeNull());
    await TestBed.inject(ApplicationRef).whenStable();

    expect(text()).toContain('No forge has a token yet.');
  });
});

describe('publish helpers', () => {
  it('maakt van een mapnaam een naam die elke forge aanneemt', () => {
    expect(suggestedName('my app')).toBe('my-app');
    expect(suggestedName('.hidden')).toBe('hidden');
  });

  it('kent de regels voor namen', () => {
    expect(publishNameError('')).toBeNull();
    expect(publishNameError('app-1.x_y')).toBeNull();
    expect(publishNameError('-app')).not.toBeNull();
    expect(publishNameError('app.git')).not.toBeNull();
    expect(publishNameError('a/b')).not.toBeNull();
  });

  it('schrijft de bevestiging met host, eigenaar, naam en zichtbaarheid', () => {
    const privateText = publishConfirmation('codeberg.org', 'me', ' app ', true, 'trunk');

    expect(privateText).toContain('private repository');
    expect(privateText).toContain('me/app on codeberg.org');
    expect(privateText).toContain('trunk is pushed');
    expect(publishConfirmation('codeberg.org', 'me', 'app', false, 'trunk')).toContain('PUBLIC');
  });
});
