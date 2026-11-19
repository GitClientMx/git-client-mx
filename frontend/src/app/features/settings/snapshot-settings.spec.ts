import { TestBed } from '@angular/core/testing';

import { AppError } from '../../core/wails/app-error';
import { createFakeBackend, FakeBackend, provideFakeBackend } from '../../testing/fake-backend';
import { SnapshotSettings } from './snapshot-settings';

describe('SnapshotSettings', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(SnapshotSettings);

    await fixture.whenStable();
    fixture.detectChanges();

    return fixture.nativeElement as HTMLElement;
  }

  function type(input: HTMLInputElement, value: string): void {

    input.value = value;
    input.dispatchEvent(new Event('input'));
  }

  it('toont de bewaarde waarden en bewaart een wijziging', async () => {
    const element = await render();
    const [interval, days] = Array.from(element.querySelectorAll<HTMLInputElement>('input'));
    const save = element.querySelector<HTMLButtonElement>('button');

    expect([interval.value, days.value]).toEqual(['10', '7']);
    expect(save?.disabled).toBe(true);

    type(interval, '30');
    type(days, '14');
    TestBed.tick();
    save?.click();

    await vi.waitFor(() => expect(backend.setSnapshotSettings).toHaveBeenCalledWith(30, 14));
  });

  it('laat geen waarde buiten de grenzen toe', async () => {
    const element = await render();
    const [interval] = Array.from(element.querySelectorAll<HTMLInputElement>('input'));
    const save = element.querySelector<HTMLButtonElement>('button');

    for (const bad of ['0', '121', '', 'x']) {
      type(interval, bad);
      TestBed.tick();

      expect(save?.disabled).toBe(true);
    }
  });

  it('meldt een fout van de backend', async () => {
    backend.setSnapshotSettings.mockRejectedValue(new AppError('internal', 'disk full'));

    const element = await render();

    type(element.querySelector<HTMLInputElement>('input')!, '20');
    TestBed.tick();
    element.querySelector<HTMLButtonElement>('button')?.click();

    await vi.waitFor(() => expect(element.querySelector('[role=alert]')).not.toBeNull());
  });
});
