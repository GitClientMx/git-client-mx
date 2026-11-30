import { signal } from '@angular/core';

import { sameValue } from './same-value';

describe('sameValue', () => {
  it('treats equal content as the same', () => {
    expect(sameValue({ a: [1, { b: 'x' }], c: null }, { a: [1, { b: 'x' }], c: null })).toBe(true);
    expect(sameValue(new Date(5), new Date(5))).toBe(true);
    expect(sameValue([], [])).toBe(true);
  });

  it('sees every kind of difference', () => {
    expect(sameValue({ a: 1 }, { a: 2 })).toBe(false);
    expect(sameValue({ a: 1 }, { a: 1, b: 2 })).toBe(false);
    expect(sameValue({ a: undefined }, { b: undefined })).toBe(false);
    expect(sameValue([1, 2], [1, 2, 3])).toBe(false);
    expect(sameValue([1], { 0: 1 })).toBe(false);
    expect(sameValue(null, {})).toBe(false);
    expect(sameValue(new Date(5), new Date(6))).toBe(false);
  });

  it('keeps the old value in a signal when the content is the same', () => {
    const first = { items: [{ path: 'a' }] };
    const state = signal<typeof first | null>(first, { equal: sameValue });

    state.set({ items: [{ path: 'a' }] });
    expect(state()).toBe(first);

    state.set({ items: [{ path: 'b' }] });
    expect(state()).not.toBe(first);
  });
});
