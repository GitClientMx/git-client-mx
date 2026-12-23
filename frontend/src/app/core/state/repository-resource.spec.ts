import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { createFakeBackend, FakeBackend, provideFakeBackend } from '../../testing/fake-backend';
import { RepositoryResource } from './repository-resource';

describe('RepositoryResource', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  function create(root: ReturnType<typeof signal<string | null>>, options: { reloadOnChange?: boolean; onSwitch?: () => void } = {}) {

    const fetch = vi.fn((open: string) => Promise.resolve(`lijst van ${open}`));
    const resource = TestBed.runInInjectionContext(() => new RepositoryResource(root, fetch, '', options));

    return { fetch, resource };
  }

  it('laadt meteen als er al een repository open is, en anders niets', async () => {
    const { fetch, resource } = create(signal<string | null>('/een'));

    await vi.waitFor(() => expect(resource.value()).toBe('lijst van /een'));
    expect(fetch).toHaveBeenCalledTimes(1);

    const empty = create(signal<string | null>(null));

    TestBed.tick();
    await empty.resource.reload();
    expect(empty.fetch).not.toHaveBeenCalled();
  });

  it('begint leeg bij een andere repository, ruimt op en laadt die', async () => {
    const root = signal<string | null>('/een');
    const onSwitch = vi.fn();
    let answer: (value: string) => void = () => undefined;
    const fetch = vi.fn((open: string) => (open === '/twee' ? new Promise<string>((resolve) => (answer = resolve)) : Promise.resolve(`lijst van ${open}`)));
    const resource = TestBed.runInInjectionContext(() => new RepositoryResource(root, fetch, '', { onSwitch }));

    await vi.waitFor(() => expect(resource.value()).toBe('lijst van /een'));

    root.set('/twee');
    TestBed.tick();

    // Niets van de vorige blijft staan terwijl de nieuwe nog laadt.
    expect(resource.value()).toBe('');
    expect(onSwitch).toHaveBeenCalledTimes(1);
    expect(fetch).toHaveBeenLastCalledWith('/twee');

    answer('lijst van /twee');
    await vi.waitFor(() => expect(resource.value()).toBe('lijst van /twee'));
  });

  it('laadt na repository:changed alleen met reloadOnChange, en alleen voor de open repository', async () => {
    const root = signal<string | null>('/een');
    const zonder = create(root);
    const met = create(root, { reloadOnChange: true });

    await vi.waitFor(() => expect(met.resource.value()).toBe('lijst van /een'));
    zonder.fetch.mockClear();
    met.fetch.mockClear();

    backend.emitRepositoryChanged('/ander');
    backend.emitRepositoryChanged('/een');

    await vi.waitFor(() => expect(met.fetch).toHaveBeenCalledTimes(1));
    expect(zonder.fetch).not.toHaveBeenCalled();
  });
});
