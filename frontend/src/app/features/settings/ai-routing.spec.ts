import { ComponentFixture, TestBed } from '@angular/core/testing';

import { AgentModelStore } from '../../core/state/agent-model-store';
import { AssistantStore } from '../../core/state/assistant-store';
import { type AssistantStatus } from '../../core/wails/backend';
import { assistantStatus, createFakeBackend, FakeBackend, provideFakeBackend, smallThings } from '../../testing/fake-backend';
import { AiRouting } from './ai-routing';

/** De status met Mistral verbonden, en eventueel een model voor de kleine dingen. */
function withMistral(model = '', overrides: Partial<AssistantStatus> = {}): AssistantStatus {

  const base = smallThings();

  return assistantStatus({ smallThings: { ...base, clouds: base.clouds.map((c) => (c.id === 'mistral' ? { ...c, hasKey: true, model } : c)) }, ...overrides });
}

describe('AiRouting', () => {
  let backend: FakeBackend;
  let fixture: ComponentFixture<AiRouting>;

  beforeEach(() => {
    backend = createFakeBackend();
    localStorage.clear();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    TestBed.inject(AssistantStore);

    fixture = TestBed.createComponent(AiRouting);

    await settle();
    await vi.waitFor(() => expect(route(fixture.nativeElement as HTMLElement, 'commit_message')).not.toBeNull());

    return fixture.nativeElement as HTMLElement;
  }

  async function settle(): Promise<void> {

    await fixture.whenStable();
    fixture.detectChanges();
  }

  function route(root: HTMLElement, name: string): HTMLElement | null {

    return root.querySelector<HTMLElement>(`[data-route="${name}"]`);
  }

  /** De selects van een regel: eerst de aanbieder, dan het model. */
  function selects(root: HTMLElement, name: string): HTMLSelectElement[] {

    return [...route(root, name)!.querySelectorAll<HTMLSelectElement>('select')];
  }

  function choose(select: HTMLSelectElement, value: string): void {

    select.value = value;
    select.dispatchEvent(new Event('change'));
  }

  function option(select: HTMLSelectElement, value: string): HTMLOptionElement | undefined {

    return [...select.options].find((o) => o.value === value);
  }

  it('zet per taak een regel neer, alles bij Claude, en zegt waar de tekst heen gaat', async () => {
    const root = await render();

    for (const name of ['heavy', 'commit_message', 'branch_title', 'task_label', 'agent']) {
      expect(route(root, name), name).not.toBeNull();
    }

    for (const name of ['heavy', 'commit_message', 'branch_title', 'task_label']) {
      expect(selects(root, name)[0].value, name).toBe('claude');
    }

    expect(route(root, 'commit_message')?.textContent).toContain('Claude Haiku 5.5');
    expect(root.querySelector('.routes__destination')?.textContent).toContain('api.anthropic.com');
    expect(root.querySelector('.routes__destination')?.textContent).not.toContain('api.mistral.ai');
  });

  it('zet de aanbieders op naam, en een die niet verbonden is staat erbij maar is niet te kiezen', async () => {
    const root = await render();
    const [heavy] = selects(root, 'heavy');
    const [commit] = selects(root, 'commit_message');

    expect([...heavy.options].map((o) => o.value)).toEqual(['claude', 'gemini', 'mistral', 'openai']);
    expect(option(heavy, 'mistral')?.textContent?.trim()).toBe('Mistral (not connected)');
    expect(option(heavy, 'mistral')?.disabled).toBe(true);
    expect(option(heavy, 'local')).toBeUndefined();
    expect(option(commit, 'local')?.disabled).toBe(true);
  });

  it('bewaart de keuze per functie meteen, en vraagt dan het model van die aanbieder', async () => {
    backend.assistantStatus.mockResolvedValue(withMistral());
    backend.saveSmallFunction.mockImplementation((name, provider) => {
      const status = withMistral();

      status.smallThings.functions = status.smallThings.functions.map((f) => (f.name === name ? { ...f, provider } : f));

      return Promise.resolve(status);
    });

    const root = await render();

    await vi.waitFor(() => expect(option(selects(root, 'branch_title')[0], 'mistral')?.disabled).toBe(false));
    choose(selects(root, 'branch_title')[0], 'mistral');

    await vi.waitFor(() => expect(backend.saveSmallFunction).toHaveBeenCalledWith('branch_title', 'mistral'));
    await settle();
    expect(backend.saveSmallThings).not.toHaveBeenCalled();
    expect(root.querySelector('.routes__destination')?.textContent).toContain('api.mistral.ai');

    const model = (): HTMLSelectElement => selects(root, 'branch_title')[1];

    await vi.waitFor(() => expect(model().options.length).toBe(3));
    expect(model().value).toBe('');
    choose(model(), 'mistral-small-latest');

    await vi.waitFor(() => expect(backend.saveCloudModel).toHaveBeenCalledWith('mistral', 'mistral-small-latest'));
  });

  it('laat het lokale model pas kiezen als het onder Providers is ingesteld', async () => {
    backend.assistantStatus.mockResolvedValue(assistantStatus({ smallThings: smallThings({ provider: 'local', model: 'qwen2.5-coder' }) }));

    const root = await render();

    await vi.waitFor(() => expect(selects(root, 'task_label')[0].value).toBe('local'));
    expect(route(root, 'task_label')?.textContent).toContain('qwen2.5-coder');
    expect(root.querySelector('.routes__destination')?.textContent).toContain('this computer');
  });

  it('kiest wie het zware werk doet: een aanbieder pas met een model, Claude meteen', async () => {
    backend.assistantStatus.mockResolvedValue(withMistral());

    const root = await render();

    await vi.waitFor(() => expect(option(selects(root, 'heavy')[0], 'mistral')?.disabled).toBe(false));
    choose(selects(root, 'heavy')[0], 'mistral');
    await settle();

    expect(root.querySelector('[data-heavy-pending]')?.textContent).toContain('Until then it stays with Claude');
    expect(backend.saveHeavy).not.toHaveBeenCalled();

    const model = (): HTMLSelectElement => selects(root, 'heavy')[1];

    await vi.waitFor(() => expect(model().options.length).toBe(3));
    choose(model(), 'mistral-large-latest');

    await vi.waitFor(() => expect(backend.saveHeavy).toHaveBeenCalledWith('mistral', 'mistral-large-latest'));
    await settle();
    expect(root.querySelector('[data-heavy-pending]')).toBeNull();

    choose(selects(root, 'heavy')[0], 'claude');

    await vi.waitFor(() => expect(backend.saveHeavy).toHaveBeenLastCalledWith('claude', ''));
  });

  it('kiest het model van Claude voor het zware werk', async () => {
    const root = await render();
    const [, model] = selects(root, 'heavy');

    expect(model.value).toBe('claude-opus-5-5');
    choose(model, 'claude-sonnet-5-5');

    await vi.waitFor(() => expect(backend.saveAssistantModel).toHaveBeenCalledWith('claude-sonnet-5-5'));
  });

  it('kiest met welke agent een nieuwe worktree start, en zegt welke niet geïnstalleerd is', async () => {
    const root = await render();
    const agent = (): HTMLSelectElement => selects(root, 'agent')[0];

    await vi.waitFor(() => expect(agent().options.length).toBe(3));
    expect(option(agent(), 'gemini')?.textContent?.trim()).toBe('Gemini CLI (not installed)');

    choose(agent(), 'vibe');
    await settle();

    expect(TestBed.inject(AgentModelStore).cli()).toBe('vibe');
    expect([...selects(root, 'agent')[1].options].map((o) => o.value)).toEqual(['', 'mistral-medium', 'mistral-large-4']);
  });
});
