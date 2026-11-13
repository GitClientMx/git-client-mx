import { TestBed } from '@angular/core/testing';

import { createFakeBackend, FakeBackend, provideFakeBackend } from '../../testing/fake-backend';
import { AskpassPrompter } from './askpass-dialog';

describe('AskpassPrompter', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    TestBed.inject(AskpassPrompter);
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  function input(): HTMLInputElement | null {

    return document.querySelector<HTMLInputElement>('#askpass-input');
  }

  it('vraagt een wachtwoord verborgen en stuurt het antwoord naar git', async () => {
    backend.emitAskpassRequest({ id: 'v1', prompt: "Password for 'https://ann@example.com': ", secret: true });

    // Het veld bestaat al voordat de bindingen erop toegepast zijn.
    await vi.waitFor(() => expect(input()?.type).toBe('password'));
    expect(document.body.textContent).toContain("Password for 'https://ann@example.com':");

    const field = input();

    if (field !== null) {
      field.value = 'geheim';
      field.dispatchEvent(new Event('input'));
    }

    document.querySelector<HTMLFormElement>('.askpass')?.requestSubmit();

    await vi.waitFor(() => expect(backend.answerAskpass).toHaveBeenCalledWith('v1', 'geheim', true));
  });

  it('geeft annuleren door, zodat git afbreekt', async () => {
    backend.emitAskpassRequest({ id: 'v2', prompt: 'Username: ', secret: false });
    await vi.waitFor(() => expect(document.body.textContent).toContain('Username:'));

    expect(input()?.type).toBe('text');
    Array.from(document.querySelectorAll('button'))
      .find((b) => b.textContent?.trim() === 'Annuleren')
      ?.click();

    await vi.waitFor(() => expect(backend.answerAskpass).toHaveBeenCalledWith('v2', '', false));
  });
});
