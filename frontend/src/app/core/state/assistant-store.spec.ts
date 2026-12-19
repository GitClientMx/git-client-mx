import { TestBed } from '@angular/core/testing';

import { assistantStatus, createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY, smallThings } from '../../testing/fake-backend';
import { AppError } from '../wails/app-error';
import { AssistantPlan, CommandClass, RestorePoint } from '../wails/backend';
import { AssistantStore, commandLine } from './assistant-store';
import { RepositoryStore } from './repository-store';

const PLAN: AssistantPlan = {
  id: 'plan-1',
  summary: 'Eerst de wijzigingen opbergen, dan mergen.',
  notice: '',
  steps: [
    { args: ['stash'], explanation: 'Opbergen', class: CommandClass.ClassChange, reason: '', tool: '', input: '', title: '', details: [], pending: '', outward: false },
    { args: ['merge', 'feature'], explanation: 'Mergen', class: CommandClass.ClassChange, reason: '', tool: '', input: '', title: '', details: [], pending: '', outward: false },
  ],
};

const POINT: RestorePoint = {
  id: 'herstel-1',
  at: new Date('2026-11-14T10:00:00Z'),
  note: PLAN.summary,
  head: 'a'.repeat(40),
  branch: 'main',
  branches: {},
  worktree: 'b'.repeat(40),
  incomplete: false,
  untracked: '',
  skipped: [],
};

const SMALL_CLAUDE = smallThings({ endpoint: '', host: '' });

