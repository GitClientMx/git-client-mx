import { Clipboard } from '@angular/cdk/clipboard';
import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { PatchKind } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { commitPatch, diffPatch, PatchActions, stagedPatch } from './patch-actions';

describe('PatchActions', () => {
  let backend: FakeBackend;
  let copied: string[];
  let actions: PatchActions;

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  beforeEach(async () => {
    backend = createFakeBackend();
    copied = [];
    TestBed.configureTestingModule({
      providers: [provideFakeBackend(backend), { provide: Clipboard, useValue: { copy: (text: string) => {
 copied.push(text); return true; 
} } }],
    });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    actions = TestBed.inject(PatchActions);
  });

  function dialogText(): string {

    return document.querySelector('.cdk-dialog-container')?.textContent ?? '';
  }

  it('maakt de bronnen van een patch', () => {
    expect(commitPatch('abc')).toEqual({ kind: PatchKind.PatchCommit, from: 'abc', to: '' });
    expect(diffPatch('a', 'b')).toEqual({ kind: PatchKind.PatchDiff, from: 'a', to: 'b' });
    expect(stagedPatch().kind).toBe(PatchKind.PatchStaged);
  });

  it('kopieert de patch stil naar het klembord', async () => {
    backend.getPatch.mockResolvedValue({ text: 'From abc\n---\n', lossy: false, name: 'abc.patch', empty: false });

    await actions.copy(commitPatch('abc'));

    expect(backend.getPatch).toHaveBeenCalledWith(REPOSITORY.root, commitPatch('abc'));
    expect(copied).toEqual(['From abc\n---\n']);
    expect(document.querySelector('.cdk-dialog-container')).toBeNull();
  });

  it('zegt dat er niets te kopiëren is, en kopieert geen tekst die niet klopt', async () => {
    backend.getPatch.mockResolvedValue({ text: '', lossy: false, name: 'staged-changes.patch', empty: true });
    void actions.copy(stagedPatch());
    await vi.waitFor(() => expect(dialogText()).toContain('The patch is empty'));
    document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = ''));

    backend.getPatch.mockResolvedValue({ text: 'caf\uFFFD', lossy: true, name: 'x.patch', empty: false });
    void actions.copy(commitPatch('abc'));
    await vi.waitFor(() => expect(dialogText()).toContain('not UTF-8'));

    expect(copied).toEqual([]);
  });

  it('slaat op in het bestand dat de gebruiker kiest, en doet niets bij annuleren', async () => {
    backend.getPatch.mockResolvedValue({ text: 'diff\n', lossy: false, name: 'abc-fix.patch', empty: false });
    backend.chooseSaveFile.mockResolvedValueOnce(null);

    await actions.save(commitPatch('abc'));
    expect(backend.chooseSaveFile).toHaveBeenCalledWith('Save patch', 'abc-fix.patch');
    expect(backend.savePatch).not.toHaveBeenCalled();

    backend.chooseSaveFile.mockResolvedValueOnce('/home/jan/abc-fix.patch');
    await actions.save(commitPatch('abc'));
    expect(backend.savePatch).toHaveBeenCalledWith(REPOSITORY.root, commitPatch('abc'), '/home/jan/abc-fix.patch');
  });

  it('zegt in gewone woorden waarom het niet lukte', async () => {
    backend.getPatch.mockRejectedValue(new AppError('patch_too_large', ''));

    void actions.save(diffPatch('a', 'b'));

    await vi.waitFor(() => expect(dialogText()).toContain('larger than 32 MB'));
    expect(backend.chooseSaveFile).not.toHaveBeenCalled();
  });
});
