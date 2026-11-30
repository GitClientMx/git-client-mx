import { TestBed } from '@angular/core/testing';

import { agentWorktree, createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { lastErrorToast } from '../../testing/toasts';
import { SemanticReport, SemanticWarning } from '../wails/backend';
import { RepositoryStore } from './repository-store';
import { SemanticStore } from './semantic-store';

const ONE = agentWorktree('one');
const TWO = agentWorktree('two');

const WARNING: SemanticWarning = {
  first: { name: 'one', path: ONE.path, branch: 'agent/one' },
  second: { name: 'two', path: TWO.path, branch: 'agent/two' },
  command: 'go build ./...',
  exitCode: 1,
  output: 'undefined: Foo',
  reason: '',
};

function report(warnings: SemanticWarning[], command = 'go build ./...'): SemanticReport {

  return { command, withTests: false, warnings, checking: false, pairs: 1, skipped: 0 };
}

describe('SemanticStore', () => {
  let backend: FakeBackend;
  let store: SemanticStore;

  async function open(): Promise<void> {

    store = TestBed.inject(SemanticStore);
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    TestBed.tick();
  }

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  it('kijkt alleen zolang de cockpit open staat, en opnieuw bij een melding van Go', async () => {
    backend.semanticConflicts.mockResolvedValue(report([WARNING]));
    await open();

    expect(backend.semanticConflicts).not.toHaveBeenCalled();

    const stop = store.watch();

    await vi.waitFor(() => expect(store.warnings()).toEqual([WARNING]));
    expect(store.command()).toBe('go build ./...');
    expect(store.warningsOf(ONE)).toEqual([WARNING]);
    expect(store.warningsOf(TWO)).toEqual([WARNING]);
    expect(store.warningsOf(agentWorktree('three'))).toEqual([]);

    backend.semanticConflicts.mockClear();
    backend.emitSemantic(REPOSITORY.root);
    await vi.waitFor(() => expect(backend.semanticConflicts).toHaveBeenCalledTimes(1));

    stop();
    backend.semanticConflicts.mockClear();
    backend.emitSemantic(REPOSITORY.root);

    expect(backend.semanticConflicts).not.toHaveBeenCalled();
  });

  it('stelt een controlecommando voor uit de projectbestanden, en zegt niets als dat niet lukt', async () => {
    await open();
    backend.suggestBuildCommand.mockResolvedValueOnce('go build ./...');

    expect(await store.suggestCommand()).toBe('go build ./...');
    expect(backend.suggestBuildCommand).toHaveBeenCalledWith(REPOSITORY.root);

    backend.suggestBuildCommand.mockRejectedValueOnce(new Error('no repository'));

    expect(await store.suggestCommand()).toBe('');
  });

  it('bewaart het commando en stopt de controle, met opnieuw laden erna', async () => {
    await open();
    const stop = store.watch();
    backend.semanticConflicts.mockClear();

    expect(await store.setCommand('  go build ./...  ')).toBe(true);
    expect(backend.setBuildCommand).toHaveBeenCalledWith(REPOSITORY.root, 'go build ./...');
    expect(backend.setBuildWithTests).not.toHaveBeenCalled();

    expect(await store.setCommand('go build ./...', true)).toBe(true);
    expect(backend.setBuildWithTests).toHaveBeenCalledWith(REPOSITORY.root, true);
    expect(backend.semanticConflicts).toHaveBeenCalled();

    expect(await store.stop()).toBe(true);
    expect(backend.stopSemanticCheck).toHaveBeenCalledWith(REPOSITORY.root);

    stop();
  });

  it('stuurt de melding naar beide agents, elk met de andere als partner', async () => {
    backend.sendSemanticFeedback.mockResolvedValueOnce({ sent: true, terminal: 't1', prompt: 'p1' });
    backend.sendSemanticFeedback.mockResolvedValueOnce({ sent: false, terminal: '', prompt: 'p2' });
    await open();

    const deliveries = await store.sendBoth(WARNING);

    expect(backend.sendSemanticFeedback).toHaveBeenNthCalledWith(1, REPOSITORY.root, ONE.path, TWO.path);
    expect(backend.sendSemanticFeedback).toHaveBeenNthCalledWith(2, REPOSITORY.root, TWO.path, ONE.path);
    expect(deliveries?.map((delivery) => delivery.prompt)).toEqual(['p1', 'p2']);
  });

  it('houdt een fout vast zonder iets te sturen als de eerste mislukt', async () => {
    backend.sendSemanticFeedback.mockRejectedValueOnce(new Error('weg'));
    await open();

    expect(await store.sendBoth(WARNING)).toBeNull();
    expect(lastErrorToast()).toBeDefined();
    expect(backend.sendSemanticFeedback).toHaveBeenCalledTimes(1);
  });
});
