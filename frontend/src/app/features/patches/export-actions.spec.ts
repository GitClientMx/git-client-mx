import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { lastErrorText } from '../../testing/toasts';
import { AppError } from '../../core/wails/app-error';
import { exportName, PatchActions } from './patch-actions';

describe('exporteren als archief of bundle', () => {
  let backend: FakeBackend;
  let actions: PatchActions;

  beforeEach(async () => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    actions = TestBed.inject(PatchActions);
  });

  it('stelt een naam voor met de map, zonder tekens die niet in een bestandsnaam mogen', () => {
    expect(exportName('C:/projects/demo', 'feature/x', 'zip')).toBe('demo-feature-x.zip');
    expect(exportName('C:\\projects\\demo\\', '', 'bundle')).toBe('demo.bundle');
  });

  it('bewaart op de gekozen plek, en doet niets als de dialoog gesloten wordt', async () => {
    await actions.bundle('refs/heads/main', 'main');
    expect(backend.saveBundle).not.toHaveBeenCalled();

    backend.chooseSaveFile.mockResolvedValue('D:/uit/werk.zip');
    await actions.archive('abc', 'v1');

    expect(backend.chooseSaveFile).toHaveBeenLastCalledWith('Export as archive', expect.stringContaining('-v1.zip'));
    expect(backend.saveArchive).toHaveBeenCalledWith(REPOSITORY.root, 'abc', 'D:/uit/werk.zip');
  });

  it('meldt waarom het niet lukte', async () => {
    backend.chooseSaveFile.mockResolvedValue('D:/uit/werk.rar');
    backend.saveArchive.mockRejectedValue(new AppError('invalid_argument', 'an archive ends in .zip'));

    await actions.archive('abc', 'v1');

    await vi.waitFor(() => expect(lastErrorText()).toContain('Could not save the file'));
  });
});
