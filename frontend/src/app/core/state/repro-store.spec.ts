import { TestBed } from '@angular/core/testing';

import { AppError } from '../wails/app-error';
import { reproState } from '../../testing/bisect-fixture';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { ReproPhase } from '../wails/backend';
import { RepositoryStore } from './repository-store';
import { ReproStore } from './repro-store';

describe('ReproStore', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  async function open(): Promise<ReproStore> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    TestBed.tick();

    return TestBed.inject(ReproStore);
  }

  describe('met een nepklok', () => {
    afterEach(() => {
      vi.useRealTimers();
    });

    it('vraagt de stand van een lopende zoektocht steeds opnieuw op, tot hij klaar is', async () => {
      backend.reproStatus.mockResolvedValue(reproState());
      const store = await open();

      // De klok pas nu nep: de poll begint zodra de lopende stand geladen is.
      vi.useFakeTimers();
      await store.load();
      TestBed.tick();
      expect(store.running()).toBe(true);

      const calls = backend.reproStatus.mock.calls.length;

      await vi.advanceTimersByTimeAsync(3000);
      expect(backend.reproStatus.mock.calls.length).toBe(calls + 3);

      backend.reproStatus.mockResolvedValue(reproState({ running: false, phase: ReproPhase.ReproCancelled }));
      await vi.advanceTimersByTimeAsync(1000);
      TestBed.tick();
      expect(store.running()).toBe(false);

      const settled = backend.reproStatus.mock.calls.length;

      await vi.advanceTimersByTimeAsync(5000);
      expect(backend.reproStatus.mock.calls.length).toBe(settled);
    });
  });

  it('start met bevestiging en laadt daarna de stand', async () => {
    const store = await open();

    expect(await store.start('npm test', ' feature ', ' abc ', false)).toBe(true);

    expect(backend.runRepro).toHaveBeenCalledWith(REPOSITORY.root, 'npm test', 'feature', 'abc', true, false);
    expect(backend.reproStatus).toHaveBeenCalled();
  });

  it('bewaart de fout van een mislukte start', async () => {
    backend.runRepro.mockRejectedValue(new AppError('invalid_argument', 'a script is required'));
    const store = await open();

    expect(await store.start('', '', 'abc', false)).toBe(false);

    expect(store.error()?.code).toBe('invalid_argument');
  });
});
