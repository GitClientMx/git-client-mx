import { TestBed } from '@angular/core/testing';

import { ChangesStore } from '../../core/state/changes-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { ChangeKind } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, file, provideFakeBackend, REPOSITORY, status } from '../../testing/fake-backend';
import { CommitPanel } from './commit-panel';

describe('Commit die een hook tegenhoudt', () => {
  let backend: FakeBackend;

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  beforeEach(() => {
    backend = createFakeBackend();
    backend.status.mockResolvedValue(status([file('a.txt', { staged: ChangeKind.ChangeModified })]));
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    TestBed.tick();
    await TestBed.inject(ChangesStore).refresh();

    const fixture = TestBed.createComponent(CommitPanel);

    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  function button(scope: ParentNode, label: string): HTMLButtonElement | undefined {

    return [...scope.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim().startsWith(label));
  }

  async function typeSummary(root: HTMLElement, text: string): Promise<void> {

    const input = root.querySelector<HTMLInputElement>('input[type="text"]') as HTMLInputElement;

    input.value = text;
    input.dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(button(root, 'Commit to')?.disabled).toBe(false));
  }

  it('toont de uitvoer van de hook en welke hooks er zijn, met de keuze toch te committen', async () => {
    backend.commit.mockRejectedValue(new AppError('commit_hook_failed', 'lint: unused import in a.txt', { remote: 'pre-commit, commit-msg' }));
    const root = await render();

    await typeSummary(root, 'Pas a aan');
    button(root, 'Commit to')?.click();

    await vi.waitFor(() => expect(root.querySelector('.commit__error')?.textContent).toContain('A hook stopped the commit'));
    expect(root.querySelector('.commit__error')?.textContent).toContain('lint: unused import in a.txt');
    expect(root.querySelector('.commit__error')?.textContent).toContain('Hooks that can stop a commit here: pre-commit, commit-msg');
    expect(button(root, 'Commit anyway')).toBeDefined();
  });

  it('commit toch zonder hooks, na een bevestiging', async () => {
    backend.commit.mockRejectedValue(new AppError('commit_hook_failed', 'lint failed', { remote: 'pre-commit' }));
    const root = await render();

    await typeSummary(root, 'Pas a aan');
    button(root, 'Commit to')?.click();
    await vi.waitFor(() => expect(button(root, 'Commit anyway')).toBeDefined());

    button(root, 'Commit anyway')?.click();
    await vi.waitFor(() => expect(document.querySelector('.cdk-dialog-container')?.textContent).toContain('Commit without running the hooks?'));
    expect(backend.commitSkippingHooks).not.toHaveBeenCalled();

    await vi.waitFor(() => expect([...document.querySelectorAll<HTMLButtonElement>('.cdk-dialog-container button')].some((b) => b.textContent?.trim() === 'Commit anyway')).toBe(true));
    [...document.querySelectorAll<HTMLButtonElement>('.cdk-dialog-container button')].find((b) => b.textContent?.trim() === 'Commit anyway')?.click();

    await vi.waitFor(() => expect(backend.commitSkippingHooks).toHaveBeenCalledWith(REPOSITORY.root, 'Pas a aan', false));
  });

  it('geeft de mede-auteurs ook mee bij commit toch zonder hooks', async () => {
    backend.commitWithCoAuthors.mockRejectedValueOnce(new AppError('commit_hook_failed', 'lint failed', { remote: 'pre-commit' }));
    const root = await render();

    await typeSummary(root, 'Pas a aan');

    const input = root.querySelector<HTMLInputElement>('input.coauthors__input') as HTMLInputElement;

    input.value = 'Ada Lovelace <ada@example.org>';
    input.dispatchEvent(new Event('input'));
    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }));
    await vi.waitFor(() => expect(root.querySelectorAll('.coauthors__item').length).toBe(1));

    button(root, 'Commit to')?.click();
    await vi.waitFor(() => expect(button(root, 'Commit anyway')).toBeDefined());
    expect(backend.commitWithCoAuthors).toHaveBeenCalledWith(REPOSITORY.root, 'Pas a aan', false, false, [{ name: 'Ada Lovelace', email: 'ada@example.org', commits: 0 }]);

    button(root, 'Commit anyway')?.click();
    await vi.waitFor(() => expect([...document.querySelectorAll<HTMLButtonElement>('.cdk-dialog-container button')].some((b) => b.textContent?.trim() === 'Commit anyway')).toBe(true));
    [...document.querySelectorAll<HTMLButtonElement>('.cdk-dialog-container button')].find((b) => b.textContent?.trim() === 'Commit anyway')?.click();

    await vi.waitFor(() =>
      expect(backend.commitWithCoAuthors).toHaveBeenLastCalledWith(REPOSITORY.root, 'Pas a aan', false, true, [{ name: 'Ada Lovelace', email: 'ada@example.org', commits: 0 }]),
    );
    expect(backend.commitSkippingHooks).not.toHaveBeenCalled();
  });

  it('biedt de keuze niet aan bij een andere fout', async () => {
    backend.commit.mockRejectedValue(new AppError('git_failed', 'iets anders'));
    const root = await render();

    await typeSummary(root, 'Pas a aan');
    button(root, 'Commit to')?.click();

    await vi.waitFor(() => expect(root.querySelector('.commit__error')).not.toBeNull());
    expect(button(root, 'Commit anyway')).toBeUndefined();
  });
});
