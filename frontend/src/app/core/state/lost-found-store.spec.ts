import { TestBed } from '@angular/core/testing';

import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { reflogEntry } from '../../testing/fake-reflog';
import { LostFoundStore, reflogReason } from './lost-found-store';
import { RepositoryStore } from './repository-store';

describe('reflogReason', () => {
  it('zegt waarom de ref verschoof, in de woorden van git', () => {
    expect(reflogReason(reflogEntry('a', { action: 'reset', message: 'moving to HEAD~1' }))).toBe('reset: moving to HEAD~1');
    expect(reflogReason(reflogEntry('a', { action: 'checkout', message: 'moving from main to feature' }))).toBe('checkout: moving from main to feature');
    // Bij een commit is de rest het onderwerp, en dat staat er al.
    expect(reflogReason(reflogEntry('a', { action: 'commit (amend)', message: 'Onderwerp' }))).toBe('commit (amend)');
    expect(reflogReason(reflogEntry('a', { action: 'branch', message: '' }))).toBe('branch');
    // Een volledige hash wordt kort; een kortere of een woord met hex-letters blijft staan.
    expect(reflogReason(reflogEntry('a', { action: 'reset', message: `moving to ${'d8e93a9'.padEnd(40, '5')}` }))).toBe('reset: moving to d8e93a9');
    expect(reflogReason(reflogEntry('a', { action: 'branch', message: `Created from ${'abc1234'.padEnd(40, 'f')}` }))).toBe('branch: Created from abc1234');
    expect(reflogReason(reflogEntry('a', { action: 'reset', message: 'moving to deadbeef' }))).toBe('reset: moving to deadbeef');
    // git update-ref zonder -m.
    expect(reflogReason(reflogEntry('a', { action: '', message: '' }))).toBe('updated');
  });
});

describe('LostFoundStore', () => {
  let backend: FakeBackend;
  let store: LostFoundStore;

  const lost = reflogEntry('aaaaaaa', { subject: 'Weg', message: 'Weg', lost: true, time: new Date('2026-11-19T10:00:03Z') });
  const reset = reflogEntry('bbbbbbb', { action: 'reset', message: 'moving to HEAD~1', time: new Date('2026-11-19T10:00:04Z') });
  const onMain = reflogEntry('aaaaaaa', { ref: 'main', subject: 'Weg', message: 'Weg', lost: true, time: new Date('2026-11-19T10:00:03Z') });
  const onFeature = reflogEntry('ccccccc', { ref: 'feature', action: 'branch', message: 'Created from HEAD' });

  beforeEach(async () => {
    backend = createFakeBackend();
    backend.reflog.mockResolvedValue({ entries: [reset, lost, onMain, onFeature], limited: false });
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    store = TestBed.inject(LostFoundStore);
  });

  async function activate(): Promise<void> {

    store.activate();
    await vi.waitFor(() => expect(store.loaded()).toBe(true));
  }

  it('laadt pas bij het eerste tonen, en daarna bij elke wijziging in de repository', async () => {
    backend.emitRepositoryChanged(REPOSITORY.root);

    expect(backend.reflog).not.toHaveBeenCalled();

    await activate();

    expect(backend.reflog).toHaveBeenCalledWith(REPOSITORY.root);
    expect(store.entries()).toHaveLength(4);

    // Een reset in de terminal: de watcher meldt het, en de nieuwe regel staat erbij.
    backend.reflog.mockResolvedValue({ entries: [reflogEntry('ddddddd', { action: 'reset', message: 'moving to HEAD~2' }), reset, lost, onMain], limited: false });
    backend.emitRepositoryChanged(REPOSITORY.root);

    await vi.waitFor(() => expect(store.entries()[0].hash.startsWith('ddddddd')).toBe(true));
  });

  it('noemt HEAD eerst, dan de branches op naam, en telt elke verloren commit één keer', async () => {
    await activate();

    expect(store.refs()).toEqual(['HEAD', 'feature', 'main']);
    expect(store.lostCount()).toBe(1);
  });

  it('filtert op ref en op alleen de verloren commits', async () => {
    await activate();

    store.setRef('main');

    expect(store.shown()).toEqual([onMain]);

    store.setRef('');
    store.setOnlyLost(true);

    expect(store.shown()).toEqual([lost, onMain]);

    // Een branch die verdwijnt (verwijderd, of zijn regels te oud): dan weer alle refs.
    store.setOnlyLost(false);
    store.setRef('feature');
    backend.reflog.mockResolvedValue({ entries: [reset, lost], limited: false });
    await store.reload();

    expect(store.ref()).toBe('');
    expect(store.shown()).toEqual([reset, lost]);
  });

  it('laadt de commit van de gekozen regel, en niet opnieuw voor een regel met dezelfde commit', async () => {
    await activate();

    store.select(lost);
    await vi.waitFor(() => expect(store.details()?.hash).toBe(lost.hash));
    await vi.waitFor(() => expect(backend.commitDiff).toHaveBeenCalledWith(REPOSITORY.root, lost.hash, 'a.txt', '', false));

    store.select(onMain);

    expect(store.selected()).toEqual(onMain);
    expect(backend.commitDetails).toHaveBeenCalledTimes(1);

    store.select(reset);
    await vi.waitFor(() => expect(store.details()?.hash).toBe(reset.hash));
    expect(backend.commitDetails).toHaveBeenCalledTimes(2);
  });

  it('houdt de gekozen regel na een verversing, en laat hem los als hij weg is', async () => {
    await activate();
    store.select(onMain);
    await vi.waitFor(() => expect(store.details()).not.toBeNull());

    backend.reflog.mockResolvedValue({ entries: [reflogEntry('ddddddd'), reset, lost, onMain], limited: false });
    await store.reload();

    expect(store.selected()).toEqual(onMain);

    backend.reflog.mockResolvedValue({ entries: [reset], limited: false });
    await store.reload();

    expect(store.selected()).toBeNull();
    expect(store.details()).toBeNull();
  });

  it('toont een fout van de backend', async () => {
    backend.reflog.mockRejectedValue(new Error('kapot'));
    store.activate();

    await vi.waitFor(() => expect(store.error()).not.toBeNull());
    expect(store.loaded()).toBe(false);
  });
});
