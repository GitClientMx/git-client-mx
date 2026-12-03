import { DIALOG_DATA, DialogRef } from '@angular/cdk/dialog';
import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { createFakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { Screenshots, ScreenshotsDialog } from './screenshots';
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
      behind: 6,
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
    expect(root.textContent).toContain('This branch is 6 commits behind main');
  });

  it('toont na een klik alleen die foto op ware grootte, en na nog een klik weer beide', async () => {
    const shot = { image: 'data:image/png;base64,AA==', problem: '', output: '' };

    TestBed.configureTestingModule({
      providers: [
        { provide: DIALOG_DATA, useValue: { before: shot, after: shot, basePath: '', baseBranch: 'main', behind: 0 } },
        { provide: DialogRef, useValue: { close: vi.fn() } },
      ],
    });

    const fixture = TestBed.createComponent(ScreenshotsDialog);
    const root = fixture.nativeElement as HTMLElement;
    const shown = (): string[] => [...root.querySelectorAll('img')].map((image) => image.alt);

    await fixture.whenStable();
    expect(root.textContent).not.toContain('behind');
    root.querySelectorAll<HTMLButtonElement>('.shots__zoom')[1]?.click();
    await fixture.whenStable();
    expect(shown()).toEqual(['After screenshot']);

    root.querySelector<HTMLButtonElement>('.shots__zoom')?.click();
    await fixture.whenStable();
    expect(shown()).toEqual(['Before screenshot', 'After screenshot']);
  });

  it('vraagt eerst om de instelling als er geen adres is', async () => {
    const { backend, editSetup, take } = await render({ run: 'npm start', url: '' });

    take();

    await vi.waitFor(() => expect(editSetup).toHaveBeenCalled());
    expect(backend.worktreeScreenshots).not.toHaveBeenCalled();
  });
});
