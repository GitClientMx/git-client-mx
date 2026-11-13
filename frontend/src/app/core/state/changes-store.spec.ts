import { TestBed } from '@angular/core/testing';

import { createFakeBackend, EMPTY_DIFF, FakeBackend, file, HEAD, provideFakeBackend, REPOSITORY, status } from '../../testing/fake-backend';
import { AppError } from '../wails/app-error';
import { ChangeKind, ConflictKind, DiffArea } from '../wails/backend';
import { ChangesStore } from './changes-store';
import { RepositoryStore } from './repository-store';

const ROOT = REPOSITORY.root;

describe('ChangesStore', () => {
  let backend: FakeBackend;
  let store: ChangesStore;
  let repositories: RepositoryStore;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    store = TestBed.inject(ChangesStore);
    repositories = TestBed.inject(RepositoryStore);
  });

  /** Opent de repository en wacht tot de eerste status en diff binnen zijn. */
  async function open(): Promise<void> {

    await repositories.open(ROOT);
    TestBed.tick();
    await store.refresh();
  }

  it('haalt de status op zodra een repository open is, en verdeelt de bestanden', async () => {
    backend.status.mockResolvedValue(
      status([
        file('beide.txt', { staged: ChangeKind.ChangeModified, unstaged: ChangeKind.ChangeModified }),
        file('nieuw.txt', { unstaged: ChangeKind.ChangeUntracked }),
        file('conflict.txt', { conflict: ConflictKind.ConflictBothModified }),
      ]),
    );

    await open();

    expect(backend.status).toHaveBeenCalledWith(ROOT);
    expect(store.staged().map((f) => f.path)).toEqual(['beide.txt']);
    expect(store.unstaged().map((f) => f.path)).toEqual(['beide.txt', 'nieuw.txt']);
    expect(store.conflicted().map((f) => f.path)).toEqual(['conflict.txt']);
  });

  it('kiest het eerste bestand en laadt de juiste diff', async () => {
    backend.status.mockResolvedValue(status([file('nieuw.txt', { unstaged: ChangeKind.ChangeUntracked })]));

    await open();

    expect(store.selection()).toEqual({ path: 'nieuw.txt', area: 'unstaged' });
    expect(backend.diff).toHaveBeenLastCalledWith(ROOT, 'nieuw.txt', '', DiffArea.AreaUntracked);
    expect(store.diff()).toEqual(EMPTY_DIFF);
  });

  it('geeft bij een gestagede hernoeming het oude pad mee', async () => {
    backend.status.mockResolvedValue(status([file('nieuw.txt', { origPath: 'oud.txt', staged: ChangeKind.ChangeRenamed })]));

    await open();

    expect(store.selection()).toEqual({ path: 'nieuw.txt', area: 'staged' });
    expect(backend.diff).toHaveBeenLastCalledWith(ROOT, 'nieuw.txt', 'oud.txt', DiffArea.AreaStaged);
  });

  it('volgt een bestand naar de andere lijst als het gestaged wordt', async () => {
    backend.status.mockResolvedValue(status([file('a.txt', { unstaged: ChangeKind.ChangeModified })]));
    await open();

    backend.status.mockResolvedValue(status([file('a.txt', { staged: ChangeKind.ChangeModified })]));
    expect(await store.stage(['a.txt'])).toBe(true);

    expect(backend.stage).toHaveBeenCalledWith(ROOT, ['a.txt']);
    expect(store.selection()).toEqual({ path: 'a.txt', area: 'staged' });
  });

  it('bewaart de fout van een mislukte actie en ververst toch', async () => {
    await open();
    backend.discard.mockRejectedValue(new AppError('aborted', ''));
    const calls = backend.status.mock.calls.length;

    expect(await store.discard(['a.txt'])).toBe(false);

    expect(store.actionError()?.code).toBe('aborted');
    expect(backend.status.mock.calls.length).toBe(calls + 1);
    store.dismissActionError();
    expect(store.actionError()).toBeNull();
  });

  it('ververst op repo:changed voor de eigen repository, niet voor een andere', async () => {
    await open();
    const calls = backend.status.mock.calls.length;

    backend.emitRepositoryChanged('C:\\ergens\\anders');
    backend.emitRepositoryChanged(ROOT);
    await store.refresh();

    // Eén keer door het event; de refresh hierboven wacht op dezelfde ronde of start er één bij.
    expect(backend.status.mock.calls.length).toBeGreaterThan(calls);
    expect(backend.status.mock.calls.length).toBeLessThanOrEqual(calls + 2);
  });

  it('voegt gelijktijdige verversingen samen', async () => {
    await open();
    const calls = backend.status.mock.calls.length;

    await Promise.all([store.refresh(), store.refresh(), store.refresh(), store.refresh()]);

    // De eerste ronde plus precies één extra voor alle verzoeken die tijdens die ronde kwamen.
    expect(backend.status.mock.calls.length).toBe(calls + 2);
  });

  it('werkt HEAD bij uit de status', async () => {
    backend.status.mockResolvedValue(status([], { ...HEAD, commit: 'f'.repeat(40) }));

    await open();

    expect(repositories.repository()?.head.commit).toBe('f'.repeat(40));
  });

  it('wist alles als de repository sluit', async () => {
    backend.status.mockResolvedValue(status([file('a.txt', { unstaged: ChangeKind.ChangeModified })]));
    await open();

    await repositories.close();
    TestBed.tick();

    expect(store.status()).toBeNull();
    expect(store.selection()).toBeNull();
    expect(store.diff()).toBeNull();
  });

  it('toont geen diff voor een conflict', async () => {
    backend.status.mockResolvedValue(status([file('c.txt', { conflict: ConflictKind.ConflictBothModified })]));

    await open();

    expect(store.selection()).toEqual({ path: 'c.txt', area: 'conflicted' });
    expect(backend.diff).not.toHaveBeenCalled();
  });
});
