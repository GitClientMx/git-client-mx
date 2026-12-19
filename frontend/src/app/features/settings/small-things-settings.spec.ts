import { ComponentFixture, TestBed } from '@angular/core/testing';

import { AssistantStore, describeLocalProblem } from '../../core/state/assistant-store';
import { describeCloudProblem } from '../../core/wails/error-messages';
import { assistantStatus, createFakeBackend, FakeBackend, provideFakeBackend, smallThings } from '../../testing/fake-backend';
import { SmallThingsSettings, isLocalEndpoint } from './small-things-settings';

describe('isLocalEndpoint', () => {
  it('kent localhost en loopback-adressen', () => {
    for (const endpoint of ['http://127.0.0.1:11434', 'http://localhost:8080', 'http://[::1]:11434', 'http://127.5.6.7', '', 'http://x.localhost']) {
      expect(isLocalEndpoint(endpoint), endpoint).toBe(true);
    }
  });

  it('houdt alles anders voor extern', () => {
    for (const endpoint of ['http://192.168.1.20:11434', 'https://llm.example.com', 'http://localhost.evil.example', 'http://0.0.0.0:1', 'geen url']) {
      expect(isLocalEndpoint(endpoint), endpoint).toBe(false);
    }
  });
});

describe('describeLocalProblem', () => {
  it('zegt per soort wat er mis is, en valt nooit stil terug op Claude', () => {
    expect(describeLocalProblem('unreachable: dial tcp')).toContain('could not be reached');
    expect(describeLocalProblem('timeout: no answer within 2m0s')).toContain('Nothing was sent to Claude');
    expect(describeLocalProblem('status: 404 model not found')).toContain('404 model not found');
  });
});

describe('describeCloudProblem', () => {
  it('zegt per soort wat er mis is, met de naam van de aanbieder', () => {
    expect(describeCloudProblem('Mistral: billing: 402 {"message":"You need a subscription"}')).toContain('Mistral accepted the key, but the account has no API plan');
    expect(describeCloudProblem('OpenAI: timeout: no answer within 2m0s')).toBe('OpenAI did not answer in time. Nothing was sent to Claude instead.');
    expect(describeCloudProblem('Google Gemini: status: 500 boom: kapot')).toContain('Google Gemini returned an error (500 boom: kapot)');
  });
});

