import { TestBed } from '@angular/core/testing';

import { createFakeBackend, FakeBackend, operation, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { healthReport } from '../../testing/fake-health';
import { AppError } from '../wails/app-error';
import { AutoHealth } from '../wails/backend';
import { HEALTH_DELAY_MS, HealthStore } from './health-store';
import { RepositoryStore } from './repository-store';

const WARNING = { caseCollisions: { groups: [{ paths: ['A/', 'a/'] }], count: 1 } };

function healthAuto(): AutoHealth {

  return { skipped: false, report: healthReport() };
}

describe('HealthStore', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    vi.useFakeTimers();
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => vi.useRealTimers());

  async function open(): Promise<HealthStore> {

    const store = TestBed.inject(HealthStore);

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    TestBed.tick();

    return store;
  }

  it('controleert even na het openen en meldt een waarschuwing', async () => {
    backend.autoCheckHealth.mockReturnValue(operation({ skipped: false, report: healthReport(WARNING) }));
    const store = await open();

    expect(backend.autoCheckHealth).not.toHaveBeenCalled();

    await vi.advanceTimersByTimeAsync(HEALTH_DELAY_MS);

    expect(backend.autoCheckHealth).toHaveBeenCalledWith(REPOSITORY.root);
    expect(store.finding()).toEqual({ root: REPOSITORY.root, titles: ['Names that differ only in case'] });

    store.dismiss(REPOSITORY.root);
    expect(store.finding()).toBeNull();
  });

  it('blijft stil als alles goed is, ook bij een opmerking', async () => {
    backend.autoCheckHealth.mockReturnValue(operation({ skipped: false, report: healthReport({ longPaths: { enabled: true, count: 1, paths: [{ path: 'x', length: 300 }] } }) }));
    const store = await open();

    await vi.advanceTimersByTimeAsync(HEALTH_DELAY_MS);

    expect(backend.autoCheckHealth).toHaveBeenCalled();
    expect(store.finding()).toBeNull();
  });

  it('meldt niets bij een overgeslagen grote repository of een mislukte controle', async () => {
    backend.autoCheckHealth.mockReturnValueOnce(operation({ skipped: true, report: healthReport(WARNING) }));
    const store = await open();

    await vi.advanceTimersByTimeAsync(HEALTH_DELAY_MS);

    expect(store.finding()).toBeNull();

    backend.autoCheckHealth.mockReturnValueOnce(operation(healthAuto(), new AppError('git_failed', 'kapot')));
    backend.openRepository.mockResolvedValueOnce({ ...REPOSITORY, root: 'C:/code/andere' });
    await TestBed.inject(RepositoryStore).open('C:/code/andere');
    TestBed.tick();
    await vi.advanceTimersByTimeAsync(HEALTH_DELAY_MS);

    expect(store.finding()).toBeNull();
  });

  it('controleert een repository hooguit één keer per sessie', async () => {
    backend.autoCheckHealth.mockReturnValue(operation({ skipped: false, report: healthReport() }));
    const repositories = TestBed.inject(RepositoryStore);

    await open();
    await vi.advanceTimersByTimeAsync(HEALTH_DELAY_MS);
    expect(backend.autoCheckHealth).toHaveBeenCalledTimes(1);

    // Opnieuw openen of terugwisselen controleert niet nog eens.
    await repositories.open(REPOSITORY.root);
    TestBed.tick();
    await vi.advanceTimersByTimeAsync(HEALTH_DELAY_MS * 2);

    expect(backend.autoCheckHealth).toHaveBeenCalledTimes(1);
  });

  it('breekt een lopende controle af als de gebruiker wisselt of sluit', async () => {
    const cancel = vi.fn();

    backend.autoCheckHealth.mockReturnValue({ result: new Promise<never>(() => undefined), cancel });
    await open();
    await vi.advanceTimersByTimeAsync(HEALTH_DELAY_MS);

    expect(backend.autoCheckHealth).toHaveBeenCalledTimes(1);

    await TestBed.inject(RepositoryStore).close();
    TestBed.tick();

    expect(cancel).toHaveBeenCalled();
  });

  it('laat een lopende controle doorlopen als er intussen gecommit wordt', async () => {
    const cancel = vi.fn();

    backend.autoCheckHealth.mockReturnValue({ result: new Promise<never>(() => undefined), cancel });
    await open();
    await vi.advanceTimersByTimeAsync(HEALTH_DELAY_MS);

    TestBed.inject(RepositoryStore).updateHead(REPOSITORY.root, { ...REPOSITORY.head, commit: 'f'.repeat(40) });
    TestBed.tick();
    await vi.advanceTimersByTimeAsync(HEALTH_DELAY_MS * 2);

    expect(cancel).not.toHaveBeenCalled();
    expect(backend.autoCheckHealth).toHaveBeenCalledTimes(1);
  });

  it('start niet als de repository binnen de vertraging weer sluit', async () => {
    await open();
    await TestBed.inject(RepositoryStore).close();
    TestBed.tick();
    await vi.advanceTimersByTimeAsync(HEALTH_DELAY_MS * 2);

    expect(backend.autoCheckHealth).not.toHaveBeenCalled();
  });
});
