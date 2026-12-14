import { TestBed } from '@angular/core/testing';

import { createFakeBackend, FakeBackend, lessonList, provideFakeBackend, queueItem, REPOSITORY } from '../../testing/fake-backend';
import { LessonEvent } from '../wails/backend';
import { LessonStore } from './lesson-store';
import { MergeQueueStore } from './merge-queue-store';
import { RepositoryStore } from './repository-store';

function lessonEvent(id: string, overrides: Partial<LessonEvent> = {}): LessonEvent {

  return { id, kind: 'rejected', at: new Date(2026, 10, 21), branch: `agent/${id}`, note: 'Used fmt.Println', files: ['a.go'], smells: [], ...overrides };
}

describe('LessonStore', () => {
  let backend: FakeBackend;
  let store: LessonStore;

  async function open(): Promise<void> {

    store = TestBed.inject(LessonStore);
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    TestBed.tick();
    await vi.waitFor(() => expect(backend.lessons).toHaveBeenCalledWith(REPOSITORY.root));
  }

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  it('laadt de notities en de regels, en opnieuw als de wachtrij verandert', async () => {
    backend.lessons.mockResolvedValue(lessonList([lessonEvent('1')]));
    await open();

    await vi.waitFor(() => expect(store.events().map((event) => event.id)).toEqual(['1']));
    expect(store.rules()).toEqual([]);

    backend.lessons.mockResolvedValue(lessonList([], [], [{ text: 'Use tabs.', added: new Date(2026, 11, 14) }]));
    backend.emitMergeQueue(REPOSITORY.root);
    await vi.waitFor(() => expect(store.rules().map((rule) => rule.text)).toEqual(['Use tabs.']));
  });

  it('haalt een gebeurtenis weg en laadt opnieuw', async () => {
    await open();
    backend.lessons.mockClear();

    expect(await store.remove(lessonEvent('1'))).toBe(true);
    expect(backend.removeLesson).toHaveBeenCalledWith(REPOSITORY.root, '1');
    expect(backend.lessons).toHaveBeenCalled();
  });

  it('geeft de regel van Claude, en een fout aan de aanroeper', async () => {
    await open();

    backend.suggestRules.mockResolvedValueOnce({ file: 'CLAUDE.md', rule: 'Use the logger.', diff: '' });
    expect(await store.phrase('Used fmt.Println')).toBe('Use the logger.');
    expect(backend.suggestRules).toHaveBeenCalledWith(REPOSITORY.root, 'Used fmt.Println');

    backend.suggestRules.mockRejectedValueOnce(new Error('no key'));
    await expect(store.phrase('Used fmt.Println')).rejects.toThrow('no key');
  });

  it('wordt bijgewerkt na een afwijzing of notitie in de wachtrij', async () => {
    const queue = TestBed.inject(MergeQueueStore);
    await open();
    await vi.waitFor(() => expect(backend.mergeQueue).toHaveBeenCalled());
    backend.lessons.mockClear();

    expect(await queue.reject(queueItem('one'), '  Skipped a test  ')).toBe(true);
    expect(backend.rejectMerge).toHaveBeenCalledWith(REPOSITORY.root, queueItem('one').path, 'Skipped a test');

    expect(await queue.noteRound(queueItem('one'), ' fmt.Println again ')).toBe(true);
    expect(backend.noteQueueRound).toHaveBeenCalledWith(REPOSITORY.root, queueItem('one').path, 'fmt.Println again');
    expect(backend.lessons).toHaveBeenCalled();
  });
});
