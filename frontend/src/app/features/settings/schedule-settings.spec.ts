import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { createFakeBackend, FakeBackend, provideFakeBackend } from '../../testing/fake-backend';
import { ScheduleSettings } from './schedule-settings';

describe('ScheduleSettings', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(ScheduleSettings);

    await vi.waitFor(() => expect(backend.scheduleLimits).toHaveBeenCalled());
    await fixture.whenStable();
    fixture.detectChanges();

    return fixture.nativeElement as HTMLElement;
  }

  function type(input: HTMLInputElement, value: string): void {

    input.value = value;
    input.dispatchEvent(new Event('input'));
  }

  function save(root: HTMLElement): HTMLButtonElement {

    return [...root.querySelectorAll<HTMLButtonElement>('button')].find((button) => button.textContent?.trim() === 'Save') as HTMLButtonElement;
  }

  it('toont de bewaarde grenzen en laat Save uit zolang er niets veranderde', async () => {
    const root = await render();
    const numbers = root.querySelectorAll<HTMLInputElement>('input[type="number"]');

    expect([...numbers].map((input) => input.value)).toEqual(['2', '12', '2']);
    expect(save(root).disabled).toBe(true);
  });

  it('bewaart een andere limiet', async () => {
    const root = await render();

    type(root.querySelector<HTMLInputElement>('input[type="number"]') as HTMLInputElement, '4');
    await vi.waitFor(() => expect(save(root).disabled).toBe(false));
    save(root).click();

    await vi.waitFor(() => expect(backend.setScheduleLimits).toHaveBeenCalledWith({ maxAgents: 4, dailyCap: 12, window: { start: 23, end: 6 }, nightStarts: 2 }));
  });

  it('weigert een limiet buiten het bereik, zonder de backend te vragen', async () => {
    const root = await render();

    type(root.querySelector<HTMLInputElement>('input[type="number"]') as HTMLInputElement, '99');
    await vi.waitFor(() => expect(root.querySelector('.schedule__error')?.textContent).toContain('1 to 8 agents'));

    expect(save(root).disabled).toBe(true);
    expect(backend.setScheduleLimits).not.toHaveBeenCalled();
  });
});
