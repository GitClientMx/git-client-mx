import { TestBed } from '@angular/core/testing';

import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { AppError } from '../wails/app-error';
import { RepositoryStore } from './repository-store';

describe('RepositoryStore', () => {
  let backend: FakeBackend;
  let store: RepositoryStore;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    store = TestBed.inject(RepositoryStore);
  });

  it('opent een repository en zet de venstertitel', async () => {
    expect(await store.open('C:\\projects\\demo\\src')).toBe(true);

    expect(backend.openRepository).toHaveBeenCalledWith('C:\\projects\\demo\\src');
    expect(store.repository()).toEqual(REPOSITORY);
    expect(store.isOpen()).toBe(true);
    expect(store.opening()).toBe(false);
    expect(backend.setWindowTitle).toHaveBeenCalledWith('demo — Git Client MX');
    expect(document.title).toBe('demo — Git Client MX');
  });

  it('bewaart de fout als openen mislukt', async () => {
    backend.openRepository.mockRejectedValue(new AppError('not_repository', ''));

    expect(await store.open('C:\\temp')).toBe(false);

    expect(store.repository()).toBeNull();
    expect(store.error()?.code).toBe('not_repository');
    expect(store.opening()).toBe(false);
  });

  it('laat het openen niet mislukken op de venstertitel', async () => {
    backend.setWindowTitle.mockRejectedValue(new AppError('unknown', 'geen venster'));

    expect(await store.open('C:\\projects\\demo')).toBe(true);
    expect(store.error()).toBeNull();
  });

  it('doet niets als de gebruiker de mapkiezer annuleert', async () => {
    expect(await store.chooseAndOpen()).toBe(false);

    expect(backend.chooseDirectory).toHaveBeenCalled();
    expect(backend.openRepository).not.toHaveBeenCalled();
    expect(store.error()).toBeNull();
  });

  it('opent de gekozen map', async () => {
    backend.chooseDirectory.mockResolvedValue('C:\\projects\\demo');

    expect(await store.chooseAndOpen()).toBe(true);
    expect(backend.openRepository).toHaveBeenCalledWith('C:\\projects\\demo');
  });

  it('wist een oude fout bij een nieuwe poging', async () => {
    backend.openRepository.mockRejectedValueOnce(new AppError('not_repository', ''));
    await store.open('C:\\temp');

    await store.open('C:\\projects\\demo');

    expect(store.error()).toBeNull();
  });

  it('sluit de repository, ook in de backend, en zet de titel terug', async () => {
    await store.open('C:\\projects\\demo');

    await store.close();

    expect(store.repository()).toBeNull();
    expect(backend.closeRepository).toHaveBeenCalledWith(REPOSITORY.root);
    expect(backend.setWindowTitle).toHaveBeenLastCalledWith('Git Client MX');
  });

  it('sluit alle tabs in één keer, ook in de backend', async () => {
    backend.openRepository.mockImplementation((path: string) => Promise.resolve({ ...REPOSITORY, root: path, name: path.split('\\').pop() ?? path }));
    await store.open('C:\\projects\\one');
    await store.open('C:\\projects\\two');
    await store.open('C:\\projects\\three');

    await store.closeAll();

    expect(store.tabs()).toEqual([]);
    expect(store.repository()).toBeNull();
    expect(backend.closeRepository.mock.calls.map(([root]) => root)).toEqual(['C:\\projects\\one', 'C:\\projects\\two', 'C:\\projects\\three']);
  });

  it('werkt HEAD bij zonder de rest van de repository te veranderen', async () => {
    await store.open('C:\\projects\\demo');

    store.updateHead(REPOSITORY.root, { branch: 'feature', commit: 'abc', detached: false, unborn: false });

    expect(store.repository()).toEqual({ ...REPOSITORY, head: { branch: 'feature', commit: 'abc', detached: false, unborn: false } });
  });

  it('werkt HEAD van de opgegeven root bij, niet van de actieve tab', async () => {
    await store.open('C:\\projects\\demo');

    store.updateHead('C:\\projects\\other', { branch: 'feature', commit: 'abc', detached: false, unborn: false });

    expect(store.repository()).toEqual(REPOSITORY);
  });

  it('ververst de recente lijst na openen en vergeten', async () => {
    const recent = [{ path: REPOSITORY.root, name: 'demo', openedAt: new Date(), exists: true }];

    backend.recentRepositories.mockResolvedValue(recent);
    await store.open('C:\\projects\\demo');
    await vi.waitFor(() => expect(store.recent()).toEqual(recent));

    backend.recentRepositories.mockResolvedValue([]);
    await store.forgetRecent(REPOSITORY.root);

    expect(backend.forgetRecentRepository).toHaveBeenCalledWith(REPOSITORY.root);
    expect(store.recent()).toEqual([]);
  });
});
