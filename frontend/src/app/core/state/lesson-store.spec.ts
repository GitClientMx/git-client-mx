import { TestBed } from '@angular/core/testing';

import { createFakeBackend, FakeBackend, lessonList, provideFakeBackend, queueItem, REPOSITORY } from '../../testing/fake-backend';
import { lastErrorText, lastSuccessText } from '../../testing/toasts';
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

  it('onthoudt de regel ook als de commit mislukt, en zegt dat je hem zelf commit', async () => {
    await open();
    backend.commit.mockRejectedValue(new Error('the hook said no'));

    expect(await store.add('Run the tests.', 'You did not run them', true, '7')).toBe(true);

    // Onthouden vóór de commit: de regel staat al in CLAUDE.md, dus opnieuw proberen mag hem er niet nog eens in zetten.
    expect(backend.adoptRule).toHaveBeenCalledWith(REPOSITORY.root, 'Run the tests.', 'You did not run them', '7');
    expect(backend.adoptRule.mock.invocationCallOrder[0]).toBeLessThan(backend.stage.mock.invocationCallOrder[0]);
    expect(backend.applyPatch).toHaveBeenCalledTimes(1);
    expect(lastErrorText()).toContain('Added the rule to CLAUDE.md, but the commit failed');
    expect(lastErrorText()).toContain('Commit it yourself in Changes.');
    expect(lastSuccessText()).toBe('');
  });

  it('zegt het als onthouden mislukt, in plaats van alleen dat het lukte', async () => {
    await open();
    backend.adoptRule.mockRejectedValue(new Error('disk full'));

    expect(await store.add('Run the tests.', 'You did not run them', false, '7')).toBe(true);

    expect(lastErrorText()).toContain('Added the rule to CLAUDE.md, but the app could not record it');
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
