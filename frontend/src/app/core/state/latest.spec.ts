import { describe, expect, it } from 'vitest';

import { Latest } from './latest';

describe('Latest', () => {

  it('houdt alleen het laatste verzoek actueel', () => {

    const latest = new Latest();
    const first = latest.next();
    const second = latest.next();

    expect(first()).toBe(false);
    expect(second()).toBe(true);
  });

  it('kijkt naar het lopende verzoek zonder een nieuw te beginnen', () => {

    const latest = new Latest();
    const running = latest.next();
    const again = latest.current();

    expect(running()).toBe(true);
    expect(again()).toBe(true);

    latest.next();

    expect(again()).toBe(false);
  });

  it('maakt een lopend verzoek achterhaald met invalidate', () => {

    const latest = new Latest();
    const running = latest.next();

    latest.invalidate();

    expect(running()).toBe(false);
  });
});
