import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { ChangeKind } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, file, HEAD, provideFakeBackend, REPOSITORY, runningOperation, status, worktree, worktreeList } from '../../testing/fake-backend';
import { WorkDossier } from './work-dossier';

describe('WorkDossier', () => {
  let backend: FakeBackend;

  beforeEach(async () => {
    backend = createFakeBackend();
    backend.status.mockResolvedValue({
      ...status([file('src/api/server.ts', { unstaged: ChangeKind.ChangeModified }), file('src/search/filters.ts', { staged: ChangeKind.ChangeAdded })]),
      upstream: 'origin/main',
    });
    backend.worktrees.mockResolvedValue(worktreeList([worktree({ editing: [{ name: 'api-docs', path: 'C:\\x', files: ['src/api/server.ts'] }] })]));
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  async function render(): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(WorkDossier);

    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  /** De tekst van elk element, zonder extra witruimte. */
  function text(root: ParentNode, selector: string): string[] {

    return [...root.querySelectorAll(selector)].map((el) => el.textContent?.trim().replace(/\s+/g, ' ') ?? '');
  }

  it('toont de vijf vlakken: wat in de commit gaat, het bewijs en de commit in de beslissing', async () => {
    const root = await render();

    await vi.waitFor(() => expect(text(root, 'app-evidence-card .heading')).toEqual(['Clash ahead with api-docs', 'Up to date with origin/main']));

    expect(root.querySelector('h1')?.textContent).toContain('Your work on main');
    expect(root.querySelector('[aria-current="step"]')?.textContent).toContain('Committed');
    expect(text(root, '.order__group')).toEqual(['In the commit 1', 'Not in the commit 1']);
    expect(root.querySelector('.decision__text')?.textContent?.trim()).toBe('1 file in the commit · 1 not');
    expect(text(root, '.decision .button')).toEqual(['Park everything…', 'Line by line in Changes', 'Commit to main']);
    // De knop van het commitpaneel zelf is weg: de commit staat in de beslissing.
    expect(root.querySelector('app-commit-panel .commit__button')).toBeNull();
  });

  it('commit met het bericht uit het paneel via de knop in de beslissing', async () => {
    const root = await render();
    const commit = (): HTMLButtonElement | null => root.querySelector<HTMLButtonElement>('.decision .button--primary');

    await vi.waitFor(() => expect(commit()?.textContent).toContain('Commit to main'));
    expect(commit()?.disabled).toBe(true);

    const summary = root.querySelector<HTMLInputElement>('app-commit-panel input.commit__input');

    summary!.value = 'Filter stations by line';
    summary!.dispatchEvent(new Event('input'));

    await vi.waitFor(() => expect(commit()?.disabled).toBe(false));
    commit()?.click();

    await vi.waitFor(() => expect(backend.commit).toHaveBeenCalledWith(REPOSITORY.root, 'Filter stations by line', false));
  });

  it('stuurt tijdens een merge naar het conflict-dossier in plaats van een commit aan te bieden', async () => {
    backend.status.mockResolvedValue(status([file('src/api/server.ts', { staged: ChangeKind.ChangeModified })], HEAD, runningOperation()));

    const root = await render();

    await vi.waitFor(() => expect(text(root, '.decision .button')).toEqual(['Go to the operation']));
    expect(text(root, 'app-evidence-card .heading')[0]).toBe('An operation is in progress');
  });

  it('biedt Push aan als alles gecommit is maar nog niet gepusht', async () => {
    backend.status.mockResolvedValue({ ...status([]), upstream: 'origin/main', ahead: 2 });

    const root = await render();

    await vi.waitFor(() => expect(text(root, '.decision .button')).toEqual(['Push to origin/main']));
    expect(root.querySelector('[aria-current="step"]')?.textContent).toContain('Pushed');
    expect(root.querySelector('.decision__text')?.textContent?.trim()).toBe('2 commits to push');
  });
});
