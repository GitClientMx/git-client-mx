import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { ChangeKind, SubmoduleState } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, file, provideFakeBackend, REPOSITORY, status } from '../../testing/fake-backend';
import { hash, submodule, submoduleDiff } from '../../testing/fake-submodules';
import { ChangesPage } from './changes-page';
import { allowHeavySpec } from '../../testing/heavy-spec';
import { lastToastText } from '../../testing/toasts';
import { ToastViewport } from '../../shared/ui/toast-viewport';

/** Lazy geladen inhoud (@defer) kan onder belasting langer dan de standaard seconde duren. */
const DEFERRED = { timeout: 5000 };

// Zwaar: de eerste test laadt lazy chunks en rendert veel in jsdom; zie testing/heavy-spec.ts.
allowHeavySpec();

/** Submodules en LFS in Changes: de groep onder de bestanden, een gewijzigde submodule, en de LFS-melding. */
describe('ChangesPage met submodules en LFS', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(ChangesPage);

    fixture.autoDetectChanges();
    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  function button(root: HTMLElement, label: string): HTMLButtonElement | undefined {

    return [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === label);
  }

  it('toont een gewijzigde submodule als submodule, met de commits en de knoppen erboven', async () => {
    backend.status.mockResolvedValue(status([file('sub/lib', { unstaged: ChangeKind.ChangeModified, submodule: true, submoduleCommit: true, submoduleModified: true })]));
    backend.submodules.mockResolvedValue([submodule({ state: SubmoduleState.SubmoduleDifferent, current: hash('9f8e7d6'), modified: true })]);
    backend.diff.mockResolvedValue(submoduleDiff(hash('a1b2c3d'), hash('9f8e7d6'), true));

    const root = await render();

    const tag = await vi.waitFor(() => {
      const found = root.querySelector<HTMLElement>('[data-path="sub/lib"] .file__tag');

      expect(found).not.toBeNull();

      return found as HTMLElement;
    }, DEFERRED);

    expect(tag.textContent?.trim()).toBe('submodule');
    expect(tag.title).toBe('Submodule: on a different commit, changed files');

    await vi.waitFor(() => expect(root.querySelector('[aria-label="Submodule"]')?.textContent).toContain('9f8e7d6'), DEFERRED);
    await vi.waitFor(() => expect(button(root, 'Open as tab')).toBeDefined(), DEFERRED);
    // Een submodule heeft geen regels om te blamen.
    expect(button(root, 'Blame')).toBeUndefined();

    button(root, 'Update')?.click();
    expect(backend.updateSubmodules).toHaveBeenCalledWith(REPOSITORY.root, ['sub/lib']);

    button(root, 'Open as tab')?.click();
    await vi.waitFor(() => expect(backend.openRepository).toHaveBeenCalledWith(submodule().root), DEFERRED);
  });

  it('legt uit waarom een submodule met alleen nieuwe bestanden geen diff heeft', async () => {
    backend.status.mockResolvedValue(status([file('sub/lib', { unstaged: ChangeKind.ChangeModified, submodule: true, submoduleUntracked: true })]));
    backend.submodules.mockResolvedValue([submodule({ state: SubmoduleState.SubmoduleModified, untracked: true })]);

    const root = await render();

    await vi.waitFor(() => expect(root.textContent).toContain('The submodule has new files that are not committed in it yet.'), DEFERRED);
    expect(root.textContent).not.toContain('No content changes');
  });

  it('zet de submodules als groep onder de bestanden, met Update all', async () => {
    backend.submodules.mockResolvedValue([
      submodule({ path: 'lib/a', state: SubmoduleState.SubmoduleUninitialized, current: '' }),
      submodule({ path: 'lib/b' }),
    ]);

    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('[aria-label="Submodules"]')?.querySelectorAll('li')).toHaveLength(2), DEFERRED);
    expect(root.textContent).toContain('Submodules 2');

    button(root, 'Update all')?.click();
    expect(backend.updateSubmodules).toHaveBeenCalledWith(REPOSITORY.root, []);
  });

  it('heeft zonder submodules geen groep, en Update all niet als alles bij is', async () => {
    const root = await render();

    await vi.waitFor(() => expect(backend.submodules).toHaveBeenCalled(), DEFERRED);
    expect(root.textContent).not.toContain('Submodules');

    backend.submodules.mockResolvedValue([submodule()]);
    backend.emitRepositoryChanged(REPOSITORY.root);

    await vi.waitFor(() => expect(button(root, 'Update all')?.disabled).toBe(true), DEFERRED);
  });

  it('meldt LFS zonder git-lfs, met uitleg', async () => {
    backend.lfsStatus.mockResolvedValue({ used: true, installed: false, version: '' });

    await render();

    // De melding staat rechtsonder, met Check again in de kaart.
    const viewport = TestBed.createComponent(ToastViewport);
    const toasts = viewport.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(lastToastText('warning')).toContain('Git LFS is not installed'), DEFERRED);
    expect(lastToastText('warning')).toContain('git lfs pull');

    backend.lfsStatus.mockResolvedValue({ used: true, installed: true, version: 'git-lfs/3.7.1' });
    viewport.detectChanges();
    button(toasts, 'Check again')?.click();

    await vi.waitFor(() => expect(lastToastText('warning')).toBe(''), DEFERRED);
  });
});
