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

  it('sluit de repository en zet de titel terug', async () => {
    await store.open('C:\\projects\\demo');

    await store.close();

    expect(store.repository()).toBeNull();
    expect(backend.setWindowTitle).toHaveBeenLastCalledWith('Git Client MX');
  });
});
