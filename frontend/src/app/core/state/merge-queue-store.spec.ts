import { TestBed } from '@angular/core/testing';

import { agentWorktree, createFakeBackend, FakeBackend, mergeQueueList, provideFakeBackend, queueItem, REPOSITORY } from '../../testing/fake-backend';
import { lastErrorToast, messageOf } from '../../testing/toasts';
import { AppError } from '../wails/app-error';
import { MergeQueueStore } from './merge-queue-store';
import { RepositoryStore } from './repository-store';

describe('MergeQueueStore', () => {
  let backend: FakeBackend;
  let store: MergeQueueStore;

  async function open(): Promise<void> {

    store = TestBed.inject(MergeQueueStore);
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    TestBed.tick();
    await vi.waitFor(() => expect(backend.mergeQueue).toHaveBeenCalledWith(REPOSITORY.root));
  }

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  it('laadt de rij, en opnieuw als Go een verandering meldt of de basis verschuift', async () => {
    backend.mergeQueue.mockResolvedValue(mergeQueueList([queueItem('one')], 'task test'));
    await open();

    await vi.waitFor(() => expect(store.items().map((item) => item.name)).toEqual(['one']));
    expect(store.testCommand()).toBe('task test');
    expect(store.itemOf(agentWorktree('one'))?.name).toBe('one');
    expect(store.itemOf(agentWorktree('two'))).toBeNull();

    backend.mergeQueue.mockClear();
    backend.emitMergeQueue(REPOSITORY.root);
    await vi.waitFor(() => expect(backend.mergeQueue).toHaveBeenCalledTimes(1));

    backend.emitRepositoryChanged(REPOSITORY.root);
    await vi.waitFor(() => expect(backend.mergeQueue).toHaveBeenCalledTimes(2));
  });

  it('voert acties uit en laadt daarna opnieuw; een fout blijft staan tot hij weg mag', async () => {
    await open();
    backend.mergeQueue.mockClear();

    expect(await store.enqueue(agentWorktree('one'))).toBe(true);
    expect(backend.enqueueMerge).toHaveBeenCalledWith(REPOSITORY.root, agentWorktree('one').path);
    expect(backend.mergeQueue).toHaveBeenCalled();

    expect(await store.setTestCommand('  go test ./...  ')).toBe(true);
    expect(backend.setTestCommand).toHaveBeenCalledWith(REPOSITORY.root, 'go test ./...');

    backend.landMerge.mockRejectedValueOnce(new AppError('queue_stale', 'agent/one'));
    expect(await store.land(queueItem('one'))).toBe(false);
    expect(lastErrorToast()?.message).toBe(messageOf('queue_stale'));
  });

  it('weigert Land als een tegenspeler een test vond, en landt wel met landAnyway', async () => {
    await open();
    backend.landMerge.mockRejectedValueOnce(new AppError('queue_adversary', 'agent/one'));

    expect(await store.land(queueItem('one'))).toBe(false);
    expect(lastErrorToast()?.message).toBe(messageOf('queue_adversary'));
    expect(backend.landMergeAnyway).not.toHaveBeenCalled();

    expect(await store.landAnyway(queueItem('one'))).toBe(true);
    expect(backend.landMergeAnyway).toHaveBeenCalledWith(REPOSITORY.root, queueItem('one').path);
  });

  it('onthoudt of een klaar item na Land niet opnieuw getest wordt, en bewaart de keuze via Go', async () => {
    backend.mergeQueue.mockResolvedValue(mergeQueueList([], '', 0, { skipRetest: true }));
    await open();

    await vi.waitFor(() => expect(store.skipRetest()).toBe(true));

    expect(await store.setSkipRetest(false)).toBe(true);
    expect(backend.setSkipRetest).toHaveBeenCalledWith(REPOSITORY.root, false);
  });

  it('test standaard één branch tegelijk, en bewaart de diepte van de merge-trein via Go', async () => {
    await open();

    await vi.waitFor(() => expect(store.speculativeDepth()).toBe(1));

    backend.mergeQueue.mockResolvedValue(mergeQueueList([], '', 0, { speculativeDepth: 2 }));
    expect(await store.setSpeculativeDepth(2)).toBe(true);
    expect(backend.setSpeculativeDepth).toHaveBeenCalledWith(REPOSITORY.root, 2);
    await vi.waitFor(() => expect(store.speculativeDepth()).toBe(2));
  });

  it('meldt de smell possible secret standaard, en bewaart het afzetten via Go', async () => {
    await open();

    await vi.waitFor(() => expect(store.secretSmell()).toBe(true));

    expect(await store.setSecretSmell(false)).toBe(true);
    expect(backend.setSecretSmell).toHaveBeenCalledWith(REPOSITORY.root, false);
  });

  it('draait de snelle ronde standaard niet, en bewaart het aanzetten via Go', async () => {
    await open();

    await vi.waitFor(() => expect(backend.mergeQueue).toHaveBeenCalled());
    expect(store.quickRound()).toBe(false);

    backend.mergeQueue.mockResolvedValue(mergeQueueList([], '', 0, { quickRound: true }));
    expect(await store.setQuickRound(true)).toBe(true);
    expect(backend.setQuickRound).toHaveBeenCalledWith(REPOSITORY.root, true);
    await vi.waitFor(() => expect(store.quickRound()).toBe(true));
  });

  it('stelt een testcommando voor; lukt dat niet, dan is er gewoon geen voorstel', async () => {
    await open();

    backend.suggestTestCommand.mockResolvedValueOnce({ command: 'go test ./...', from: ['go.mod'] });
    expect(await store.suggestTestCommand()).toEqual({ command: 'go test ./...', from: ['go.mod'] });
    expect(backend.suggestTestCommand).toHaveBeenCalledWith(REPOSITORY.root);

    backend.suggestTestCommand.mockRejectedValueOnce(new AppError('internal', 'kapot'));
    expect(await store.suggestTestCommand()).toBeNull();
    expect(lastErrorToast()).toBeUndefined();
  });

  it('geeft de agent de opdracht en zegt hoe die aankwam; een fout blijft staan', async () => {
    await open();

    const item = queueItem('one', { feedback: 'Fix the tests.' });

    backend.sendQueueFeedback.mockResolvedValueOnce({ sent: true, terminal: 'terminal-1', prompt: 'Fix the tests.' });
    expect(await store.sendFeedback(item)).toEqual({ sent: true, terminal: 'terminal-1', prompt: 'Fix the tests.' });
    expect(backend.sendQueueFeedback).toHaveBeenCalledWith(REPOSITORY.root, item.path);

    backend.sendQueueFeedback.mockRejectedValueOnce(new AppError('no_queue_feedback', 'agent/one'));
    expect(await store.sendFeedback(item)).toBeNull();
    expect(lastErrorToast()?.message).toBe(messageOf('no_queue_feedback'));
  });
});
