import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { createFakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { Screenshots } from './screenshots';
import { WorktreeActions } from './worktree-actions';

describe('Screenshots', () => {
  async function render(setup: { run: string; url: string }) {

    const backend = createFakeBackend();
    const editSetup = vi.fn().mockResolvedValue(undefined);

    backend.worktreeSetup.mockResolvedValue({ files: [], command: '', ...setup });
    backend.worktreeScreenshots.mockResolvedValue({
      before: { image: 'data:image/png;base64,AA==', problem: '', output: '' },
      after: { image: '', problem: 'nothing answered', output: 'npm: not found' },
      basePath: REPOSITORY.root,
      baseBranch: 'main',
    });
    TestBed.configureTestingModule({
      providers: [
        provideFakeBackend(backend),
        { provide: RepositoryStore, useValue: { repository: () => REPOSITORY } },
        { provide: WorktreeActions, useValue: { editSetup } },
      ],
    });

    const fixture = TestBed.createComponent(Screenshots);

    fixture.componentRef.setInput('worktree', { path: 'C:\\w', name: 'w' });
    await fixture.whenStable();

    const root = fixture.nativeElement as HTMLElement;

    return { backend, editSetup, root, take: () => root.querySelector<HTMLButtonElement>('.button')?.click() };
  }

  it('maakt de foto\'s van de pagina die je invult en toont een mislukte kant', async () => {
    const { backend, root, take } = await render({ run: 'npm start', url: 'http://localhost:4300' });
    const page = root.querySelector('input') as HTMLInputElement;

    page.value = '/login';
    page.dispatchEvent(new Event('input'));
    take();

    await vi.waitFor(() => expect(root.textContent).toContain('After failed'));
    expect(backend.worktreeScreenshots).toHaveBeenCalledWith(REPOSITORY.root, 'C:\\w', '/login');
    expect(root.querySelector('img')?.alt).toBe('Before');
  });

  it('vraagt eerst om de instelling als er geen adres is', async () => {
    const { backend, editSetup, take } = await render({ run: 'npm start', url: '' });

    take();

    await vi.waitFor(() => expect(editSetup).toHaveBeenCalled());
    expect(backend.worktreeScreenshots).not.toHaveBeenCalled();
  });
});
