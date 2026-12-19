import { TestBed } from '@angular/core/testing';

import { createFakeBackend, FakeBackend, provideFakeBackend } from '../../testing/fake-backend';
import { AgentModelStore } from './agent-model-store';

describe('AgentModelStore', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    for (const key of ['agent-model', 'agent-cli', 'agent-model:vibe']) {
      localStorage.removeItem(key);
    }

    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  /** De store, nadat hij de agents bij de backend haalde. */
  async function loaded(): Promise<AgentModelStore> {

    const store = TestBed.inject(AgentModelStore);

    await vi.waitFor(() => expect(store.agents().length).toBe(3));

    return store;
  }

  it('begint met Claude Code op zijn standaard', async () => {
    const store = await loaded();

    expect(store.cli()).toBe('claude');
    expect(store.model()).toBe('');
    expect(store.models().map((option) => option.title)).toEqual(['Default', 'Fable', 'Opus', 'Sonnet', 'Haiku']);
  });

  it('bewaart de keuze, en vergeet hem weer bij de standaard', async () => {
    const store = await loaded();

    store.set('fable');
    expect(store.model()).toBe('fable');
    expect(localStorage.getItem('agent-model')).toBe('fable');

    store.set('');
    expect(store.model()).toBe('');
    expect(localStorage.getItem('agent-model')).toBeNull();
  });

  it('onthoudt per agent zijn eigen model', async () => {
    const store = await loaded();

    store.set('opus');
    store.setCli('vibe');
    expect(store.agent().name).toBe('Mistral Vibe');
    expect(store.model()).toBe('');
    expect(store.models().map((option) => option.title)).toEqual(['Default', 'mistral-medium', 'mistral-large-4']);

    store.set('mistral-large-4');
    expect(localStorage.getItem('agent-cli')).toBe('vibe');
    expect(localStorage.getItem('agent-model:vibe')).toBe('mistral-large-4');

    store.setCli('claude');
    expect(store.model()).toBe('opus');
    expect(localStorage.getItem('agent-cli')).toBeNull();
  });

  it('leest een onbekend bewaard model of een onbekende agent als de standaard', async () => {
    localStorage.setItem('agent-model', 'gpt-5');
    localStorage.setItem('agent-cli', 'nope');
    const store = await loaded();

    expect(store.cli()).toBe('claude');
    expect(store.model()).toBe('');
    store.set('--verbose');
    expect(store.model()).toBe('');
  });

  it('houdt Claude Code als de backend geen lijst geeft', async () => {
    backend.agentClis.mockRejectedValue(new Error('no backend'));
    const store = TestBed.inject(AgentModelStore);

    await Promise.resolve();
    expect(store.agents().map((agent) => agent.id)).toEqual(['claude']);
    expect(store.cli()).toBe('claude');
  });
});
