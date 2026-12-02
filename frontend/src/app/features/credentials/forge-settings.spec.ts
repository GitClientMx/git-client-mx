import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { ForgeAccount } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { lastSuccessText, successToasts } from '../../testing/toasts';
import { ForgeSettings } from './forge-settings';

function account(overrides: Partial<ForgeAccount> = {}): ForgeAccount {

  return { host: 'git.example.org', kind: 'forgejo', fixed: false, hasToken: false, inRepository: true, ...overrides };
}

function button(root: ParentNode, label: string): HTMLButtonElement | undefined {

  return [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === label);
}

function type(element: HTMLInputElement | null, text: string): void {

  expect(element).not.toBeNull();

  if (element !== null) {
    element.value = text;
    element.dispatchEvent(new Event('input'));
  }
}

describe('ForgeSettings', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  async function render(accounts: ForgeAccount[]): Promise<HTMLElement> {

    backend.forgeAccounts.mockResolvedValue(accounts);
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(ForgeSettings);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(backend.forgeAccounts).toHaveBeenCalledWith(REPOSITORY.root));
    await fixture.whenStable();

    return root;
  }

  it('toont de hosts met wat de app weet, en nooit een token', async () => {
    const root = await render([
      account(),
      account({ host: 'github.com', kind: 'github', fixed: true, hasToken: true, inRepository: false }),
    ]);

    const items = [...root.querySelectorAll('.list__item')].map((item) => item.querySelector('.list__meta')?.textContent?.replace(/\s+/g, ' ').trim());

    expect(items).toEqual(['Forgejo or Gitea · no token · this repository', 'GitHub · token stored']);
    // Een host die de app zelf kent, laat zich niet omzetten; een token laat zich wel weghalen.
    expect(root.querySelector<HTMLSelectElement>('select[aria-label="Forge of github.com"]')?.disabled).toBe(true);
    expect(root.querySelector<HTMLSelectElement>('select[aria-label="Forge of git.example.org"]')?.disabled).toBe(false);
    expect(button(root, 'Remove token')).toBeDefined();
    expect(root.querySelectorAll<HTMLInputElement>('input[type="password"]')[0]?.value).toBe('');
  });

  it('noemt Bitbucket en zegt welke vorm het token daar heeft', async () => {
    const root = await render([account({ host: 'bitbucket.org', kind: 'bitbucket', fixed: true })]);

    expect(root.querySelector('.list__meta')?.textContent).toContain('Bitbucket');
    expect(root.querySelector<HTMLInputElement>('input[aria-label="Token for bitbucket.org"]')?.placeholder).toBe('email:API token');
  });

  it('bewaart een token voor een host en wist het veld daarna', async () => {
    const root = await render([account()]);

    expect(button(root, 'Save token')?.disabled).toBe(true);
    type(root.querySelector('input[aria-label="Token for git.example.org"]'), 'geheim');
    await vi.waitFor(() => expect(button(root, 'Save token')?.disabled).toBe(false));
    button(root, 'Save token')?.click();

    await vi.waitFor(() => expect(backend.setForgeToken).toHaveBeenCalledWith('git.example.org', 'geheim'));
    await vi.waitFor(() => expect(lastSuccessText()).toContain('Saved the forge tokens.'));
    expect(root.querySelector<HTMLInputElement>('input[aria-label="Token for git.example.org"]')?.value).toBe('');
  });

  it('haalt een token weg en kiest de forge van een host', async () => {
    const root = await render([account({ hasToken: true })]);

    button(root, 'Remove token')?.click();
    await vi.waitFor(() => expect(backend.setForgeToken).toHaveBeenCalledWith('git.example.org', ''));

    const select = root.querySelector<HTMLSelectElement>('select[aria-label="Forge of git.example.org"]');

    expect(select?.value).toBe('forgejo');

    if (select !== null) {
      select.value = 'gitlab';
      select.dispatchEvent(new Event('change'));
    }

    await vi.waitFor(() => expect(backend.chooseForge).toHaveBeenCalledWith('git.example.org', 'gitlab'));
  });

  it('voegt een host toe met een forge en een token', async () => {
    const root = await render([]);

    expect(root.textContent).toContain('No hosts yet.');
    expect(button(root, 'Add host')?.disabled).toBe(true);

    type(root.querySelector('#forge-new-host'), 'git.example.org');
    const kind = root.querySelectorAll<HTMLSelectElement>('select')[0];

    kind.value = 'forgejo';
    kind.dispatchEvent(new Event('change'));
    type(root.querySelector('#forge-new-token'), 'abc');
    await vi.waitFor(() => expect(button(root, 'Add host')?.disabled).toBe(false));
    button(root, 'Add host')?.click();

    await vi.waitFor(() => expect(backend.chooseForge).toHaveBeenCalledWith('git.example.org', 'forgejo'));
    await vi.waitFor(() => expect(backend.setForgeToken).toHaveBeenCalledWith('git.example.org', 'abc'));
    await vi.waitFor(() => expect(root.querySelector<HTMLInputElement>('#forge-new-host')?.value).toBe(''));
  });

  it('toont waarom bewaren niet lukte', async () => {
    backend.setForgeToken.mockRejectedValue(new AppError('internal', 'secrets can only be stored on Windows'));
    const root = await render([account()]);

    type(root.querySelector('input[aria-label="Token for git.example.org"]'), 'geheim');
    await vi.waitFor(() => expect(button(root, 'Save token')?.disabled).toBe(false));
    button(root, 'Save token')?.click();

    await vi.waitFor(() => expect(root.querySelector('.error')?.textContent).toContain('secrets can only be stored on Windows'));
    expect(successToasts()).toEqual([]);
  });
});
