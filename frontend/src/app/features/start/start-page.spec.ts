import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { SystemStore } from '../../core/state/system-store';
import { createFakeBackend, FakeBackend, GIT_INFO, provideFakeBackend } from '../../testing/fake-backend';
import { StartPage } from './start-page';

describe('StartPage', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    backend.recentRepositories.mockResolvedValue([
      { path: 'C:\\projects\\git-client-mx', name: 'git-client-mx', openedAt: new Date('2026-11-27T19:25:00Z'), exists: true },
      { path: 'C:\\projects\\git-client-mx\\.claude\\worktrees\\nov-27', name: 'nov-27', openedAt: new Date('2026-11-27T19:14:00Z'), exists: true },
      { path: 'C:\\projects\\git-client-mx\\.claude\\worktrees\\issue-12', name: 'issue-12', openedAt: new Date('2026-11-20T10:00:00Z'), exists: false },
      { path: 'C:\\projects\\git-client-mx\\.claude\\worktrees\\issue-14', name: 'issue-14', openedAt: new Date('2026-11-19T10:00:00Z'), exists: false },
    ]);
    TestBed.configureTestingModule({ providers: [provideRouter([{ path: '**', children: [] }]), provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(SystemStore).load();

    const fixture = TestBed.createComponent(StartPage);

    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  const texts = (root: HTMLElement, selector: string): string[] =>
    [...root.querySelectorAll(selector)].map((element) => element.textContent?.replace(/\s+/g, ' ').trim() ?? '');

  it('toont de recente repositories met hun worktrees eronder, en de verdwenen mappen op één regel', async () => {
    const root = await render();

    await vi.waitFor(() => expect(texts(root, '.row__name')).toEqual(['git-client-mx', 'nov-27 worktree']));
    expect(texts(root, '.row--worktree .row__path')).toEqual(['.claude\\worktrees\\nov-27']);
    expect(texts(root, '.fold span')).toEqual(['2 folders no longer exist · removed worktrees']);
    expect(texts(root, '.git')[0]).toContain(`Git ${GIT_INFO.version}`);

    [...root.querySelectorAll<HTMLButtonElement>('.fold button')].find((button) => button.textContent?.trim() === 'Forget them')?.click();

    await vi.waitFor(() => expect(backend.forgetRecentRepository).toHaveBeenCalledTimes(2));
    expect(backend.forgetRecentRepository).toHaveBeenCalledWith('C:\\projects\\git-client-mx\\.claude\\worktrees\\issue-12');
  });

  it('filtert met het veld, en maakt van een geplakt adres een kloon', async () => {
    const root = await render();
    const input = root.querySelector<HTMLInputElement>('.finder__input') as HTMLInputElement;

    await vi.waitFor(() => expect(root.querySelectorAll('.row')).toHaveLength(2));
    input.value = 'nov';
    input.dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(texts(root, '.row__name')).toEqual(['nov-27 worktree']));

    input.value = 'https://codeberg.org/MartijnSchimmel/TinkerMX';
    input.dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(texts(root, '.clone .row__name')).toEqual(['Clone TinkerMX']));
    expect(root.querySelector('.clone')?.textContent).toContain('from codeberg.org/MartijnSchimmel');
  });

  it('zegt eerst dat git ontbreekt, en houdt de wegen naar binnen dicht', async () => {
    backend.gitInfo.mockResolvedValue({ ...GIT_INFO, version: '2.20.0', supported: false });

    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.warning')?.textContent).toContain('Git 2.20.0 is too old'));
    expect(root.querySelector('.finder')).toBeNull();
    expect([...root.querySelectorAll<HTMLButtonElement>('.way')].every((button) => button.disabled)).toBe(true);
  });
});
