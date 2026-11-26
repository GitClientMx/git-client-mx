import { Dialog } from '@angular/cdk/dialog';
import { TestBed } from '@angular/core/testing';

import { AppError } from '../../core/wails/app-error';
import { prompt } from './prompt-dialog';

describe('prompt dialog', () => {
  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  function suggestButton(): HTMLButtonElement | undefined {

    return [...document.querySelectorAll<HTMLButtonElement>('.prompt__suggest button')][0];
  }

  it('zet een voorstel in het veld en laat de gebruiker het nog aanpassen', async () => {
    const run = vi.fn().mockResolvedValue('fix-the-retry-logic');
    const result = prompt(TestBed.inject(Dialog), { title: 'New branch', label: 'Name', confirm: 'Create', suggest: { label: 'Suggest a name', run } });

    await vi.waitFor(() => expect(suggestButton()?.textContent?.trim()).toBe('Suggest a name'));
    suggestButton()?.click();

    await vi.waitFor(() => expect(document.querySelector<HTMLInputElement>('#prompt-input')?.value).toBe('fix-the-retry-logic'));
    expect(run).toHaveBeenCalledTimes(1);

    document.querySelector<HTMLFormElement>('form.prompt')?.dispatchEvent(new Event('submit', { cancelable: true }));

    expect(await result).toMatchObject({ value: 'fix-the-retry-logic' });
  });

  it('laat het veld staan als de gebruiker de preview annuleert, en toont een fout', async () => {
    const run = vi.fn<() => Promise<string | null>>().mockResolvedValueOnce(null).mockRejectedValueOnce(new AppError('assistant_no_key', 'geen sleutel', {}));
    void prompt(TestBed.inject(Dialog), { title: 'New branch', label: 'Name', value: 'mijn-naam', confirm: 'Create', suggest: { label: 'Suggest a name', run } });

    await vi.waitFor(() => expect(suggestButton()).toBeDefined());
    suggestButton()?.click();
    await vi.waitFor(() => expect(run).toHaveBeenCalledTimes(1));
    expect(document.querySelector<HTMLInputElement>('#prompt-input')?.value).toBe('mijn-naam');

    suggestButton()?.click();
    await vi.waitFor(() => expect(document.querySelector('.prompt__suggest [role="alert"]')?.textContent).toContain('Anthropic API key'));
    expect(document.querySelector<HTMLInputElement>('#prompt-input')?.value).toBe('mijn-naam');
  });
});
