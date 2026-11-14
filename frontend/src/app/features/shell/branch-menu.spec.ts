import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { branchList, createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { BranchMenu } from './branch-menu';

const ROOT = REPOSITORY.root;

describe('BranchMenu', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    // Naast main, feature en origin/main ook een remote branch zonder lokale tegenhanger.
    backend.branches.mockImplementation(() => {
      const list = branchList();
      const release = { ...list.branches[2], name: 'origin/release' };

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

      expect(listbox?.querySelectorAll('[role="option"]').length).toBe(4);

      return listbox as HTMLElement;
    });
  }

  function option(listbox: HTMLElement, label: string): HTMLElement {

    const found = [...listbox.querySelectorAll<HTMLElement>('[role="option"]')].find((o) => o.getAttribute('aria-label') === label);

    if (found === undefined) {
      throw new Error(`geen optie ${label}`);
    }

    return found;
  }

  it('toont de lokale branches en daaronder die van elke remote', async () => {
    const listbox = await openPanel();
    const groups = [...listbox.querySelectorAll('[role="group"]')].map((group) => ({
      heading: group.querySelector('.menu__heading')?.textContent?.trim(),
      options: [...group.querySelectorAll('[role="option"] .branch-panel__name')].map((name) => name.textContent?.replace('●', '').trim()),
    }));

    expect(groups).toEqual([
      { heading: 'Local', options: ['main', 'feature'] },
      { heading: 'origin', options: ['main', 'release'] },
    ]);
    expect(option(listbox, 'origin/release, remote branch')).toBeDefined();
  });

  it('checkt een remote branch uit via een lokale branch die hem volgt', async () => {
    const listbox = await openPanel();

    option(listbox, 'origin/release, remote branch').click();

    await vi.waitFor(() => expect(backend.checkoutRemote).toHaveBeenCalledWith(ROOT, 'origin/release'));
    expect(backend.switchBranch).not.toHaveBeenCalled();
  });

  it('wisselt niet als de lokale branch van een remote branch al de huidige is', async () => {
    const listbox = await openPanel();

    option(listbox, 'origin/main, remote branch').click();

    await vi.waitFor(() => expect(document.querySelector('[role="listbox"][aria-label="Branches"]')).toBeNull());
    expect(backend.checkoutRemote).not.toHaveBeenCalled();
  });

  it('zoekt ook op de remote, en gaat met de pijltjes door alle groepen', async () => {
    await openPanel();

    const search = document.querySelector<HTMLInputElement>('input[aria-label="Search branches"]');

    if (search === null) {
      throw new Error('geen zoekveld');
    }

    search.value = 'origin/';
    search.dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(document.querySelectorAll('[role="option"]')).toHaveLength(2));

    search.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }));
    await vi.waitFor(() => expect(search.getAttribute('aria-activedescendant')).toBe('branch-option-1'));
    search.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));

    await vi.waitFor(() => expect(backend.checkoutRemote).toHaveBeenCalledWith(ROOT, 'origin/release'));
  });
});
