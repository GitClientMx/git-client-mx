import { ApplicationRef } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { BranchInfo, Remote } from '../../core/wails/backend';
import { branchList, createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { RemotesModel } from './remotes-model';
import { RemotesView } from './remotes-view';

const ORIGIN: Remote = { name: 'origin', url: 'https://codeberg.org/me/app.git', pushUrl: '', default: false };
const GITHUB: Remote = { name: 'github', url: 'https://github.com/me/app.git', pushUrl: '', default: false };

function branches(): BranchInfo[] {

  const [main, , originMain] = branchList().branches;

  return [
    main,
    originMain,
    { ...originMain, name: 'github/main' },
    { ...originMain, name: 'github/gh-pages' },
  ];
}

describe('RemotesView', () => {
  let backend: FakeBackend;

  beforeEach(async () => {
    localStorage.clear();
    backend = createFakeBackend();
    backend.remotes.mockResolvedValue([GITHUB, ORIGIN]);
    backend.branches.mockResolvedValue({ ...branchList(), branches: branches(), remotes: ['github', 'origin'] });
    backend.forgeAccounts.mockResolvedValue([{ host: 'codeberg.org', kind: 'forgejo', fixed: true, hasToken: true, inRepository: true }]);
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend), RemotesModel] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  afterEach(() => {
    localStorage.clear();
    document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = ''));
  });

  async function render(): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(RemotesView);
    const root = fixture.nativeElement as HTMLElement;

    fixture.autoDetectChanges();
    await vi.waitFor(() => expect(root.querySelectorAll('.card')).toHaveLength(2));
    await vi.waitFor(() => expect(root.textContent).toContain('only here'));

    return root;
  }

  function button(scope: ParentNode, label: string): HTMLButtonElement {

    const found = [...scope.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim().startsWith(label));

    if (found === undefined) {
      throw new Error(`no button ${label}`);
    }

    return found;
  }

  function type(input: HTMLInputElement, value: string): void {

    input.value = value;
    input.dispatchEvent(new Event('input'));
  }

  async function stable(): Promise<void> {

    await TestBed.inject(ApplicationRef).whenStable();
  }

  it('toont per remote zijn forge, adres en wat ervan afhangt', async () => {
    const root = await render();
    const [github, origin] = [...root.querySelectorAll<HTMLElement>('.card')];

    expect(github.querySelector('.card__pick')?.textContent?.trim()).toBe('github');
    expect(github.querySelector('.forge-tile')?.textContent?.trim()).toBe('G');
    expect(github.textContent).toContain('no token');
    expect(github.textContent).toContain('tracked by nothing');
    expect(github.querySelector('.card__warn')?.textContent).toContain('gh-pages');
    expect(origin.textContent).toContain('you push here');
    expect(origin.textContent).toContain('✓ token');
    expect(origin.textContent).toContain('tracked by main');
  });

  it('haalt de hosts met een token opnieuw bij een andere repository', async () => {
    const root = await render();

    await vi.waitFor(() => expect(root.textContent).toContain('✓ token'));
    backend.forgeAccounts.mockResolvedValue([]);
    backend.openRepository.mockImplementation((path) => Promise.resolve({ ...REPOSITORY, root: path, name: 'ander' }));
    await TestBed.inject(RepositoryStore).open('/elders');

    await vi.waitFor(() => expect(backend.forgeAccounts).toHaveBeenLastCalledWith('/elders'));
    await vi.waitFor(() => expect(root.querySelectorAll('.card')).toHaveLength(2));
    await vi.waitFor(() => expect(root.textContent).not.toContain('✓ token'));
  });

  it('wijzigt de gekozen remote: SSH, een eigen push-adres en een nieuwe naam', async () => {
    backend.setRemoteUrl.mockResolvedValue([GITHUB, { ...ORIGIN, url: 'git@codeberg.org:me/app.git' }]);
    backend.setRemotePushUrl.mockResolvedValue([GITHUB, { ...ORIGIN, url: 'git@codeberg.org:me/app.git', pushUrl: 'git@codeberg.org:me/fork.git', default: false }]);
    backend.renameRemote.mockResolvedValue([GITHUB, { name: 'codeberg', url: 'git@codeberg.org:me/app.git', pushUrl: 'git@codeberg.org:me/fork.git', default: false }]);
    const root = await render();

    button(root.querySelector('.cards') as HTMLElement, 'origin').click();
    await stable();
    expect(root.querySelector('.side .caps')?.textContent).toContain('origin');
    expect(button(root.querySelector('.side') as HTMLElement, 'Save').disabled).toBe(true);
    expect(root.querySelector('.side .hint')?.textContent).toContain('git@codeberg.org:me/app.git');

    button(root.querySelector('.side') as HTMLElement, 'SSH').click();
    type(root.querySelector('#remote-push') as HTMLInputElement, 'git@codeberg.org:me/fork.git');
    type(root.querySelector('#remote-name') as HTMLInputElement, 'codeberg');
    await stable();
    expect((root.querySelector('#remote-url') as HTMLInputElement).value).toBe('git@codeberg.org:me/app.git');
    button(root.querySelector('.side') as HTMLElement, 'Save').click();

    await vi.waitFor(() => expect(backend.renameRemote).toHaveBeenCalledWith(REPOSITORY.root, 'origin', 'codeberg'));
    expect(backend.setRemoteUrl).toHaveBeenCalledWith(REPOSITORY.root, 'origin', 'git@codeberg.org:me/app.git');
    expect(backend.setRemotePushUrl).toHaveBeenCalledWith(REPOSITORY.root, 'origin', 'git@codeberg.org:me/fork.git');
    await vi.waitFor(() => expect(root.querySelector('.side .caps')?.textContent).toContain('codeberg'));
  });

  it('zegt bij Remove wat er meegaat, en verwijdert pas na bevestigen', async () => {
    backend.removeRemote.mockResolvedValue([ORIGIN]);
    const root = await render();

    button(root.querySelector('.side') as HTMLElement, 'Remove…').click();
    const dialog = await vi.waitFor(() => {
      const found = document.querySelector('.impact') as HTMLElement;

      expect(found.textContent).toContain('2 remote branches (github/…)');

      return found;
    });

    expect(dialog.textContent).toContain('the only copy here of gh-pages');
    expect(document.querySelector('.cdk-dialog-container')?.textContent).toContain('No local branch tracks github');

    button(document.querySelector('.cdk-dialog-container') as HTMLElement, 'Remove github').click();
    await vi.waitFor(() => expect(backend.removeRemote).toHaveBeenCalledWith(REPOSITORY.root, 'github'));
  });

  it('voegt upstream toe vanaf het adres: controleert het, haalt op en laat main volgen', async () => {
    backend.remotes.mockResolvedValue([ORIGIN]);
    backend.branches.mockResolvedValue(branchList());
    backend.checkRemote.mockResolvedValue({ reachable: true, branches: 31, defaultBranch: 'main', problem: '' });
    const model = TestBed.inject(RemotesModel);
    const fixture = TestBed.createComponent(RemotesView);

    fixture.autoDetectChanges();
    await vi.waitFor(() => expect(model.loaded()).toBe(true));

    void model.add();
    const address = await vi.waitFor(() => document.querySelector<HTMLInputElement>('#add-remote-address') as HTMLInputElement);

    type(address, 'https://github.com/forgejo/app');
    await vi.waitFor(() => expect(document.querySelector('.found')?.textContent).toContain('31 branches · default branch main'), { timeout: 3000 });

    const sheet = document.querySelector('.cdk-dialog-container') as HTMLElement;

    expect(backend.checkRemote).toHaveBeenCalledWith(REPOSITORY.root, 'https://github.com/forgejo/app');
    expect(sheet.textContent).toContain('forgejo/app on GitHub');
    expect(document.querySelector<HTMLInputElement>('#add-remote-name')?.placeholder).toBe('upstream');
    expect(sheet.textContent).toContain('git remote add upstream … · then git fetch upstream');

    const follow = [...sheet.querySelectorAll<HTMLInputElement>('input[type=checkbox]')][1];

    follow.click();
    await stable();
    button(sheet, 'Add and fetch').click();

    await vi.waitFor(() => expect(backend.followRemote).toHaveBeenCalledWith(REPOSITORY.root, 'main', 'upstream/main'));
    expect(backend.addRemote).toHaveBeenCalledWith(REPOSITORY.root, 'upstream', 'https://github.com/forgejo/app');
    expect(backend.fetchRemote).toHaveBeenCalledWith(REPOSITORY.root, 'upstream');
  });

  it('zegt het als de server niet antwoordt, en laat toevoegen toch toe', async () => {
    backend.checkRemote.mockResolvedValue({ reachable: false, branches: 0, defaultBranch: '', problem: 'repository not found' });
    await render();

    void TestBed.inject(RemotesModel).add();
    const address = await vi.waitFor(() => document.querySelector<HTMLInputElement>('#add-remote-address') as HTMLInputElement);

    type(address, 'https://example.org/x/y.git');
    await vi.waitFor(() => expect(document.querySelector('.found--bad')?.textContent).toContain('Did not answer: repository not found'), { timeout: 3000 });
    expect(button(document.querySelector('.cdk-dialog-container') as HTMLElement, 'Add and fetch').disabled).toBe(false);
  });

  it('maakt de gekozen remote de standaard, en zegt dat op de kaart', async () => {
    backend.setDefaultRemote.mockResolvedValue([{ ...GITHUB, default: true }, ORIGIN]);
    const root = await render();

    const toggle = root.querySelector<HTMLInputElement>('.side input[role="switch"]') as HTMLInputElement;

    expect(toggle.checked).toBe(false);
    toggle.click();

    await vi.waitFor(() => expect(backend.setDefaultRemote).toHaveBeenCalledWith(REPOSITORY.root, 'github'));
    await vi.waitFor(() => expect(root.querySelector('.card')?.textContent).toContain('default'));
    expect(root.querySelector('.side')?.textContent).toContain('remote.pushDefault = github');
  });

  it('verhuist de gekozen remote via Move to another host', async () => {
    backend.publishHosts.mockResolvedValue([{ host: 'codeberg.org', kind: 'forgejo', supported: false, ownerName: 'organization', note: '' }]);
    const root = await render();

    button(root.querySelector('.side') as HTMLElement, 'Move to another host').click();
    const host = await vi.waitFor(() => {
      const found = document.querySelector<HTMLInputElement>('#move-host');

      expect(found).not.toBeNull();

      return found as HTMLInputElement;
    });
    const sheet = document.querySelector('.cdk-dialog-container') as HTMLElement;

    type(host, 'gitlab.com');
    await stable();

    expect(sheet.textContent).toContain('Move github to GitLab');
    expect(sheet.querySelector<HTMLInputElement>('.sheet__option input')?.disabled).toBe(true);
    expect(sheet.textContent).toContain('push · switch');
    expect(sheet.textContent).toContain('→ https://gitlab.com/me/app.git');

    button(sheet, 'Move').click();
    await vi.waitFor(() => expect(backend.moveRemote).toHaveBeenCalledWith(REPOSITORY.root, {
      host: 'gitlab.com', owner: 'me', private: true, create: false, push: true, remote: 'github', keep: 'github-old',
    }));
    await vi.waitFor(() => expect(sheet.textContent).toContain('Moved 1 remote'));
  });
});
