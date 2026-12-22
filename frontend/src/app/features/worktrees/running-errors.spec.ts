import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { TerminalStore } from '../../core/state/terminal-store';
import { AppError, AppErrorKind, AppErrors, FaultLanguage, PromptState } from '../../core/wails/backend';
import { agentWorktree, createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY, terminal } from '../../testing/fake-backend';
import { errorSource, RunningErrors } from './running-errors';

function appError(id: string, overrides: Partial<AppError> = {}): AppError {

  return { id, kind: AppErrorKind.AppErrorLog, language: FaultLanguage.$zero, message: `problem ${id}`, where: '', frames: [], count: 1, ...overrides };
}

describe('RunningErrors', () => {
  let backend: FakeBackend;

  const agent = agentWorktree('one');
  const trace = appError('a1', { kind: AppErrorKind.AppErrorTrace, language: FaultLanguage.LangNode, message: 'TypeError: boom', where: 'src/cart.js:12', count: 3 });
  const log = appError('b2', { message: '[vite] Internal server error: Failed to load' });
  const idle = { watching: false, canWatch: false, watchProblem: '' };
  const found: AppErrors = { terminal: 't9', command: 'npm run dev', running: true, errors: [trace, log], ...idle };

  beforeEach(() => {
    backend = createFakeBackend();
    backend.appErrors.mockResolvedValue(found);
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(RunningErrors);

    fixture.componentRef.setInput('worktree', agent);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelector('.errors__item')).not.toBeNull());
    await fixture.whenStable();

    return root;
  }

  function button(root: HTMLElement, text: string): HTMLButtonElement | undefined {

    return [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === text);
  }

  it('noemt de bron van een fout', () => {
    expect(errorSource(trace)).toBe('Node stack trace');
    expect(errorSource(log)).toBe('Server log');
    expect(errorSource(appError('c', { kind: AppErrorKind.AppErrorTrace }))).toBe('Stack trace');
    expect(errorSource(appError('d', { kind: AppErrorKind.AppErrorConsole }))).toBe('Console');
    expect(errorSource(appError('e', { kind: AppErrorKind.AppErrorNetwork }))).toBe('Network');
  });

  it('toont de fouten met hun plek en aantal', async () => {
    const root = await render();
    const items = [...root.querySelectorAll('.errors__item')];

    expect(items).toHaveLength(2);
    expect(items[0].textContent).toContain('TypeError: boom');
    expect(items[0].textContent).toContain('src/cart.js:12');
    expect(items[0].textContent).toContain('× 3');
    expect(root.querySelector('.errors__hint')?.textContent).toContain('npm run dev');
  });

  it('is er niet zonder startcommando', async () => {
    backend.appErrors.mockResolvedValue({ terminal: '', command: '', running: false, errors: [], ...idle });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(RunningErrors);

    fixture.componentRef.setInput('worktree', agent);
    await vi.waitFor(() => expect(backend.appErrors).toHaveBeenCalled());
    await fixture.whenStable();

    expect((fixture.nativeElement as HTMLElement).querySelector('.errors')).toBeNull();
  });

  it('stuurt alleen de aangevinkte fouten naar de agent', async () => {
    const root = await render();

    root.querySelectorAll<HTMLInputElement>('.errors__pick input')[1].click();
    await vi.waitFor(() => expect(root.querySelector('.errors__actions')?.textContent).toContain('1 of 2 selected'));
    button(root, 'Send to agent')?.click();

    await vi.waitFor(() => expect(backend.sendAppErrors).toHaveBeenCalledWith(REPOSITORY.root, agent.path, ['a1']));
  });

  it('begint de lijst opnieuw', async () => {
    const root = await render();

    backend.appErrors.mockResolvedValue({ ...found, errors: [] });
    button(root, 'Clear list')?.click();

    await vi.waitFor(() => expect(backend.clearAppErrors).toHaveBeenCalledWith(REPOSITORY.root, agent.path));
    await vi.waitFor(() => expect(root.querySelector('.errors__empty')?.textContent).toContain('since you cleared the list'));
  });

  it('leest niet opnieuw bij een nieuw object of een andere prompt, wel als een startcommando begint', async () => {
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(RunningErrors);
    const terminals = TestBed.inject(TerminalStore);

    fixture.componentRef.setInput('worktree', agent);
    await vi.waitFor(() => expect(backend.appErrors).toHaveBeenCalled());
    await fixture.whenStable();
    backend.appErrors.mockClear();

    terminals.add(terminal({ id: 'claude', path: agent.path }));
    backend.emitTerminalPrompt({ id: 'claude', prompt: PromptState.PromptWorking });
    fixture.componentRef.setInput('worktree', { ...agent, head: 'f'.repeat(40) });
    await fixture.whenStable();

    expect(backend.appErrors).not.toHaveBeenCalled();

    terminals.add(terminal({ id: 'dev', path: agent.path, command: 'npm run dev' }));
    await vi.waitFor(() => expect(backend.appErrors).toHaveBeenCalledWith(REPOSITORY.root, agent.path));
  });

  it('leest opnieuw na nieuwe uitvoer van het startcommando', async () => {
    await render();
    backend.appErrors.mockClear();

    backend.emitTerminalOutput('t9', 'ERROR new problem\n');

    await vi.waitFor(() => expect(backend.appErrors).toHaveBeenCalledWith(REPOSITORY.root, agent.path), { timeout: 3000 });
  });

  it('kijkt op verzoek mee met de pagina en leest opnieuw bij nieuwe fouten', async () => {
    backend.appErrors.mockResolvedValue({ ...found, canWatch: true });
    const root = await render();

    backend.appErrors.mockResolvedValue({ ...found, watching: true });
    button(root, 'Watch the page')?.click();

    await vi.waitFor(() => expect(backend.watchAppPage).toHaveBeenCalledWith(REPOSITORY.root, agent.path));
    await vi.waitFor(() => expect(root.textContent).toContain('Watching the console and network'));
    expect(button(root, 'Watch the page')).toBeUndefined();

    const network = appError('n1', { kind: AppErrorKind.AppErrorNetwork, message: 'POST /api/cart → 500', where: '/api/cart' });

    backend.appErrors.mockResolvedValue({ ...found, errors: [trace, log, network], watching: true });
    backend.emitAppError('/elders');
    backend.emitAppError(agent.path);

    await vi.waitFor(() => expect(root.querySelectorAll('.errors__item')).toHaveLength(3));
    expect(root.textContent).toContain('Network');
    expect(root.textContent).toContain('POST /api/cart → 500');
  });

  it('zegt waarom het meekijken stopte', async () => {
    backend.appErrors.mockResolvedValue({ ...found, watchProblem: 'no window on the debug port' });
    const root = await render();

    expect(root.textContent).toContain('Watching stopped: no window on the debug port');
  });
});
