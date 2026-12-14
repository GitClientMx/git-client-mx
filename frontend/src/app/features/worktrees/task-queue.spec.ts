import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { QueuedTask } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY, worktree, worktreeList, agentWorktree } from '../../testing/fake-backend';
import { openBoard } from '../../testing/worktrees-page';
import { lastErrorText } from '../../testing/toasts';
import { WorktreesPage } from './worktrees-page';

function queued(id: string, title: string, overrides: Partial<QueuedTask> = {}): QueuedTask {

  return { id, title, task: `Please do ${title} properly\nand mind the tests`, attempts: 1, created: new Date('2026-11-20T10:00:00Z'), startAt: '', error: '', ...overrides };
}

describe('Taakrij op de worktrees-pagina', () => {
  let backend: FakeBackend;

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  beforeEach(() => {
    backend = createFakeBackend();
    backend.taskQueue.mockResolvedValue([queued('a1', 'Add schema'), queued('b2', 'Write docs', { attempts: 2 })]);
    backend.worktrees.mockResolvedValue(worktreeList([worktree()]));
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(WorktreesPage);
    const root = fixture.nativeElement as HTMLElement;

    await openBoard(root, 'Task queue');
    await vi.waitFor(() => expect(root.querySelector('.task')).not.toBeNull());
    await fixture.whenStable();

    return root;
  }

  function button(scope: ParentNode, label: string): HTMLButtonElement | undefined {

    return [...scope.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === label || b.getAttribute('aria-label') === label);
  }

  it('toont de taken in volgorde, met een voorproefje van de opdracht', async () => {
    const root = await render();

    expect(Array.from(root.querySelectorAll('.task__title')).map((element) => element.textContent?.trim())).toEqual(['Add schema', 'Write docs']);
    expect(root.querySelectorAll('.task__preview')[0].textContent).toContain('Please do Add schema properly · and mind the tests');
    expect(root.querySelectorAll('.task')[1].textContent).toContain('2 attempts');
    expect(root.querySelector('.tasks__hint')?.textContent).toContain('nothing starts until you press Start');
  });

  it('toont wanneer een taak vanzelf start en waarom hij dat niet kon', async () => {
    backend.taskQueue.mockResolvedValue([
      queued('a1', 'Night job', { startAt: 'window' }),
      queued('b2', 'Timed job', { startAt: 'at:2026-12-15T02:30' }),
      queued('c3', 'Broken job', { startAt: 'window', error: 'branch name exists' }),
    ]);
    const root = await render();
    const rows = root.querySelectorAll('.task');

    expect(rows[0].textContent).toContain('starts in the night window');
    expect(rows[1].textContent).toContain('starts 2026-12-15 02:30');
    expect(rows[2].textContent).toContain('Could not start: branch name exists');
    expect(root.querySelector('.tasks__hint')?.textContent).toContain('starts by itself');
  });

  it('verschuift en schrapt een taak', async () => {
    const root = await render();
    const second = root.querySelectorAll('.task')[1];

    button(second, 'Move up')?.click();
    await vi.waitFor(() => expect(backend.moveTask).toHaveBeenCalledWith(REPOSITORY.root, 'b2', -1));

    await vi.waitFor(() => expect(button(root.querySelectorAll('.task')[0], 'Remove')?.disabled).toBe(false));
    button(root.querySelectorAll('.task')[0], 'Remove')?.click();
    await vi.waitFor(() => expect(backend.removeTask).toHaveBeenCalledWith(REPOSITORY.root, 'a1'));
  });

  it('start de eerste taak met Start next: maakt de worktree en start Claude Code in de app', async () => {
    const one = agentWorktree('add-schema');

    backend.startQueuedTask.mockResolvedValue({ paths: [one.path], name: 'add-schema', task: 'Please do Add schema properly' });
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), one]));
    const root = await render();

    button(root, 'Start next')?.click();

    await vi.waitFor(() => expect(backend.startQueuedTask).toHaveBeenCalledWith(REPOSITORY.root, 'a1'));
    await vi.waitFor(() => expect(backend.startTaskInApp).toHaveBeenCalledWith(REPOSITORY.root, one.path, 'Please do Add schema properly'));
  });

  it('laat de taak staan en zegt waarom als starten niet lukt', async () => {
    backend.startQueuedTask.mockRejectedValue(new AppError('worktree_exists', 'branch agent/add-schema'));
    const root = await render();

    button(root.querySelectorAll('.task')[0], 'Start')?.click();

    await vi.waitFor(() => expect(lastErrorText()).toContain('already exists'));
    expect(root.querySelectorAll('.task')).toHaveLength(2);
    expect(backend.startTaskInApp).not.toHaveBeenCalled();
  });

  it('zet een nieuwe taak in de rij vanuit de dialoog', async () => {
    backend.addTask.mockResolvedValue(queued('c3', 'Fix login'));
    const root = await render();

    button(root, 'Queue task…')?.click();
    await vi.waitFor(() => expect(document.querySelector('.task-dialog input[type="text"]')).not.toBeNull());

    const title = document.querySelector<HTMLInputElement>('.task-dialog input[type="text"]') as HTMLInputElement;
    const task = document.querySelector<HTMLTextAreaElement>('.task-dialog textarea') as HTMLTextAreaElement;

    title.value = 'Fix login';
    title.dispatchEvent(new Event('input'));
    task.value = 'Fix the login redirect loop';
    task.dispatchEvent(new Event('input'));

    await vi.waitFor(() => expect(button(document.body, 'Queue task')?.disabled).toBe(false));
    button(document.body, 'Queue task')?.click();

    await vi.waitFor(() => expect(backend.addTask).toHaveBeenCalledWith(REPOSITORY.root, { title: 'Fix login', task: 'Fix the login redirect loop', attempts: 1, startAt: '' }));
  });
});
