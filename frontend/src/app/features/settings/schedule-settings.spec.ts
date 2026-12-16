import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { ScheduleStore } from '../../core/state/schedule-store';
import { createFakeBackend, FakeBackend, provideFakeBackend } from '../../testing/fake-backend';
import { ScheduleSettings } from './schedule-settings';

describe('ScheduleSettings', () => {
  let backend: FakeBackend;

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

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

    await vi.waitFor(() => expect(backend.setScheduleLimits).toHaveBeenCalledWith({ maxAgents: 4, dailyCap: 12, window: { start: 23, end: 6 }, nightStarts: 2, publishByItself: false }));
  });

  it('houdt wat je invult als het overzicht de grenzen opnieuw leest', async () => {
    // Elke lezing geeft een nieuw object met dezelfde waarden, zoals de backend.
    backend.scheduleLimits.mockImplementation(() =>
      Promise.resolve({ maxAgents: 2, dailyCap: 12, window: { start: 23, end: 6 }, nightStarts: 2, publishByItself: false }));

    const root = await render();
    const agents = root.querySelector<HTMLInputElement>('input[type="number"]') as HTMLInputElement;

    type(agents, '4');
    await vi.waitFor(() => expect(save(root).disabled).toBe(false));

    // De tik van elke minuut en elke WorktreeStatus komen hier uit.
    await TestBed.inject(ScheduleStore).load();
    await new Promise((resolve) => setTimeout(resolve, 20));

    expect(agents.value).toBe('4');
    expect(save(root).disabled).toBe(false);
  });

  it('vraagt een bevestiging voor de publiceerroutine en laat hem uit als je weigert', async () => {
    const root = await render();
    const box = root.querySelector<HTMLInputElement>('input[type="checkbox"]') as HTMLInputElement;

    box.checked = true;
    box.dispatchEvent(new Event('change'));
    await vi.waitFor(() => expect(document.querySelector('#confirm-title')?.textContent).toContain('Publish by itself'));

    await vi.waitFor(() => expect(document.querySelector('.dialog__actions .button--primary')?.textContent?.trim()).toBe('Let it publish'));
    document.querySelector<HTMLButtonElement>('.dialog__actions .button:not(.button--primary)')?.click();
    await vi.waitFor(() => expect(box.checked).toBe(false));
    expect(save(root).disabled).toBe(true);
  });

  it('bewaart de publiceerroutine na een bevestiging', async () => {
    const root = await render();
    const box = root.querySelector<HTMLInputElement>('input[type="checkbox"]') as HTMLInputElement;

    box.checked = true;
    box.dispatchEvent(new Event('change'));
    await vi.waitFor(() => expect(document.querySelector('#confirm-title')).not.toBeNull());
    await vi.waitFor(() => expect(document.querySelector('.dialog__actions .button--primary')?.textContent?.trim()).toBe('Let it publish'));
    document.querySelector<HTMLButtonElement>('.dialog__actions .button--primary')?.click();

    await vi.waitFor(() => expect(save(root).disabled).toBe(false));
    save(root).click();
    await vi.waitFor(() => expect(backend.setScheduleLimits).toHaveBeenCalledWith(expect.objectContaining({ publishByItself: true })));
  });

  it('weigert een limiet buiten het bereik, zonder de backend te vragen', async () => {
    const root = await render();

    type(root.querySelector<HTMLInputElement>('input[type="number"]') as HTMLInputElement, '99');
    await vi.waitFor(() => expect(root.querySelector('.schedule__error')?.textContent).toContain('1 to 8 agents'));

    expect(save(root).disabled).toBe(true);
    expect(backend.setScheduleLimits).not.toHaveBeenCalled();
  });
});
