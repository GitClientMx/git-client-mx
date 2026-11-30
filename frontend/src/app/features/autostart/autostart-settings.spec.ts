import { TestBed } from '@angular/core/testing';

import { AppError } from '../../core/wails/app-error';
import { createFakeBackend, FakeBackend, provideFakeBackend } from '../../testing/fake-backend';
import { lastErrorText } from '../../testing/toasts';
import { AutostartSettings } from './autostart-settings';

describe('AutostartSettings', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(AutostartSettings);

    await fixture.whenStable();
    fixture.detectChanges();

    return fixture.nativeElement as HTMLElement;
  }

  it('staat standaard uit en zet aan met een klik', async () => {
    const element = await render();
    const checkbox = element.querySelector<HTMLInputElement>('input[type=checkbox]');

    expect(checkbox?.checked).toBe(false);

    backend.autostartStatus.mockResolvedValue({ supported: true, enabled: true });
    checkbox?.click();
    await vi.waitFor(() => expect(backend.setAutostart).toHaveBeenCalledWith(true));
  });

  it('toont een uitleg in plaats van de checkbox als het niet kan', async () => {
    backend.autostartStatus.mockResolvedValue({ supported: false, enabled: false });

    const element = await render();

    expect(element.querySelector('input')).toBeNull();
    expect(element.textContent).toContain('cannot start with Windows');
  });

  it('meldt een fout en laat zien wat er echt staat', async () => {
    backend.setAutostart.mockRejectedValue(new AppError('internal', 'access denied'));

    const element = await render();

    element.querySelector<HTMLInputElement>('input')?.click();

    await vi.waitFor(() => expect(lastErrorText()).toContain('access denied'));
    expect(backend.autostartStatus).toHaveBeenCalledTimes(2);
  });
});