describe('SmallThingsSettings', () => {
  let backend: FakeBackend;
  let fixture: ComponentFixture<SmallThingsSettings>;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    TestBed.inject(AssistantStore);

    fixture = TestBed.createComponent(SmallThingsSettings);

    await fixture.whenStable();
    fixture.detectChanges();

    return fixture.nativeElement as HTMLElement;
  }

  function type(input: HTMLInputElement, value: string): void {

    input.value = value;
    input.dispatchEvent(new Event('input'));
  }

  /** Kiest voor alle functies dezelfde: zo staat ook de standaard op die keuze. */
  function choose(root: HTMLElement, value: string): void {

    for (const option of Array.from(root.querySelectorAll<HTMLButtonElement>(`[data-function] button[value="${value}"]`))) {
      option.click();
    }
  }

  function chosen(root: HTMLElement, value: string): boolean[] {

    return Array.from(root.querySelectorAll<HTMLButtonElement>(`[data-function] button[value="${value}"]`)).map((option) => option.getAttribute('aria-checked') === 'true');
  }

  async function settle(): Promise<void> {

    await fixture.whenStable();
    fixture.detectChanges();
  }

  it('begint bij Claude en toont waar de tekst heen gaat', async () => {
    const root = await render();

    expect(chosen(root, 'claude')).toEqual([true, true, true]);
    expect(root.querySelector('.small__destination')?.textContent).toContain('api.anthropic.com');
    expect(root.querySelector('input[type="text"]')).toBeNull();
  });

  it('bewaart een lokaal eindpunt met modelnaam, zonder bevestiging voor deze computer', async () => {
    const root = await render();

    choose(root, 'local');
    await settle();

    const [endpoint, model] = Array.from(root.querySelectorAll<HTMLInputElement>('input[type="text"]'));
    const save = (): HTMLButtonElement => root.querySelector<HTMLButtonElement>('.small__actions button')!;

    expect(endpoint.value).toBe('http://127.0.0.1:11434');
    expect(root.querySelector('.small__warning')).toBeNull();
    expect(save().disabled).toBe(true);

    type(model, 'qwen2.5-coder');
    await settle();
    expect(save().disabled).toBe(false);

    save().click();

    await vi.waitFor(() => expect(backend.saveSmallThings).toHaveBeenCalledWith('local', 'http://127.0.0.1:11434', 'qwen2.5-coder', false));
  });

  it('waarschuwt bij een eindpunt buiten deze computer en vraagt een bevestiging', async () => {
    const root = await render();

    choose(root, 'local');
    await settle();

    const [endpoint, model] = Array.from(root.querySelectorAll<HTMLInputElement>('input[type="text"]'));
    const save = (): HTMLButtonElement => root.querySelector<HTMLButtonElement>('.small__actions button')!;

    type(model, 'llama3');
    type(endpoint, 'http://192.168.1.20:11434');
    await settle();

    expect(root.querySelector('.small__warning')?.textContent).toContain('not on this computer');
    expect(root.querySelector('.small__destination')?.textContent).toContain('192.168.1.20:11434');
    expect(root.querySelector('.small__destination')?.textContent).toContain('another machine');
    expect(save().disabled).toBe(true);

    root.querySelector<HTMLInputElement>('.small__warning input[type="checkbox"]')?.click();
    await settle();
    expect(save().disabled).toBe(false);

    // Een ander adres erft de bevestiging niet.
    type(endpoint, 'http://192.168.1.21:11434');
    await settle();
    expect(save().disabled).toBe(true);
  });

  it('laat de gekozen provider zien als de status al een lokaal model heeft', async () => {
    backend.assistantStatus.mockResolvedValue(
      assistantStatus({ smallThings: smallThings({ provider: 'local', endpoint: 'http://127.0.0.1:1234', model: 'm', host: '127.0.0.1:1234' }) }),
    );

    const root = await render();

    await vi.waitFor(() => expect(chosen(root, 'local')).toEqual([true, true, true]));
    expect(root.querySelector<HTMLInputElement>('input[type="text"]')?.value).toBe('http://127.0.0.1:1234');
  });

  it('kiest per functie wie hem doet, en laat een functie die de standaard volgt de standaard volgen', async () => {
    const root = await render();
    const option = (name: string, value: string): HTMLButtonElement =>
      root.querySelector<HTMLButtonElement>(`[data-function="${name}"] button[value="${value}"]`)!;

    expect(root.querySelectorAll('.small__function [data-function]').length).toBe(3);
    expect(option('branch_title', 'claude').getAttribute('aria-checked')).toBe('true');

    // Alleen de titel van een branch gaat naar het lokale model: de standaard blijft Claude.
    option('branch_title', 'local').click();
    await settle();
    expect(option('branch_title', 'local').getAttribute('aria-checked')).toBe('true');

    expect(root.querySelector('.small__destination')?.textContent).toContain('127.0.0.1:11434');

    const model = root.querySelector<HTMLInputElement>('input[placeholder="qwen2.5-coder"]')!;
    const save = (): HTMLButtonElement => root.querySelector<HTMLButtonElement>('.small__actions button')!;

    expect(save().disabled).toBe(true);
    type(model, 'qwen2.5-coder');
    await settle();
    save().click();

    await vi.waitFor(() => expect(backend.saveSmallFunction).toHaveBeenCalledWith('branch_title', 'local'));
    expect(backend.saveSmallThings).toHaveBeenCalledWith('claude', 'http://127.0.0.1:11434', 'qwen2.5-coder', false);
    expect(backend.saveSmallFunction).toHaveBeenCalledWith('commit_message', '');
    expect(backend.saveSmallFunction).toHaveBeenCalledWith('task_label', '');
  });

  it('bewaart de sleutel van het eindpunt apart, en leegt het veld daarna', async () => {
    const root = await render();

    choose(root, 'local');
    await settle();

    const key = root.querySelector<HTMLInputElement>('input[type="password"]')!;
    const saveKey = (): HTMLButtonElement => root.querySelector<HTMLButtonElement>('.small__key button')!;

    expect(saveKey().disabled).toBe(true);
    type(key, 'sk-local-1234');
    await settle();
    saveKey().click();

    await vi.waitFor(() => expect(backend.saveLocalKey).toHaveBeenCalledWith('sk-local-1234'));
    await vi.waitFor(() => expect(key.value).toBe(''));
    expect(backend.saveSmallThings).not.toHaveBeenCalled();
  });

  it('toont Remove key als er een sleutel bewaard is', async () => {
    backend.assistantStatus.mockResolvedValue(assistantStatus({ smallThings: smallThings({ provider: 'local', model: 'm', hasKey: true }) }));

    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.small__key')).not.toBeNull());

    const remove = Array.from(root.querySelectorAll<HTMLButtonElement>('.small__key button')).find((b) => b.textContent?.trim() === 'Remove key');

    remove?.click();

    await vi.waitFor(() => expect(backend.saveLocalKey).toHaveBeenCalledWith(''));
  });

  it('vraagt bij een aanbieder in de cloud een sleutel en een model voor hij bewaart', async () => {
    const root = await render();

    choose(root, 'mistral');
    await settle();

    const panel = (): HTMLElement => root.querySelector<HTMLElement>('[data-cloud="mistral"]')!;

    expect(chosen(root, 'mistral')).toEqual([true, true, true]);
    expect(panel()).not.toBeNull();
    expect(root.querySelector('.small__destination')?.textContent).toContain('api.mistral.ai');
    expect(root.querySelector('.small__destination')?.textContent).not.toContain('api.anthropic.com');
    expect(root.querySelector<HTMLButtonElement>('.small__actions button')?.disabled).toBe(true);

    const key = panel().querySelector<HTMLInputElement>('input[type="password"]')!;

    type(key, 'fake-mistral-key');
    await settle();
    Array.from(panel().querySelectorAll<HTMLButtonElement>('button')).find((b) => b.textContent?.trim() === 'Save key')?.click();

    await vi.waitFor(() => expect(backend.saveCloudKey).toHaveBeenCalledWith('mistral', 'fake-mistral-key'));
    await vi.waitFor(() => expect(backend.cloudModels).toHaveBeenCalledWith('mistral'));
    await settle();
    expect(key.value).toBe('');

    const select = panel().querySelector<HTMLSelectElement>('select')!;

    await vi.waitFor(() => expect(select.options.length).toBe(3));
    select.value = 'mistral-small-latest';
    select.dispatchEvent(new Event('change'));

    await vi.waitFor(() => expect(backend.saveCloudModel).toHaveBeenCalledWith('mistral', 'mistral-small-latest'));
    await settle();
    expect(root.querySelector<HTMLButtonElement>('.small__actions button')?.disabled).toBe(false);

    root.querySelector<HTMLButtonElement>('.small__actions button')?.click();

    await vi.waitFor(() => expect(backend.saveSmallThings).toHaveBeenCalledWith('mistral', 'http://127.0.0.1:11434', '', false));
  });

  it('kiest wie het zware werk doet: een aanbieder pas met een model, Claude meteen', async () => {
    const base = smallThings();

    backend.assistantStatus.mockResolvedValue(
      assistantStatus({ smallThings: { ...base, clouds: base.clouds.map((c) => (c.id === 'mistral' ? { ...c, hasKey: true } : c)) } }),
    );

    const root = await render();
    const heavy = (value: string): HTMLButtonElement => root.querySelector<HTMLButtonElement>(`[data-heavy] button[value="${value}"]`)!;

    expect(heavy('claude').getAttribute('aria-checked')).toBe('true');
    expect(heavy('local')).toBeNull();

    heavy('mistral').click();
    await settle();

    // Het paneel van Mistral verschijnt voor de sleutel, zonder het model van de kleine dingen.
    expect(root.querySelector('[data-cloud="mistral"]')).not.toBeNull();
    expect(root.querySelector('[data-cloud="mistral"] select')).toBeNull();
    expect(root.querySelector('[data-heavy-model]')?.textContent).toContain('heavy work stays with Claude');
    expect(backend.saveHeavy).not.toHaveBeenCalled();

    const select = root.querySelector<HTMLSelectElement>('[data-heavy-model] select')!;

    await vi.waitFor(() => expect(select.options.length).toBe(3));
    select.value = 'mistral-large-latest';
    select.dispatchEvent(new Event('change'));

    await vi.waitFor(() => expect(backend.saveHeavy).toHaveBeenCalledWith('mistral', 'mistral-large-latest'));

    heavy('claude').click();

    await vi.waitFor(() => expect(backend.saveHeavy).toHaveBeenLastCalledWith('claude', ''));
  });
});
