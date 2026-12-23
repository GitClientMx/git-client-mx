import { TestBed } from '@angular/core/testing';

import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { RepositoryStore } from './repository-store';
import { ScheduleStore } from './schedule-store';

describe('ScheduleStore', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  async function open(): Promise<ScheduleStore> {

    const store = TestBed.inject(ScheduleStore);

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    TestBed.tick();
    await vi.waitFor(() => expect(backend.scheduleOverview).toHaveBeenCalledWith(REPOSITORY.root));

    return store;
  }

  it('vraagt het overzicht niet opnieuw na een commit', async () => {
    await open();

    backend.scheduleOverview.mockClear();
    backend.scheduleLimits.mockClear();
    TestBed.inject(RepositoryStore).updateHead(REPOSITORY.root, { ...REPOSITORY.head, commit: 'f'.repeat(40) });
    TestBed.tick();

    expect(backend.scheduleOverview).not.toHaveBeenCalled();
    expect(backend.scheduleLimits).not.toHaveBeenCalled();
  });

  it('zet geen timer terwijl het venster verborgen is', async () => {
    vi.spyOn(document, 'hidden', 'get').mockReturnValue(true);
    const interval = vi.spyOn(window, 'setInterval');

    try {
      await open();

      expect(interval).not.toHaveBeenCalledWith(expect.any(Function), 60_000);
    } finally {
      vi.restoreAllMocks();
    }
  });
});