describe('AssistantStore', () => {
  let backend: FakeBackend;
  let store: AssistantStore;

  beforeEach(async () => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    store = TestBed.inject(AssistantStore);
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    await vi.waitFor(() => expect(store.hasKey()).toBe(true));
  });

  it('begint bij de eerste vraag een gesprek en volgt de events', async () => {
    await store.ask('Wat is er mis?');

    expect(backend.startAssistant).toHaveBeenCalledWith(REPOSITORY.root, { title: '', code: '', detail: '' });
    expect(backend.askAssistant).toHaveBeenCalledWith('gesprek-1', 'Wat is er mis?');
    expect(store.busy()).toBe(true);

    backend.emitAssistantEvent({ conversation: 'gesprek-1', type: 'progress', text: 'Ik kijk naar de status.' });
    const command = { tool: '', args: ['status'], purpose: 'status', class: CommandClass.ClassRead, refused: '', exitCode: 0, output: 'clean' };

    backend.emitAssistantEvent({ conversation: 'gesprek-1', type: 'command', command });
    backend.emitAssistantEvent({ conversation: 'gesprek-1', type: 'text', text: 'Er is ' });
    backend.emitAssistantEvent({ conversation: 'gesprek-1', type: 'text', text: 'niets mis.' });
    // Een event van een ander gesprek telt niet mee.
    backend.emitAssistantEvent({ conversation: 'ander', type: 'text', text: 'ruis' });
    backend.emitAssistantEvent({ conversation: 'gesprek-1', type: 'done', inputTokens: 100, cachedTokens: 50, outputTokens: 20 });

    expect(store.items().map((item) => item.kind)).toEqual(['question', 'progress', 'command', 'answer']);
    expect(store.items()[3]).toMatchObject({ kind: 'answer', text: 'Er is niets mis.' });
    expect(store.busy()).toBe(false);
    expect(store.usage()).toEqual({ input: 100, cached: 50, output: 20 });

    // Een vervolgvraag blijft in hetzelfde gesprek.
    await store.ask('En nu?');
    expect(backend.startAssistant).toHaveBeenCalledTimes(1);
  });

  it('geeft het antwoord op een plan door, en laat een open plan vervallen als het antwoord stopt', async () => {
    await store.ask('Los het op');
    backend.emitAssistantEvent({ conversation: 'gesprek-1', type: 'plan', plan: PLAN });

    expect(store.waiting()).toBe(true);

    const plan = store.items()[1];

    if (plan.kind !== 'plan') {
      throw new Error('geen plan');
    }

    await store.decide(plan, true, ' graag ');
    expect(backend.decideAssistant).toHaveBeenCalledWith('gesprek-1', 'plan-1', true, 'graag');
    expect(store.items()[1]).toMatchObject({ state: 'approved' });

    backend.emitAssistantEvent({ conversation: 'gesprek-1', type: 'plan', plan: { ...PLAN, id: 'plan-2' } });
    backend.emitAssistantEvent({ conversation: 'gesprek-1', type: 'stopped' });

    expect(store.items()[2]).toMatchObject({ kind: 'plan', state: 'expired' });
    expect(store.items().at(-1)?.kind).toBe('stopped');
    expect(store.waiting()).toBe(false);
  });

  it('zet een herstelpunt terug', async () => {
    await store.ask('Los het op');
    backend.emitAssistantEvent({ conversation: 'gesprek-1', type: 'restorePoint', restorePoint: POINT });
    backend.emitAssistantEvent({ conversation: 'gesprek-1', type: 'done' });

    const item = store.items()[1];

    if (item.kind !== 'restorePoint') {
      throw new Error('geen herstelpunt');
    }

    expect(await store.restore(item)).toBe(true);
    expect(backend.restore).toHaveBeenCalledWith(REPOSITORY.root, 'herstel-1');
    expect(store.items()[1]).toMatchObject({ state: 'restored' });
  });

  it('zet een vraag die niet aankwam terug in het invoerveld', async () => {
    backend.askAssistant.mockRejectedValue(new AppError('assistant_no_key', ''));

    await store.ask('Hallo');

    expect(store.items()).toEqual([]);
    expect(store.draft()).toBe('Hallo');
    expect(store.error()?.code).toBe('assistant_no_key');
    expect(store.busy()).toBe(false);
  });

  it('opent bij een fout het paneel met een nieuw gesprek dat de fout kent', async () => {
    await store.ask('Oude vraag');
    await store.solve({ title: 'Push geweigerd', code: 'push_rejected', detail: 'rejected' }, 'Help');

    expect(store.open()).toBe(true);
    expect(backend.closeAssistant).toHaveBeenCalledWith('gesprek-1');
    expect(backend.startAssistant).toHaveBeenLastCalledWith(REPOSITORY.root, { title: 'Push geweigerd', code: 'push_rejected', detail: 'rejected' });
    expect(store.items()).toEqual([expect.objectContaining({ kind: 'question', text: 'Help' })]);
  });

  it('zet de vraag klaar als er nog geen sleutel is', async () => {
    backend.assistantStatus.mockResolvedValue({ hasKey: false, model: 'claude-opus-5-5', models: [], smallThings: SMALL_CLAUDE, actions: assistantStatus().actions, heavy: assistantStatus().heavy });
    await store.loadStatus();

    await store.solve({ title: 'Fout', code: 'git_failed', detail: '' }, 'Help');

    expect(backend.askAssistant).not.toHaveBeenCalled();
    expect(store.draft()).toBe('Help');
    expect(store.open()).toBe(true);
  });

  it('verzamelt wat het lokale model streamt, per functie, voor de geopende repository', () => {
    backend.emitAssistantEvent({ conversation: REPOSITORY.root, type: 'smallText', detail: 'commit_message', text: 'Zet ' });
    backend.emitAssistantEvent({ conversation: REPOSITORY.root, type: 'smallText', detail: 'commit_message', text: 'a.txt' });
    // Een andere repository telt niet mee.
    backend.emitAssistantEvent({ conversation: '/elders', type: 'smallText', detail: 'commit_message', text: 'ruis' });

    expect(store.streamed()).toEqual({ name: 'commit_message', text: 'Zet a.txt' });

    // Een andere functie begint opnieuw, en een nieuwe aanroep wist.
    backend.emitAssistantEvent({ conversation: REPOSITORY.root, type: 'smallText', detail: 'branch_title', text: 'Titel' });
    expect(store.streamed()).toEqual({ name: 'branch_title', text: 'Titel' });

    store.clearStreamed();
    expect(store.streamed()).toEqual({ name: '', text: '' });
  });

  it('zegt per functie wie hem doet, met de standaard als er niets bij staat', async () => {
    expect(store.providerOf('commit_message')).toBe('claude');
    expect(store.usesLocal()).toBe(false);

    await store.saveSmallFunction('commit_message', 'local');

    expect(backend.saveSmallFunction).toHaveBeenCalledWith('commit_message', 'local');
    expect(store.providerOf('commit_message')).toBe('local');
    expect(store.providerOf('task_label')).toBe('claude');
    expect(store.usesLocal()).toBe(true);
    expect(store.providerOf('onbekend')).toBe('claude');
  });

  it('begint opnieuw als de repository dicht gaat', async () => {
    await store.ask('Vraag');
    await TestBed.inject(RepositoryStore).close();
    TestBed.tick();

    expect(store.items()).toEqual([]);
    expect(backend.closeAssistant).toHaveBeenCalledWith('gesprek-1');
  });
});

describe('commandLine', () => {
  it('zet aanhalingstekens om argumenten met spaties', () => {
    expect(commandLine(['commit', '-m', 'Twee woorden'])).toBe('commit -m "Twee woorden"');
    expect(commandLine(['log', '--oneline'])).toBe('log --oneline');
  });
});
