import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { DiffPreferences } from '../../shared/diff/diff-preferences';
import { createFakeBackend, FakeBackend, provideFakeBackend } from '../../testing/fake-backend';
import { Backend, CommitFile, FileDiff, ImagePair } from '../wails/backend';
import { commitFileDiff, FilePane } from './file-pane';

const FILE = { path: 'a.ts', origPath: '' } as CommitFile;
const IMAGE = { path: 'logo.png', origPath: '' } as CommitFile;
const TEXT = { binary: false, lfs: null } as FileDiff;

describe('FilePane', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    localStorage.clear();
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  it('haalt de diff van het gekozen bestand op uit wat er nu gekozen is, en maakt het paneel leeg zonder', async () => {

    const hash = signal<string | null>('abc');
    const pane = TestBed.runInInjectionContext(() => new FilePane<CommitFile>((file) => {
      const current = hash();

      return current === null ? null : commitFileDiff(TestBed.inject(Backend), '/repo', current, file);
    }));

    backend.commitDiff.mockResolvedValue(TEXT);
    pane.select(FILE);

    await vi.waitFor(() => expect(pane.diff()).toBe(TEXT));
    expect(pane.file()).toBe(FILE);
    expect(backend.commitDiff).toHaveBeenCalledWith('/repo', 'abc', 'a.ts', '', false);

    hash.set(null);
    pane.reload();

    expect(pane.diff()).toBeNull();
    expect(pane.file()).toBe(FILE);

    pane.select(null);
    expect(pane.file()).toBeNull();
  });

  it('haalt het gekozen bestand opnieuw op als witruimte negeren omgaat', async () => {

    const pane = TestBed.runInInjectionContext(() => new FilePane<CommitFile>((file) => commitFileDiff(TestBed.inject(Backend), '/repo', 'abc', file)));

    backend.commitDiff.mockResolvedValue(TEXT);
    pane.select(FILE);
    TestBed.tick();
    TestBed.inject(DiffPreferences).toggleWhitespace();
    TestBed.tick();

    await vi.waitFor(() => expect(backend.commitDiff).toHaveBeenLastCalledWith('/repo', 'abc', 'a.ts', '', true));
    expect(backend.commitDiff).toHaveBeenCalledTimes(2);
  });

  it('haalt bij een binaire afbeelding ook de twee plaatjes', async () => {

    const pane = TestBed.runInInjectionContext(() => new FilePane<CommitFile>((file) => commitFileDiff(TestBed.inject(Backend), '/repo', 'abc', file)));
    const images = { before: 'a', after: 'b', tooLarge: false } as ImagePair;

    backend.commitDiff.mockResolvedValue({ binary: true, lfs: null } as FileDiff);
    backend.commitImages.mockResolvedValue(images);
    pane.select(IMAGE);

    await vi.waitFor(() => expect(pane.images()).toEqual(images));
    expect(backend.commitImages).toHaveBeenCalledWith('/repo', 'abc', 'logo.png', '');
  });
});
