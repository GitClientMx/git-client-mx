import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { ToastStore } from '../../core/state/toast-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { agentWorktree, createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { AgentLaunchActions } from './agent-launch-actions';
import { WorktreeActions } from './worktree-actions';

describe('Agents in een nieuwe repository', () => {
  let backend: FakeBackend;

  const a = agentWorktree('a');

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  async function open(): Promise<WorktreeActions> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    await TestBed.inject(WorktreeStore).load(true);

    return TestBed.inject(WorktreeActions);
  }

  it('start een agent ook zonder commits: de backend maakt zelf de eerste commit', async () => {
    backend.openRepository.mockResolvedValue({ ...REPOSITORY, head: { ...REPOSITORY.head, unborn: true } });
    backend.createAgents.mockResolvedValue([]);
    await open();

    const started = await TestBed.inject(AgentLaunchActions).start({ name: 'first', task: '', attempts: 1, start: 'none', askFirst: false, cli: '', model: '' });

    expect(started).toBe(true);
    expect(backend.createAgents).toHaveBeenCalledWith(REPOSITORY.root, { name: 'first', base: '', attempts: 1, task: '', cli: '', model: '' });
    expect(TestBed.inject(ToastStore).toasts().filter((toast) => toast.kind === 'error')).toEqual([]);
  });

  it('opent zonder setupcommando de instelling, en draait het na het invullen', async () => {
    backend.worktreeSetup
      .mockResolvedValueOnce({ files: [], command: '', run: '', url: '' })
      .mockResolvedValueOnce({ files: [], command: '', run: '', url: '' })
      .mockResolvedValue({ files: [], command: 'npm ci', run: '', url: '' });
    const actions = await open();
    const done = actions.runCommand(a, 'prepare');

    await vi.waitFor(() => expect(document.querySelector('#setup-title')).not.toBeNull());
    document.querySelector<HTMLButtonElement>('app-setup-dialog button[type="submit"]')?.click();
    await done;

    expect(backend.setWorktreeSetup).toHaveBeenCalled();
    expect(backend.prepareWorktree).toHaveBeenCalledWith(REPOSITORY.root, a.path);
  });

  it('draait niets als de instelling geannuleerd wordt', async () => {
    const actions = await open();
    const done = actions.runCommand(a, 'try');

    await vi.waitFor(() => expect(document.querySelector('#setup-title')).not.toBeNull());
    [...document.querySelectorAll<HTMLButtonElement>('app-setup-dialog button')].find((button) => button.textContent?.trim() === 'Cancel')?.click();
    await done;

    expect(backend.tryWorktree).not.toHaveBeenCalled();
  });
});
