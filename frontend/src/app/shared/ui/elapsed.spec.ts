import { TestBed } from '@angular/core/testing';

import { Elapsed } from './elapsed';

describe('Elapsed', () => {
  afterEach(() => vi.useRealTimers());

  async function show(since: number, long: boolean): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(Elapsed);

    fixture.componentRef.setInput('since', since);
    fixture.componentRef.setInput('long', long);
    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  it('toont de duur kort, of voluit met long', async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date('2026-12-23T12:02:05Z'));
    const start = new Date('2026-12-23T12:00:00Z').getTime();

    expect((await show(start, false)).textContent).toBe('2:05');
    expect((await show(start, true)).textContent).toBe('2 min 5 s');
  });

  it('tikt elke seconde', async () => {
    const host = await show(Date.now(), true);

    expect(host.textContent).toBe('0 s');
    await vi.waitFor(() => expect(host.textContent).toBe('1 s'), { timeout: 3000 });
  });
});
