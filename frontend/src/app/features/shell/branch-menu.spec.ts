import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { ChangesStore } from '../../core/state/changes-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { branchList, createFakeBackend, FakeBackend, file, provideFakeBackend, REPOSITORY, status } from '../../testing/fake-backend';
import { BranchMenu } from './branch-menu';
import { TopBarMenus } from './top-bar-menus';

const ROOT = REPOSITORY.root;

describe('BranchMenu', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    // Naast main, feature en origin/main ook een remote branch zonder lokale tegenhanger, die al in main zit.
    backend.branches.mockImplementation(() => {
      const list = branchList();
      const release = { ...list.branches[2], name: 'origin/release', baseBehind: 0 };

      return Promise.resolve({ ...list, branches: [...list.branches, release] });
    });
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function openPanel(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(ROOT);

    const fixture = TestBed.createComponent(BranchMenu);

    await fixture.whenStable();
    (fixture.nativeElement as HTMLElement).querySelector<HTMLButtonElement>('.trigger')?.click();

    return vi.waitFor(() => {
      const listbox = document.querySelector<HTMLElement>('[role="listbox"][aria-label="Branches"]');

      expect(listbox?.querySelectorAll('[role="option"]').length).toBe(1);

      return listbox as HTMLElement;
    });
  }

  function options(): string[] {

    return [...document.querySelectorAll('[role="option"]')].map((option) => option.getAttribute('aria-label') ?? '');
  }

  function search(): HTMLInputElement {

    const input = document.querySelector<HTMLInputElement>('input[aria-label="Search branches"]');

    if (input === null) {
      throw new Error('geen zoekveld');
    }

    return input;
  }

  function type(text: string): void {

    search().value = text;
    search().dispatchEvent(new Event('input'));
  }

  it('toont de huidige branch als kaart, de branches met eigen werk, en de gemergede ingeklapt', async () => {
    await openPanel();

    expect(document.querySelector('.current__name')?.textContent?.trim()).toBe('main');
    expect(options()).toEqual(['feature']);
    expect(document.querySelector('.option')?.textContent).toContain('2 commits');
    expect(document.querySelector('.fold')?.textContent).toContain('1 merged into main');

    document.querySelector<HTMLButtonElement>('.fold__show')?.click();

    await vi.waitFor(() => expect(options()).toEqual(['feature', 'origin/release, remote branch']));
  });

  it('checkt een remote branch uit via een lokale branch die hem volgt', async () => {
    await openPanel();
    document.querySelector<HTMLButtonElement>('.fold__show')?.click();
    await vi.waitFor(() => expect(options()).toHaveLength(2));

    document.querySelector<HTMLElement>('[aria-label="origin/release, remote branch"]')?.click();

    await vi.waitFor(() => expect(backend.checkoutRemote).toHaveBeenCalledWith(ROOT, 'origin/release'));
    expect(backend.switchBranch).not.toHaveBeenCalled();
  });

  it('zoekt ook op de remote, en wisselt met Enter', async () => {
    await openPanel();

    type('origin/');
    await vi.waitFor(() => expect(options()).toEqual(['origin/release, remote branch']));
    search().dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));

    await vi.waitFor(() => expect(backend.checkoutRemote).toHaveBeenCalledWith(ROOT, 'origin/release'));
  });

  it('loopt met de pijltjes door de lijst, en begint bij een nieuwe zoekopdracht weer bovenaan', async () => {
    await openPanel();
    document.querySelector<HTMLButtonElement>('.fold__show')?.click();
    await vi.waitFor(() => expect(options()).toHaveLength(2));

    const active = (): string | null => document.querySelector('[role="option"].is-active')?.getAttribute('aria-label') ?? null;

    search().dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }));
    await vi.waitFor(() => expect(active()).toBe('origin/release, remote branch'));
    expect(search().getAttribute('aria-activedescendant')).toBe('branch-option-1');

    type('e');
    await vi.waitFor(() => expect(active()).toBe('feature'));
    expect(search().getAttribute('aria-activedescendant')).toBe('branch-option-0');
  });

  it('maakt de getypte branch met Ctrl+Enter als hij nog niet bestaat', async () => {
    await openPanel();

    type('nieuw');
    await vi.waitFor(() => expect(options()).toEqual(['New branch nieuw']));
    search().dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', ctrlKey: true, bubbles: true }));

    await vi.waitFor(() => expect(backend.createBranch).toHaveBeenCalledWith(ROOT, 'nieuw', '', true));
  });

  it('zegt voor het wisselen welke van je wijzigingen de andere branch ook heeft', async () => {
    backend.status.mockResolvedValue(status([file('f.txt'), file('g.txt')]));
    await openPanel();
    await TestBed.inject(ChangesStore).refresh();

    // De vergelijking van HEAD met feature heeft f.txt anders: daar zou git stoppen.
    await vi.waitFor(() => expect(document.querySelector('.what--warn')?.textContent).toContain('feature also changes f.txt'));
    expect(backend.compare).toHaveBeenCalledWith(ROOT, 'HEAD', 'feature', expect.anything(), expect.any(AbortSignal));
    expect(document.querySelector('.what--warn button')?.textContent?.trim()).toBe('Stash and switch');
  });

  it('gaat open met Ctrl+B (via TopBarMenus)', async () => {
    await TestBed.inject(RepositoryStore).open(ROOT);

    const fixture = TestBed.createComponent(BranchMenu);

    await fixture.whenStable();
    TestBed.inject(TopBarMenus).openBranch();

    await vi.waitFor(() => expect(document.querySelector('[role="dialog"][aria-label="Switch branch"]')).not.toBeNull());
  });
});
