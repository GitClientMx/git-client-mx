import { ComponentFixture, TestBed } from '@angular/core/testing';

import { AssistantStore, describeLocalProblem } from '../../core/state/assistant-store';
import { AppError } from '../../core/wails/app-error';
import { describeCloudProblem } from '../../core/wails/error-messages';
import { assistantStatus, createFakeBackend, FakeBackend, provideFakeBackend, smallThings } from '../../testing/fake-backend';
import { AiProviders, isLocalEndpoint } from './ai-providers';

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

describe('AiProviders', () => {
  let backend: FakeBackend;
  let fixture: ComponentFixture<AiProviders>;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    TestBed.inject(AssistantStore);

    fixture = TestBed.createComponent(AiProviders);

    await settle();
    await vi.waitFor(() => expect(row(fixture.nativeElement as HTMLElement, 'claude')).not.toBeNull());

    return fixture.nativeElement as HTMLElement;
  }

  async function settle(): Promise<void> {

    await fixture.whenStable();
    fixture.detectChanges();
  }

  function row(root: HTMLElement, id: string): HTMLElement | null {

    return root.querySelector<HTMLElement>(`[data-provider="${id}"]`);
  }

  function button(root: ParentNode, label: string): HTMLButtonElement | undefined {

    return [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === label);
  }

  function type(input: HTMLInputElement | null, value: string): void {

    input!.value = value;
    input!.dispatchEvent(new Event('input'));
  }

  /** Klapt een aanbieder uit en geeft zijn regel terug. */
  async function open(root: HTMLElement, id: string): Promise<HTMLElement> {

    row(root, id)!.querySelector<HTMLButtonElement>('.provider__head button')!.click();
    await settle();

    return row(root, id)!;
  }

  it('zet alle aanbieders op naam onder elkaar, het lokale model onderaan, en zegt waar elk voor gekozen is', async () => {
    const root = await render();
    const names = [...root.querySelectorAll('.provider__name')].map((name) => name.textContent?.trim());

    expect(names).toEqual(['Claude', 'Google Gemini', 'Mistral', 'OpenAI', 'Model on this computer']);
    expect(row(root, 'claude')?.querySelector('.provider__state')?.textContent?.trim()).toBe(
      'Used for heavy work, commit messages, branch titles, task labels',
    );
    expect(row(root, 'mistral')?.querySelector('.provider__state')?.textContent?.trim()).toBe('Not connected');
    expect(row(root, 'mistral')?.querySelector('.provider__head button')?.textContent?.trim()).toBe('Connect');
    expect(row(root, 'claude')?.querySelector('.provider__head button')?.textContent?.trim()).toBe('Manage');
    expect(root.querySelector('.card__head .pill')?.textContent?.trim()).toBe('1 of 5 connected');
  });

  it('noemt een aanbieder die het zware werk doet zonder Claude', async () => {
    const base = smallThings({ provider: 'mistral' });

    backend.assistantStatus.mockResolvedValue(
      assistantStatus({
        hasKey: false,
        heavy: { provider: 'mistral', model: 'mistral-large-latest' },
        smallThings: { ...base, clouds: base.clouds.map((c) => (c.id === 'mistral' ? { ...c, hasKey: true, model: 'mistral-small-latest' } : c)) },
      }),
    );

    const root = await render();

    await vi.waitFor(() => expect(row(root, 'mistral')?.querySelector('.provider__state')?.textContent).toContain('Used for heavy work, commit messages'));
    expect(row(root, 'claude')?.querySelector('.provider__state')?.textContent?.trim()).toBe('Not connected');
  });

  it('waarschuwt als een aanbieder gekozen is maar niet verbonden', async () => {
    backend.assistantStatus.mockResolvedValue(assistantStatus({ hasKey: false }));

    const root = await render();

    await vi.waitFor(() => expect(row(root, 'claude')?.querySelector('.provider__state--missing')?.textContent).toContain('Not connected, but chosen for heavy work'));
  });

  it('controleert en bewaart de sleutel van een aanbieder, en leegt het veld', async () => {
    const root = await render();
    const mistral = await open(root, 'mistral');
    const key = mistral.querySelector<HTMLInputElement>('input[type="password"]')!;

    expect(button(mistral, 'Save')?.disabled).toBe(true);
    expect(button(mistral, 'Get a key')).toBeDefined();
    type(key, 'fake-mistral-key');
    await settle();
    button(mistral, 'Save')?.click();

    await vi.waitFor(() => expect(backend.saveCloudKey).toHaveBeenCalledWith('mistral', 'fake-mistral-key'));
    await settle();
    expect(key.value).toBe('');
    expect(row(root, 'mistral')?.querySelector('.provider__dot--on')).not.toBeNull();

    button(row(root, 'mistral')!, 'Remove')?.click();

    await vi.waitFor(() => expect(backend.saveCloudKey).toHaveBeenLastCalledWith('mistral', ''));
  });

  it('zegt onder het veld waarom Anthropic de sleutel niet accepteerde', async () => {
    backend.saveAssistantKey.mockRejectedValue(new AppError('assistant_key_rejected', 'offline: dial tcp'));

    const root = await render();
    const claude = await open(root, 'claude');

    button(claude, 'Replace')?.click();
    await settle();
    type(claude.querySelector('input[type="password"]'), 'sk-ant-abc');
    await settle();
    button(claude, 'Save')?.click();

    await vi.waitFor(() => expect(claude.querySelector('[role="alert"]')?.textContent).toContain('No connection to api.anthropic.com'));
  });

  it('bewaart een lokaal eindpunt met modelnaam, zonder bevestiging voor deze computer, en laat de standaard staan', async () => {
    const root = await render();
    const local = await open(root, 'local');
    const [endpoint, model] = [...local.querySelectorAll<HTMLInputElement>('input[type="text"]')];

    expect(endpoint.value).toBe('http://127.0.0.1:11434');
    expect(local.querySelector('.warning')).toBeNull();
    expect(button(local, 'Save')?.disabled).toBe(true);

    type(model, 'qwen2.5-coder');
    await settle();
    button(local, 'Save')?.click();

    await vi.waitFor(() => expect(backend.saveSmallThings).toHaveBeenCalledWith('claude', 'http://127.0.0.1:11434', 'qwen2.5-coder', false));
  });

  it('waarschuwt bij een eindpunt buiten deze computer en vraagt een bevestiging', async () => {
    const root = await render();
    const local = await open(root, 'local');
    const [endpoint, model] = [...local.querySelectorAll<HTMLInputElement>('input[type="text"]')];

    type(model, 'llama3');
    type(endpoint, 'http://192.168.1.20:11434');
    await settle();

    expect(local.querySelector('.warning')?.textContent).toContain('192.168.1.20:11434 is not on this computer');
    expect(button(local, 'Save')?.disabled).toBe(true);

    local.querySelector<HTMLInputElement>('.warning input[type="checkbox"]')?.click();
    await settle();
    expect(button(local, 'Save')?.disabled).toBe(false);

    // Een ander adres erft de bevestiging niet.
    type(endpoint, 'http://192.168.1.21:11434');
    await settle();
    expect(button(local, 'Save')?.disabled).toBe(true);
  });

  it('bewaart de sleutel van het eindpunt apart en haalt hem weer weg', async () => {
    const root = await render();
    const local = await open(root, 'local');
    const key = local.querySelector<HTMLInputElement>('input[type="password"]')!;

    type(key, 'fake-local-key');
    await settle();
    button(local, 'Save key')?.click();

    await vi.waitFor(() => expect(backend.saveLocalKey).toHaveBeenCalledWith('fake-local-key'));
    await vi.waitFor(() => expect(key.value).toBe(''));
    expect(backend.saveSmallThings).not.toHaveBeenCalled();

    await settle();
    button(row(root, 'local')!, 'Remove key')?.click();

    await vi.waitFor(() => expect(backend.saveLocalKey).toHaveBeenLastCalledWith(''));
  });

  it('klapt één aanbieder tegelijk uit', async () => {
    const root = await render();

    await open(root, 'mistral');
    await open(root, 'openai');

    expect(root.querySelectorAll('.provider__body').length).toBe(1);
    expect(row(root, 'openai')?.querySelector('.provider__body')).not.toBeNull();
  });
});
