import { Dialog } from '@angular/cdk/dialog';
import { ApplicationRef } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Mock } from 'vitest';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { Operation, SyncOperation } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, operation, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { cloneAndOpen } from './clone-dialog';
import { rememberLocation } from './new-repository';

/** Een clone die blijft lopen tot hij afgebroken wordt; dan wijst hij af met `cancelled`, zoals Wails. */
function pendingClone(): { clone: Operation<string>; cancel: Mock<() => void> } {

  let fail: (error: AppError) => void = () => undefined;
  const result = new Promise<string>((_resolve, reject) => {
    fail = reject;
  });
  const cancel = vi.fn(() => fail(new AppError('cancelled', '')));

  return { clone: { result, cancel }, cancel };
}

describe('CloneDialog', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  /** Opent de dialoog; het resultaat zit in een object, anders wacht `await` tot hij sluit. */
  async function open(): Promise<{ opened: Promise<boolean> }> {

    const opened = cloneAndOpen(TestBed.inject(Dialog), TestBed.inject(RepositoryStore));

    await vi.waitFor(() => expect(dialog()).not.toBeNull());
    await settle();

    return { opened };
  }

  function settle(): Promise<void> {

    return TestBed.inject(ApplicationRef).whenStable();
  }

  function dialog<T extends HTMLElement = HTMLElement>(): T | null {

    return document.querySelector<T>('.clone');
  }

  function inputs(): HTMLInputElement[] {

    return [...(dialog()?.querySelectorAll<HTMLInputElement>('input') ?? [])];
  }

  function button(label: string): HTMLButtonElement | undefined {

    return [...(dialog()?.querySelectorAll<HTMLButtonElement>('button') ?? [])].find((b) => b.textContent?.trim() === label);
  }

  async function type(index: number, text: string): Promise<void> {

    const field = inputs()[index];

    field.value = text;
    field.dispatchEvent(new Event('input'));
    await settle();
  }

  async function submit(): Promise<void> {

    dialog<HTMLFormElement>()?.requestSubmit();
    await settle();
  }

  function text(): string {

    return dialog()?.textContent?.replace(/\s+/g, ' ') ?? '';
  }

  it('leidt de mapnaam af uit het adres, kloont, en opent de nieuwe repository als tab', async () => {
    rememberLocation('C:\\code');
    backend.openRepository.mockResolvedValue({ ...REPOSITORY, root: 'C:\\code\\repo', name: 'repo' });

    const { opened } = await open();

    expect(inputs()[1].value).toBe('C:\\code');

    await type(0, 'git@codeberg.org:owner/repo.git');

    expect(inputs()[2].value).toBe('repo');
    expect(text()).toContain('Clones into C:\\code\\repo');

    await submit();

    expect(backend.cloneRepository).toHaveBeenCalledWith('git@codeberg.org:owner/repo.git', 'C:\\code', 'repo', { submodules: true, blobless: false, depth: 0 });
    await expect(opened).resolves.toBe(true);
    expect(backend.openRepository).toHaveBeenCalledWith('C:\\code\\repo');
    expect(TestBed.inject(RepositoryStore).repository()?.root).toBe('C:\\code\\repo');
    expect(dialog()).toBeNull();
  });

  it('kiest een repository uit de lijst van de forge, met de host waar een token voor is', async () => {
    backend.forgeAccounts.mockResolvedValue([{ host: 'git.example.org', kind: 'forgejo', fixed: false, hasToken: true, inRepository: false }]);
    backend.forgeRepositories.mockResolvedValue([
      {
        name: 'team/app',
        description: 'De app',
        private: true,
        fork: false,
        archived: false,
        cloneUrl: 'https://git.example.org/team/app.git',
        sshUrl: 'git@git.example.org:team/app.git',
        updated: new Date(),
      },
      { name: 'team/tools', description: 'Hulpmiddelen', private: false, fork: true, archived: false, cloneUrl: 'https://git.example.org/team/tools.git', sshUrl: '', updated: new Date() },
    ]);
    await open();

    button('Pick from a forge…')?.click();
    await vi.waitFor(() => expect(dialog()?.querySelector<HTMLInputElement>('input[placeholder="github.com"]')?.value).toBe('git.example.org'));

    button('Load my repositories')?.click();
    await vi.waitFor(() => expect(backend.forgeRepositories).toHaveBeenCalledWith('git.example.org'));
    await vi.waitFor(() => expect(text()).toContain('team/tools'));
    expect(text()).toContain('private');
    expect(text()).toContain('fork');

    // Het filter zoekt in naam en omschrijving.
    const filter = dialog()?.querySelector<HTMLInputElement>('input[aria-label="Filter repositories"]');

    expect(filter).not.toBeNull();

    if (filter) {
      filter.value = 'hulp';
      filter.dispatchEvent(new Event('input'));
    }

    await settle();
    expect(text()).toContain('team/tools');
    expect(text()).not.toContain('team/app');

    // Kiezen vult het adres, de naam van de map volgt, en de lijst klapt dicht.
    dialog()?.querySelector<HTMLButtonElement>('.clone__choice')?.click();
    await settle();
    expect(dialog()?.querySelector<HTMLInputElement>('input.mono')?.value).toBe('https://git.example.org/team/tools.git');
    expect(inputs()[2].value).toBe('tools');
    expect(dialog()?.querySelector('.clone__picker')).toBeNull();
  });

  it('kiest het SSH-adres als de gebruiker dat vraagt, en toont waarom de lijst niet te laden was', async () => {
    backend.forgeRepositories.mockRejectedValueOnce(new AppError('forge_no_token', ''));
    await open();

    button('Pick from a forge…')?.click();
    await settle();
    button('Load my repositories')?.click();
    await vi.waitFor(() => expect(dialog()?.querySelector('[role="alert"]')?.textContent).toContain('no login for this forge'));

    backend.forgeRepositories.mockResolvedValueOnce([
      { name: 'team/app', description: '', private: false, fork: false, archived: false, cloneUrl: 'https://github.com/team/app.git', sshUrl: 'git@github.com:team/app.git', updated: new Date() },
    ]);
    button('Load my repositories')?.click();
    await vi.waitFor(() => expect(text()).toContain('team/app'));
    dialog()?.querySelector<HTMLButtonElement>('button[aria-label="Use the SSH address of team/app"]')?.click();
    await settle();

    expect(dialog()?.querySelector<HTMLInputElement>('input.mono')?.value).toBe('git@github.com:team/app.git');
  });

  it('houdt een zelf getypte naam vast, en kiest de map met de mapkiezer', async () => {
    backend.chooseDirectory.mockResolvedValue('D:\\klonen');

    await open();
    await type(0, 'https://example.invalid/owner/repo.git');
    await type(2, 'eigen-naam');
    await type(0, 'https://example.invalid/owner/ander.git');

    expect(inputs()[2].value).toBe('eigen-naam');

    button('Choose…')?.click();
    await vi.waitFor(() => expect(inputs()[1].value).toBe('D:\\klonen'));

    await submit();

    expect(backend.cloneRepository).toHaveBeenCalledWith('https://example.invalid/owner/ander.git', 'D:\\klonen', 'eigen-naam', { submodules: true, blobless: false, depth: 0 });
  });

  it('haalt de submodules mee, tenzij de gebruiker dat uitzet', async () => {
    rememberLocation('C:\\code');

    await open();
    await type(0, 'https://example.invalid/owner/repo.git');

    const submodules = inputs()[3];

    expect(submodules.type).toBe('checkbox');
    expect(submodules.checked).toBe(true);
    expect(text()).toContain('Include submodules');

    submodules.click();
    await submit();

    expect(backend.cloneRepository).toHaveBeenCalledWith('https://example.invalid/owner/repo.git', 'C:\\code', 'repo', { submodules: false, blobless: false, depth: 0 });
  });

  it('biedt een partial en een shallow clone aan, met uitleg wat je daarvoor opgeeft', async () => {
    rememberLocation('C:\\code');

    await open();
    await type(0, 'https://example.invalid/owner/repo.git');

    // Standaard alles: de keuzes voor grote repositories staan uit, en hun uitleg is er nog niet.
    expect(inputs().slice(4).map((input) => input.checked)).toEqual([false, false]);
    expect(text()).toContain('For large repositories');
    expect(text()).not.toContain('contents of files only when you need them');

    inputs()[4].click();
    await settle();
    expect(text()).toContain('contents of files only when you need them');

    inputs()[5].click();
    await settle();
    expect(text()).toContain('Only the last 50 commits of one branch come along');

    await type(6, '10');
    await submit();

    expect(backend.cloneRepository).toHaveBeenCalledWith('https://example.invalid/owner/repo.git', 'C:\\code', 'repo', { submodules: true, blobless: true, depth: 10 });
  });

  it('kloont niet met een diepte die niet kan, en stuurt geen diepte mee als shallow uit staat', async () => {
    rememberLocation('C:\\code');

    await open();
    await type(0, 'https://example.invalid/owner/repo.git');

    inputs()[5].click();
    await settle();
    await type(6, '0');
    expect(text()).toContain('Give a whole number from 1 to 100000.');
    expect(button('Clone')?.disabled).toBe(true);

    await type(6, '25');
    expect(button('Clone')?.disabled).toBe(false);

    // Weer uit: de diepte telt niet meer, ook al staat er een getal.
    inputs()[5].click();
    await settle();
    await submit();

    expect(backend.cloneRepository).toHaveBeenCalledWith('https://example.invalid/owner/repo.git', 'C:\\code', 'repo', { submodules: true, blobless: false, depth: 0 });
  });

  it('kloont niet zonder map, of met een ongeldige naam of adres', async () => {
    await open();
    await type(0, 'https://example.invalid/owner/repo.git');

    // Geen map: niets te raden zonder recente repositories.
    expect(button('Clone')?.disabled).toBe(true);

    await type(1, 'C:\\code');

    expect(button('Clone')?.disabled).toBe(false);

    await type(2, 'a:b');

    expect(text()).toContain('Use a folder name without');
    expect(button('Clone')?.disabled).toBe(true);

    await type(2, 'repo');
    await type(0, '--upload-pack=x');

    expect(text()).toContain('An address cannot start with "-".');
    expect(button('Clone')?.disabled).toBe(true);
    expect(backend.cloneRepository).not.toHaveBeenCalled();
  });

  it('toont de voortgang van git en breekt de clone af', async () => {
    const { clone, cancel } = pendingClone();

    backend.cloneRepository.mockReturnValue(clone);
    rememberLocation('C:\\code');

    await open();
    await type(0, 'https://example.invalid/owner/repo.git');
    await submit();

    expect(text()).toContain('Connecting…');
    expect(button('Cloning…')?.disabled).toBe(true);
    expect(inputs().every((input) => input.disabled)).toBe(true);

    backend.emitSyncProgress({ root: 'C:\\code\\repo', operation: SyncOperation.SyncClone, phase: 'Receiving objects', percent: 40, text: 'Receiving objects: 40% (4/10)' });
    // Voortgang van een fetch in een open repository hoort hier niet.
    backend.emitSyncProgress({ root: REPOSITORY.root, operation: SyncOperation.SyncFetch, phase: 'Anders', percent: 90, text: '' });
    await settle();

    expect(text()).toContain('Receiving objects');
    expect(text()).not.toContain('Anders');
    expect(dialog()?.querySelector('progress')?.getAttribute('value')).toBe('40');

    button('Cancel clone')?.click();
    await settle();

    expect(cancel).toHaveBeenCalled();
    await vi.waitFor(() => expect(text()).toContain('Clone canceled.'));
    // Afbreken is geen fout, en de dialoog blijft open om het opnieuw te proberen.
    expect(dialog()?.querySelector('[role="alert"]')).toBeNull();
    expect(button('Clone')?.disabled).toBe(false);
  });

  it('meldt een map die al bestaat, en laat de dialoog open', async () => {
    backend.cloneRepository.mockReturnValue(operation('', new AppError('destination_exists', 'C:\\code\\repo')));
    rememberLocation('C:\\code');

    await open();
    await type(0, 'https://example.invalid/owner/repo.git');
    await submit();

    await vi.waitFor(() => expect(text()).toContain('A folder with this name already exists there and is not empty.'));
    expect(backend.openRepository).not.toHaveBeenCalled();
    expect(button('Clone')?.disabled).toBe(false);
  });

  it('vergeet bij een geweigerde HTTPS-login de login en kloont opnieuw', async () => {
    const remote = 'https://example.invalid/owner/repo.git/';

    backend.cloneRepository.mockReturnValueOnce(operation('', new AppError('auth_failed', 'Authentication failed', { remote })));
    rememberLocation('C:\\code');

    await open();
    await type(0, 'https://example.invalid/owner/repo.git');
    await submit();

    await vi.waitFor(() => expect(text()).toContain('example.invalid did not accept your login.'));

    button('Sign in again')?.click();

    await vi.waitFor(() => expect(backend.cloneRepository).toHaveBeenCalledTimes(2));
    expect(backend.forgetLogin).toHaveBeenCalledWith(remote);
  });

  it('meldt een onbekende host zonder knop om opnieuw aan te melden', async () => {
    backend.cloneRepository.mockReturnValue(operation('', new AppError('host_unknown', 'Could not resolve host: nohost.invalid')));
    rememberLocation('C:\\code');

    await open();
    await type(0, 'https://nohost.invalid/owner/repo.git');
    await submit();

    await vi.waitFor(() => expect(text()).toContain('The host in this address could not be found.'));
    expect(text()).toContain('Could not resolve host: nohost.invalid');
    expect(button('Sign in again')).toBeUndefined();
  });

  it('sluit met Cancel zonder iets te doen', async () => {
    const { opened } = await open();

    button('Cancel')?.click();

    await expect(opened).resolves.toBe(false);
    expect(backend.cloneRepository).not.toHaveBeenCalled();
    expect(backend.openRepository).not.toHaveBeenCalled();
  });
});
