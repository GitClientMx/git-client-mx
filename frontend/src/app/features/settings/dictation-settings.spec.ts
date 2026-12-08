import { TestBed } from '@angular/core/testing';

import { DictationStore } from '../../core/state/dictation-store';
import { createFakeBackend, FakeBackend, provideFakeBackend, voiceStatus } from '../../testing/fake-backend';
import { DictationSettings } from './dictation-settings';

describe('DictationSettings', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(DictationStore).load();

    const fixture = TestBed.createComponent(DictationSettings);

    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  /** De knop in de bevestiging met deze tekst. */
  function dialogButton(text: string): HTMLButtonElement {

    const buttons = [...document.querySelectorAll<HTMLButtonElement>('.cdk-overlay-container button')];

    return buttons.find((button) => button.textContent?.trim() === text)!;
  }

  it('removes speech recognition after a confirmation', async () => {
    backend.voiceStatus.mockResolvedValue(voiceStatus({ installed: true, fastInstalled: true, accurateInstalled: true }));
    const element = await render();

    expect(element.textContent).toContain('fast (190 MB) and accurate (574 MB)');

    element.querySelector('button')!.click();
    await vi.waitFor(() => expect(dialogButton('Remove')).toBeDefined());
    expect(backend.removeVoice).not.toHaveBeenCalled();

    dialogButton('Remove').click();

    await vi.waitFor(() => expect(backend.removeVoice).toHaveBeenCalledOnce());
  });

  it('has nothing to remove before anything is downloaded', async () => {
    backend.voiceStatus.mockResolvedValue(voiceStatus({ installed: false, fastInstalled: false, accurateInstalled: false }));

    const element = await render();

    expect(element.textContent).toContain('Nothing is downloaded');
    expect(element.querySelector('button')!.disabled).toBe(true);
  });
});
