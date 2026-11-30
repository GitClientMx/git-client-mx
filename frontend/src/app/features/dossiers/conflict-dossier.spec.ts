import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { Clipboard } from '@angular/cdk/clipboard';
import { ChangeKind, ConflictKind } from '../../core/wails/backend';
import {
  agentWorktree, createFakeBackend, FakeBackend, file, HEAD, provideFakeBackend, REPOSITORY, runningOperation, status, worktreeList,
} from '../../testing/fake-backend';
import { lastSuccessText } from '../../testing/toasts';
import { ConflictDossier } from './conflict-dossier';

describe('ConflictDossier', () => {
  let backend: FakeBackend;

  beforeEach(async () => {
    backend = createFakeBackend();
    backend.status.mockResolvedValue(
      status([file('src/api/server.ts', { conflict: ConflictKind.ConflictBothModified }), file('src/api/cache.ts', { staged: ChangeKind.ChangeAdded })], HEAD, runningOperation()),
    );
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  async function render(): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(ConflictDossier);

    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  /** De tekst van elk element, zonder extra witruimte. */
  function text(root: ParentNode, selector: string): string[] {

    return [...root.querySelectorAll(selector)].map((el) => el.textContent?.trim().replace(/\s+/g, ' ') ?? '');
  }

  it('toont de bewerking, het eerste conflict in de editor, het bewijs en de beslissing', async () => {
    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('app-conflict-panel')).not.toBeNull());
    await vi.waitFor(() => expect(backend.conflictFile).toHaveBeenCalledWith(REPOSITORY.root, 'src/api/server.ts'));

    expect(root.querySelector('h1')?.textContent).toContain('Merging feature into main');
    expect(root.querySelector('[aria-current="step"]')?.textContent).toContain('Resolve');
    expect(text(root, 'app-evidence-card .heading')).toEqual(['1 file with a conflict', '1 other file ready', 'Safe to try']);
    expect(root.querySelector('.decision__text')?.textContent?.trim()).toBe('1 file left to resolve');
    expect(text(root, '.decision .button')).toEqual(['Abort merge…', 'Complete merge']);
    expect(root.querySelector<HTMLButtonElement>('.decision .button--primary')?.disabled).toBe(true);
  });

  it('biedt Hand back to <agent> alleen aan in de worktree van een agent, en stuurt het conflict dan als opdracht', async () => {
    const plain = await render();

    await vi.waitFor(() => expect(plain.querySelector('.decision__text')).not.toBeNull());
    expect(text(plain, '.decision .button')).not.toContain('Hand back to rate-limit');

    backend.worktrees.mockResolvedValue(worktreeList([agentWorktree('rate-limit', { current: true })]));
    backend.handBackConflict.mockResolvedValue({ sent: false, terminal: '', prompt: 'Resolve the conflicts in src/api/server.ts' });

    const copy = vi.spyOn(TestBed.inject(Clipboard), 'copy').mockReturnValue(true);
    const root = await render();
    const handBack = (): HTMLButtonElement | undefined => [...root.querySelectorAll<HTMLButtonElement>('.decision .button')].find((b) => b.textContent?.includes('Hand back to'));

    await vi.waitFor(() => expect(handBack()?.textContent?.trim()).toBe('Hand back to rate-limit'));
    handBack()?.click();

    await vi.waitFor(() => expect(backend.handBackConflict).toHaveBeenCalledWith(REPOSITORY.root));
    expect(copy).toHaveBeenCalledWith('Resolve the conflicts in src/api/server.ts');
    await vi.waitFor(() => expect(lastSuccessText()).toContain('Copied the request for rate-limit'));
  });

  it('rondt de merge af als er geen conflict meer is', async () => {
    backend.status.mockResolvedValue(status([file('src/api/server.ts', { staged: ChangeKind.ChangeModified })], HEAD, runningOperation()));

    const root = await render();
    const finish = (): HTMLButtonElement | null => root.querySelector<HTMLButtonElement>('.decision .button--primary');

    await vi.waitFor(() => expect(finish()?.disabled).toBe(false));
    expect(root.querySelector('[aria-current="step"]')?.textContent).toContain('Finish');
    expect(root.querySelector('.material__hint')?.textContent).toContain('No conflicts left. Complete merge finishes it.');

    finish()?.click();

    await vi.waitFor(() => expect(backend.continueOperation).toHaveBeenCalledWith(REPOSITORY.root));
  });

  it('zegt het als er niets op te lossen is', async () => {
    backend.status.mockResolvedValue(status([]));

    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.gone')?.textContent).toContain('No conflict to resolve.'));
  });
});
