import { TestBed } from '@angular/core/testing';

import { agentModel, AgentModelStore } from './agent-model-store';

describe('AgentModelStore', () => {
  beforeEach(() => localStorage.removeItem('agent-model'));

  it('begint op de standaard van Claude Code', () => {
    expect(TestBed.inject(AgentModelStore).model()).toBe('');
  });

  it('bewaart de keuze, en vergeet hem weer bij de standaard', () => {
    const store = TestBed.inject(AgentModelStore);

    store.set('fable');
    expect(store.model()).toBe('fable');
    expect(localStorage.getItem('agent-model')).toBe('fable');

    store.set('');
    expect(store.model()).toBe('');
    expect(localStorage.getItem('agent-model')).toBeNull();
  });

  it('leest een onbekend bewaard model als de standaard', () => {
    localStorage.setItem('agent-model', 'gpt-5');

    expect(TestBed.inject(AgentModelStore).model()).toBe('');
    expect(agentModel('--verbose')).toBe('');
    expect(agentModel('opus')).toBe('opus');
  });
});
