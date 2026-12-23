import { TestBed } from '@angular/core/testing';

import { createFakeBackend, EMPTY_DIFF, FakeBackend, file, HEAD, provideFakeBackend, REPOSITORY, status } from '../../testing/fake-backend';
import { AppError } from '../wails/app-error';
import { ChangeKind, ConflictKind, DiffArea } from '../wails/backend';
import { DiffPreferences } from '../../shared/diff/diff-preferences';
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

  it('houdt bij een gelijke status hetzelfde object, maar telt de verversing wel', async () => {
    const same = status([file('a.txt', { unstaged: ChangeKind.ChangeModified })]);

    // Go geeft bij elke aanroep een nieuw object, ook als er niets veranderde.
    backend.status.mockImplementation(() => Promise.resolve(structuredClone(same)));
    await open();

    const first = store.status();
    const counted = store.refreshed();

    await store.refresh();

    expect(store.status()).toBe(first);
    expect(store.refreshed()).toBe(counted + 1);

    backend.status.mockResolvedValue(status([file('b.txt', { unstaged: ChangeKind.ChangeModified })]));
    await store.refresh();

    expect(store.status()).not.toBe(first);
    expect(store.unstaged().map((f) => f.path)).toEqual(['b.txt']);
  });

  it('kiest het eerste bestand en laadt de juiste diff', async () => {
    backend.status.mockResolvedValue(status([file('nieuw.txt', { unstaged: ChangeKind.ChangeUntracked })]));

    await open();

    expect(store.selection()).toEqual({ path: 'nieuw.txt', area: 'unstaged' });
    expect(backend.diff).toHaveBeenLastCalledWith(ROOT, 'nieuw.txt', '', DiffArea.AreaUntracked, false);
    expect(store.diff()).toEqual(EMPTY_DIFF);
  });

  it('geeft bij een gestagede hernoeming het oude pad mee', async () => {
    backend.status.mockResolvedValue(status([file('nieuw.txt', { origPath: 'oud.txt', staged: ChangeKind.ChangeRenamed })]));

    await open();

    expect(store.selection()).toEqual({ path: 'nieuw.txt', area: 'staged' });
    expect(backend.diff).toHaveBeenLastCalledWith(ROOT, 'nieuw.txt', 'oud.txt', DiffArea.AreaStaged, false);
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

  it('ververst op repository:changed voor de eigen repository, niet voor een andere', async () => {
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

  it('rekent regels van de index om naar HEAD, en meldt het als dat niet kan', async () => {
    await open();
    backend.indexLinesAtHead.mockResolvedValueOnce({ start: 3, end: 4 });

    expect(await store.indexLinesAtHead('a.txt', { start: 4, end: 5 })).toEqual({ start: 3, end: 4 });
    expect(backend.indexLinesAtHead).toHaveBeenCalledWith(ROOT, 'a.txt', 4, 5);
    expect(store.actionError()).toBeNull();

    // Zelf gestaged: geen geschiedenis. Niets openen, en de reden staat in de fout.
    backend.indexLinesAtHead.mockRejectedValueOnce(new AppError('not_found', 'these lines were staged and have no history yet'));

    expect(await store.indexLinesAtHead('a.txt', { start: 1, end: 1 })).toBeNull();
    expect(store.actionError()?.code).toBe('not_found');
  });

  it('toont geen diff voor een conflict', async () => {
    backend.status.mockResolvedValue(status([file('c.txt', { conflict: ConflictKind.ConflictBothModified })]));

    await open();

    expect(store.selection()).toEqual({ path: 'c.txt', area: 'conflicted' });
    expect(backend.diff).not.toHaveBeenCalled();
  });
  it('laat witruimte weg als dat aan staat, en dan kan regels kiezen niet', async () => {
    backend.status.mockResolvedValue(status([file('a.txt', { unstaged: ChangeKind.ChangeModified })]));
    backend.diff.mockResolvedValue({ ...EMPTY_DIFF, hunks: [{ header: '@@ -1 +1 @@', oldStart: 1, oldLines: 1, newStart: 1, newLines: 1, lines: [] }] });

    await open();
    expect(store.linesSelectable()).toBe(true);

    TestBed.inject(DiffPreferences).toggleWhitespace();
    TestBed.tick();

    await vi.waitFor(() => expect(backend.diff).toHaveBeenLastCalledWith(ROOT, 'a.txt', '', DiffArea.AreaUnstaged, true));
    expect(store.linesSelectable()).toBe(false);

    // De keuze wordt onthouden; niet laten doorwerken in andere tests.
    TestBed.inject(DiffPreferences).toggleWhitespace();
    TestBed.tick();
    localStorage.removeItem('diff-ignore-whitespace');
  });

  it('haalt bij een gewijzigde afbeelding voor en na op', async () => {
    backend.status.mockResolvedValue(status([file('logo.png', { unstaged: ChangeKind.ChangeModified })]));
    backend.diff.mockResolvedValue({ ...EMPTY_DIFF, binary: true });
    backend.images.mockResolvedValue({ before: 'data:image/png;base64,AA==', after: 'data:image/png;base64,AQ==', tooLarge: false, lfsMissing: false });

    await open();

    await vi.waitFor(() => expect(store.images()?.after).toBe('data:image/png;base64,AQ=='));
    expect(backend.images).toHaveBeenCalledWith(ROOT, 'logo.png', '', DiffArea.AreaUnstaged);
  });
});
