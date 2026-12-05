import { Dialog } from '@angular/cdk/dialog';
import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { openSkippedFiles } from './skipped-files-dialog';

describe('SkippedFilesDialog', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  const text = () => document.querySelector('app-skipped-files-dialog')?.textContent ?? '';

  it('toont de bestanden en volgt er een weer', async () => {
    backend.skippedFiles.mockResolvedValueOnce(['config/lokaal.json']).mockResolvedValue([]);
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    openSkippedFiles(TestBed.inject(Dialog));
    await vi.waitFor(() => expect(text()).toContain('config/lokaal.json'));

    [...document.querySelectorAll<HTMLButtonElement>('app-skipped-files-dialog button')].find((b) => b.textContent?.trim() === 'Track again')?.click();

    await vi.waitFor(() => expect(text()).toContain('No file is ignored this way.'));
    expect(backend.trackAgain).toHaveBeenCalledWith(REPOSITORY.root, ['config/lokaal.json']);
  });
});
