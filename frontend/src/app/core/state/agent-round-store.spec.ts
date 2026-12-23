import { TestBed } from '@angular/core/testing';

import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { AgentRoundStore } from './agent-round-store';
import { RepositoryStore } from './repository-store';

describe('AgentRoundStore', () => {
  let backend: FakeBackend;

  beforeEach(async () => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  it('houdt de rondes bij van een worktree die al geladen is, en van geen andere', async () => {
    const store = TestBed.inject(AgentRoundStore);

    await store.load('/w/een');
    backend.agentRounds.mockClear();

    backend.emitAgentRound('/w/een');
    backend.emitAgentRound('/w/twee');

    await vi.waitFor(() => expect(backend.agentRounds).toHaveBeenCalledTimes(1));
    expect(backend.agentRounds).toHaveBeenCalledWith(REPOSITORY.root, '/w/een');
  });

  it('luistert niet meer als de store verdwijnt', async () => {
    const store = TestBed.inject(AgentRoundStore);

    await store.load('/w/een');
    TestBed.resetTestingModule();
    backend.agentRounds.mockClear();

    backend.emitAgentRound('/w/een');
    await Promise.resolve();

    expect(backend.agentRounds).not.toHaveBeenCalled();
  });
});
