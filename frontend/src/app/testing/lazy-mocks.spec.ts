import { lazyMocks } from './lazy-mocks';

describe('lazyMocks', () => {

  it('maakt een waarde pas bij het eerste gebruik, en maar één keer', () => {
    const factory = vi.fn(() => ({ id: 1 }));
    const lazy = lazyMocks<{ first: { id: number } }, object>({ first: factory }, {});

    expect(factory).not.toHaveBeenCalled();
    expect(lazy.first).toBe(lazy.first);
    expect(factory).toHaveBeenCalledTimes(1);
  });

  it('laat een eigenschap vervangen zonder de oude te maken', () => {
    const factory = vi.fn(() => 'oud');
    const lazy = lazyMocks<{ first: string }, object>({ first: factory }, {});

    lazy.first = 'nieuw';

    expect(lazy.first).toBe('nieuw');
    expect(factory).not.toHaveBeenCalled();
  });

  it('houdt wat al op het doel stond', () => {
    const lazy = lazyMocks<{ first: number }, { second: number }>({ first: () => 1 }, { second: 2 });

    expect(Object.keys(lazy).sort()).toEqual(['first', 'second']);
  });
});
