import { TestBed } from '@angular/core/testing';

import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { RemoteUrlStore } from './remote-url-store';
import { RepositoryStore } from './repository-store';

describe('RemoteUrlStore', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    backend.remoteUrl.mockResolvedValue('https://codeberg.org/me/app.git');
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  async function open(): Promise<RemoteUrlStore> {

    const store = TestBed.inject(RemoteUrlStore);

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    TestBed.tick();
    await vi.waitFor(() => expect(store.url()).toBe('https://codeberg.org/me/app.git'));

    return store;
  }

  it('haalt het adres op voor de geopende repository', async () => {
    await open();

    expect(backend.remoteUrl).toHaveBeenCalledWith(REPOSITORY.root);
  });

  it('houdt het adres en vraagt het niet opnieuw na een commit', async () => {
    const store = await open();

    backend.remoteUrl.mockClear();
    TestBed.inject(RepositoryStore).updateHead(REPOSITORY.root, { ...REPOSITORY.head, commit: 'f'.repeat(40) });
    TestBed.tick();

    expect(store.url()).toBe('https://codeberg.org/me/app.git');
    expect(backend.remoteUrl).not.toHaveBeenCalled();
  });
});
