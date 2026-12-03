import { TestBed } from '@angular/core/testing';

import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { AppError } from '../wails/app-error';
import { CommitMessage } from '../wails/backend';
import { CommitStore } from './commit-store';
import { ConflictStore } from './conflict-store';
import { RepositoryStore } from './repository-store';
import { ReproStore } from './repro-store';
import { RoutineStore } from './routine-store';
import { TaskQueueStore } from './task-queue-store';

const OTHER = '/work/ander';

/** Wat bij een repository hoort, mag niet meekomen naar een andere; en een geslaagde herlading wist een oude fout. */
describe('Stores bij een andere repository', () => {
  let backend: FakeBackend;

  beforeEach(async () => {
    backend = createFakeBackend();
    backend.openRepository.mockImplementation((path) => Promise.resolve({ ...REPOSITORY, root: path }));
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    await open(REPOSITORY.root);
  });

  async function open(root: string): Promise<void> {

    await TestBed.inject(RepositoryStore).open(root);
    TestBed.tick();
  }

  it('wist de commitfout', async () => {
    backend.commit.mockRejectedValue(new AppError('unknown', 'pre-commit'));
    const store = TestBed.inject(CommitStore);

    TestBed.tick();
    await store.commit('bericht', false);
    expect(store.error()).not.toBeNull();

    await open(OTHER);

    expect(store.error()).toBeNull();
  });

  it('geeft een voorstel of fout die te laat komt niet meer door', async () => {
    let answer: (message: CommitMessage) => void = () => undefined;

    backend.suggestCommitMessage.mockReturnValue(new Promise((resolve) => (answer = resolve)));
    const store = TestBed.inject(CommitStore);
    const suggestion = store.suggest();

    await open(OTHER);
    answer({ summary: 'van de eerste', description: '', provider: 'claude', model: 'm' });

    expect(await suggestion).toBeNull();
    expect(store.suggestError()).toBeNull();
  });

  it('laat de rerere-stand van de vorige repository niet winnen', async () => {
    let answer: (remember: boolean) => void = () => undefined;

    backend.rememberResolutions.mockImplementation((root) => (root === OTHER ? Promise.resolve(false) : new Promise((resolve) => (answer = resolve))));
    const store = TestBed.inject(ConflictStore);

    TestBed.tick();
    await open(OTHER);
    answer(true);
    await Promise.resolve();

    expect(store.remembering()).toBe(false);
  });

  it('wist de fout van een mislukte zoektocht', async () => {
    backend.runRepro.mockRejectedValue(new AppError('invalid_argument', 'a script is required'));
    const store = TestBed.inject(ReproStore);

    await store.start('', '', 'abc', false);
    expect(store.error()).not.toBeNull();

    await open(OTHER);

    expect(store.error()).toBeNull();
  });

  it('wist de laadfout van de routines zodra laden weer lukt', async () => {
    backend.routines.mockRejectedValueOnce(new AppError('unknown', 'even niet'));
    const store = TestBed.inject(RoutineStore);

    TestBed.tick();
    await vi.waitFor(() => expect(store.error()).not.toBeNull());
    await store.load();

    expect(store.error()).toBeNull();
  });

  it('wist de laadfout van de taakrij zodra laden weer lukt', async () => {
    backend.taskQueue.mockRejectedValueOnce(new AppError('unknown', 'even niet'));
    const store = TestBed.inject(TaskQueueStore);

    TestBed.tick();
    await vi.waitFor(() => expect(store.error()).not.toBeNull());
    await store.load();

    expect(store.error()).toBeNull();
  });
});
