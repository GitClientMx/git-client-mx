import { TestBed } from '@angular/core/testing';

import { createFakeBackend, FakeBackend, lessonList, provideFakeBackend, queueItem, REPOSITORY } from '../../testing/fake-backend';
import { lastErrorToast, messageOf } from '../../testing/toasts';
import { AppError } from '../wails/app-error';
import { LessonCandidate, LessonEvent } from '../wails/backend';
import { LessonStore } from './lesson-store';
import { MergeQueueStore } from './merge-queue-store';
import { RepositoryStore } from './repository-store';

function lessonEvent(id: string, overrides: Partial<LessonEvent> = {}): LessonEvent {

  return { id, kind: 'rejected', at: new Date(2026, 10, 21), branch: `agent/${id}`, note: 'Used fmt.Println', files: ['a.go'], smells: [], ...overrides };
}

function candidate(count: number, overrides: Partial<LessonCandidate> = {}): LessonCandidate {

  return { key: 'file:a.go', kind: 'file', label: 'a.go', eventIds: ['1', '2', '3'].slice(0, count), count, enough: count >= 3, ...overrides };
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

  it('laadt de gebeurtenissen en de kandidaten, en opnieuw als de wachtrij verandert', async () => {
    backend.lessons.mockResolvedValue(lessonList([lessonEvent('2'), lessonEvent('1')], [candidate(2)]));
    await open();

    await vi.waitFor(() => expect(store.events().map((event) => event.id)).toEqual(['2', '1']));
    expect(store.candidates()).toHaveLength(1);
    expect(store.canSuggest()).toBe(false);

    backend.lessons.mockResolvedValue(lessonList([lessonEvent('3'), lessonEvent('2'), lessonEvent('1')], [candidate(3)]));
    backend.emitMergeQueue(REPOSITORY.root);
    await vi.waitFor(() => expect(store.canSuggest()).toBe(true));
  });

  it('haalt een gebeurtenis weg en laadt opnieuw', async () => {
    await open();
    backend.lessons.mockClear();

    expect(await store.remove(lessonEvent('1'))).toBe(true);
    expect(backend.removeLesson).toHaveBeenCalledWith(REPOSITORY.root, '1');
    expect(backend.lessons).toHaveBeenCalled();
  });

  it('vraagt om regels en bewaart het voorstel; een fout blijft staan tot hij weg mag', async () => {
    await open();

    backend.suggestRules.mockResolvedValueOnce({ file: 'CLAUDE.md', rules: [{ rule: 'Use the logger.', sources: ['1', '2', '3'] }], diff: '--- a/CLAUDE.md' });
    expect(await store.suggest()).toBe(true);
    expect(backend.suggestRules).toHaveBeenCalledWith(REPOSITORY.root);
    expect(store.suggestion()?.rules[0].rule).toBe('Use the logger.');

    store.dismissSuggestion();
    expect(store.suggestion()).toBeNull();

    backend.suggestRules.mockRejectedValueOnce(new AppError('assistant_no_recurring', ''));
    expect(await store.suggest()).toBe(false);
    expect(lastErrorToast()?.message).toBe(messageOf('assistant_no_recurring'));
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
