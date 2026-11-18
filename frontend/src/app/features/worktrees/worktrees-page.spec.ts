import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { TerminalStore } from '../../core/state/terminal-store';
import { AppError } from '../../core/wails/app-error';
import { AgentState, ChangeKind } from '../../core/wails/backend';
import { agentWorktree, createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY, worktree, worktreeList } from '../../testing/fake-backend';
import { divergenceText, editingText, timeAgo, worktreeState } from './worktree-text';
import { WorktreesPage } from './worktrees-page';

describe('WorktreesPage', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(WorktreesPage);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.textContent).not.toContain('Loading…'));
    await fixture.whenStable();

    return root;
  }

  function button(scope: ParentNode, label: string): HTMLButtonElement | undefined {

    return [...scope.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === label);
  }

  function texts(root: HTMLElement, selector: string): string[] {

    return [...root.querySelectorAll(selector)].map((element) => element.textContent?.replace(/\s+/g, ' ').trim() ?? '');
  }

  it('legt uit wat een worktree is als er geen andere zijn', async () => {
    const root = await render();

    expect(texts(root, '.worktree__name')).toEqual(['demo']);
    expect(root.querySelector('.message')?.textContent).toContain('There are no other worktrees yet.');
    expect(root.querySelector('.toolbar__status')?.textContent).toContain('1 worktree, compared with main');
  });

  it('toont per worktree wat de agent doet, hoe ver hij is en waar hij conflicteert', async () => {
    const now = new Date();

    backend.worktrees.mockResolvedValue(
      worktreeList([
        worktree(),
        agentWorktree('one', {
          ahead: 2,
          behind: 1,
          changed: 3,
          conflicts: ['a.txt'],
          overlaps: [{ name: 'two', path: 'C:\\two', files: ['a.txt', 'b.txt'] }],
          status: { state: AgentState.AgentWaiting, message: 'Approve the plan', at: new Date(now.getTime() - 4 * 60_000) },
        }),
        agentWorktree('two', { locked: true, lockReason: 'claude agent two' }),
      ]),
    );

    const root = await render();

    expect(texts(root, '.worktree__name')).toEqual(['demo', 'one', 'two']);
    expect(texts(root, '.label')).toEqual(['Main', 'This tab']);
    expect(texts(root, '.pick .state')).toEqual(['Waiting for you', 'Running']);

    const one = root.querySelectorAll<HTMLElement>('.pick')[1];

    expect(texts(one, '.worktree__meta')[0]).toBe('agent/one · ↑2 ↓1 · 3 uncommitted files');
    expect(texts(one, '.worktree__message')).toEqual(['Approve the plan · 4 min ago']);
    expect(texts(one, '.worktree__warning')).toEqual(['Conflicts with main in 1 file', 'Conflicts with two in 2 files']);
  });

  it('waarschuwt als een andere werkmap nu dezelfde bestanden verandert, nog voor er een conflict is', async () => {
    backend.worktrees.mockResolvedValue(
      worktreeList([
        worktree({ editing: [{ name: 'one', path: 'C:\\one', files: ['a.txt'] }] }),
        agentWorktree('one', {
          changed: 1,
          editing: [
            { name: 'demo', path: REPOSITORY.root, files: ['a.txt'] },
            { name: 'two', path: 'C:\\two', files: ['a.txt', 'b.txt'] },
          ],
        }),
        agentWorktree('two'),
      ]),
    );

    const root = await render();
    const one = root.querySelectorAll<HTMLElement>('.pick')[1];

    expect(texts(one, '.worktree__editing')).toEqual(['Same file as demo right now', 'Same 2 files as two right now']);
    expect(texts(one, '.worktree__warning')).toEqual([]);

    // Het detailpaneel van de gekozen agent noemt de bestanden zelf.
    await vi.waitFor(() =>
      expect(texts(root, '.warnings__editing')).toEqual([
        'demo is changing this file too, and not everything is committed yet: a.txt',
        'two is changing these files too, and not everything is committed yet: a.txt, b.txt',
      ]),
    );
  });

  it('toont van de gekozen agent de conflicten, de bestanden en de diff', async () => {
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), agentWorktree('one', { conflicts: ['a.txt'], changed: 1 })]));
    backend.worktreeFiles.mockResolvedValue([{ path: 'src/a.txt', origPath: '', change: ChangeKind.ChangeModified }]);

    const root = await render();

    await vi.waitFor(() => expect(root.querySelectorAll('.file')).toHaveLength(1));
    expect(root.querySelector('.warnings')?.textContent).toContain('would conflict in a.txt');
    expect(root.querySelector('.files__title')?.textContent).toContain('1 file changed since main');
    expect(root.querySelector('.files__note')?.textContent).toContain('Plus 1 uncommitted file');
    expect(backend.worktreeDiff).toHaveBeenCalledWith(REPOSITORY.root, agentWorktree('one').path, 'src/a.txt', '', false);
  });

  it('opent een worktree als eigen tab', async () => {
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), agentWorktree('one')]));

    const root = await render();

    button(root, 'Open as tab')?.click();
    await vi.waitFor(() => expect(backend.openRepository).toHaveBeenCalledWith(agentWorktree('one').path));
  });

  it('maakt een agent-worktree en start Claude Code erin', async () => {
    const one = agentWorktree('login', { ahead: 0 });

    const root = await render();

    backend.worktrees.mockResolvedValue(worktreeList([worktree(), one]));
    button(root, 'New agent…')?.click();

    const input = await vi.waitFor(() => {
      const element = document.querySelector<HTMLInputElement>('#prompt-input');

      expect(element).not.toBeNull();

      return element as HTMLInputElement;
    });

    await vi.waitFor(() => expect(document.querySelector('.prompt p.dialog__hint')?.textContent).toContain('agent/<name> from main'));
    input.value = 'login';
    input.dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(button(document.querySelector('.prompt') as HTMLElement, 'Create')?.disabled).toBe(false));
    button(document.querySelector('.prompt') as HTMLElement, 'Create')?.click();

    await vi.waitFor(() => expect(backend.createWorktree).toHaveBeenCalledWith(REPOSITORY.root, 'login', ''));
    await vi.waitFor(() => expect(backend.startAgent).toHaveBeenCalledWith(REPOSITORY.root, one.path));
    await vi.waitFor(() => expect(root.querySelector('.notice')?.textContent).toContain('Started Claude Code in login.'));
  });

  it('merget een agent altijd met een merge-commit, na een waarschuwing over conflicten', async () => {
    const one = agentWorktree('one', { ahead: 2, behind: 1, conflicts: ['a.txt'] });

    backend.worktrees.mockResolvedValue(worktreeList([worktree(), one]));

    const root = await render();

    button(root, 'Merge into main…')?.click();
    await vi.waitFor(() => expect(document.querySelector('.confirm .dialog__title')?.textContent).toBe('Merge agent/one into main?'));
    expect(document.querySelector('.confirm .dialog__message')?.textContent).toContain('Git expects conflicts in a.txt');
    button(document.querySelector('.confirm') as HTMLElement, 'Merge')?.click();

    await vi.waitFor(() => expect(backend.merge).toHaveBeenCalledWith(REPOSITORY.root, 'agent/one', true));
  });

  it('haalt een worktree weg met zijn branch; ongecommit werk gaat naar de prullenbak', async () => {
    const one = agentWorktree('one', { changed: 2, ahead: 1 });

    backend.worktrees.mockResolvedValue(worktreeList([worktree(), one]));

    const root = await render();

    button(root, 'Remove…')?.click();
    await vi.waitFor(() => expect(document.querySelector('.remove__warning')?.textContent).toContain('It has 2 uncommitted files'));
    expect(document.querySelector('.remove .dialog__hint')?.textContent).toContain('agent/one has 1 commit that is not in main');
    button(document.querySelector('.remove') as HTMLElement, 'Remove')?.click();

    await vi.waitFor(() => expect(backend.removeWorktree).toHaveBeenCalledWith(REPOSITORY.root, one.path, { deleteBranch: true, force: true }));
    // De verwijderde branch meldt de undo-balk bovenaan, met Undo; de pagina zegt het niet nog eens.
    await vi.waitFor(() => expect(backend.worktrees).toHaveBeenCalledTimes(2));
    expect(root.querySelector('.notice')).toBeNull();
  });

  it('laat een worktree staan waar een agent in draait', async () => {
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), agentWorktree('one', { locked: true })]));

    const root = await render();

    expect(button(root, 'Remove…')?.disabled).toBe(true);
    expect(button(root, 'Remove…')?.title).toBe('An agent is still running in it');
    expect(button(root, 'Start Claude Code')?.disabled).toBe(true);
    expect(button(root, 'Open in Claude Desktop')?.disabled).toBe(true);
  });

  it('meldt het als Claude Code niet te vinden is', async () => {
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), agentWorktree('one')]));
    backend.startAgent.mockRejectedValue(new AppError('claude_not_found', ''));

    const root = await render();

    button(root, 'Start Claude Code')?.click();
    await vi.waitFor(() => expect(root.querySelector('.banner')?.textContent).toContain('Claude Code was not found'));
  });

  it('start Claude Code in het terminalpaneel van de app', async () => {
    const one = agentWorktree('one');

    backend.worktrees.mockResolvedValue(worktreeList([worktree(), one]));

    const root = await render();
    const terminals = TestBed.inject(TerminalStore);

    button(root, 'Start in app')?.click();

    await vi.waitFor(() => expect(backend.startAgentInApp).toHaveBeenCalledWith(REPOSITORY.root, one.path));
    await vi.waitFor(() => expect(terminals.terminals()).toHaveLength(1));
    expect(terminals.active()).toBe(terminals.terminals()[0].id);
    expect(terminals.open()).toBe(true);
    expect(backend.startAgent).not.toHaveBeenCalled();
  });

  it('opent een worktree in Claude Desktop, zonder terminal', async () => {
    const one = agentWorktree('one');

    backend.worktrees.mockResolvedValue(worktreeList([worktree(), one]));

    const root = await render();

    button(root, 'Open in Claude Desktop')?.click();

    await vi.waitFor(() => expect(backend.openInClaudeDesktop).toHaveBeenCalledWith(REPOSITORY.root, one.path));
    await vi.waitFor(() => expect(root.querySelector('.notice')?.textContent).toContain('Opened one in Claude Desktop.'));
    expect(backend.startAgent).not.toHaveBeenCalled();
  });

  it('meldt het als Claude Desktop niet te vinden is', async () => {
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), agentWorktree('one')]));
    backend.openInClaudeDesktop.mockRejectedValue(new AppError('claude_desktop_not_found', ''));

    const root = await render();

    button(root, 'Open in Claude Desktop')?.click();
    await vi.waitFor(() => expect(root.querySelector('.banner')?.textContent).toContain('Claude Desktop was not found'));
  });

  it('ruimt worktrees op waarvan de map weg is', async () => {
    const root = await render();

    expect(button(root, 'Prune')).toBeUndefined();

    backend.worktrees.mockResolvedValue(worktreeList([worktree(), agentWorktree('weg', { prunable: true })]));
    backend.emitRepositoryChanged(REPOSITORY.root);
    await vi.waitFor(() => expect(button(root, 'Prune')).toBeDefined());

    button(root, 'Prune')?.click();
    await vi.waitFor(() => expect(backend.pruneWorktrees).toHaveBeenCalledWith(REPOSITORY.root));
  });
});

describe('worktree-text', () => {
  it('geeft de status van een worktree', () => {
    expect(worktreeState(worktree())).toBeNull();
    expect(worktreeState(agentWorktree('a'))?.label).toBe('Idle');
    expect(worktreeState(agentWorktree('a', { locked: true }))?.label).toBe('Running');
    expect(worktreeState(worktree({ locked: true, lockReason: 'backup' }))).toEqual({ label: 'Locked', tone: 'muted', title: 'Locked: backup' });
    expect(worktreeState(agentWorktree('a', { prunable: true }))?.label).toBe('Folder missing');

    // Wat de agent meldt, gaat voor.
    const done = { state: AgentState.AgentDone, message: '', at: new Date() };

    expect(worktreeState(agentWorktree('a', { locked: true, status: done }))?.label).toBe('Done');
  });

  it('schrijft kort welke werkmap nu dezelfde bestanden verandert', () => {
    expect(editingText({ name: 'one', path: 'C:\\one', files: ['a.txt'] })).toBe('Same file as one right now');
    expect(editingText({ name: 'two', path: 'C:\\two', files: ['a.txt', 'b.txt', 'c.txt'] })).toBe('Same 3 files as two right now');
  });

  it('schrijft hoe ver een worktree voor en achter loopt', () => {
    expect(divergenceText(worktree())).toBe('');
    expect(divergenceText(worktree({ ahead: 2 }))).toBe('↑2');
    expect(divergenceText(worktree({ ahead: 1, behind: 3 }))).toBe('↑1 ↓3');
  });

  it('schrijft hoe lang geleden', () => {
    const now = new Date('2026-11-18T12:00:00Z');
    const before = (seconds: number): Date => new Date(now.getTime() - seconds * 1000);

    expect(timeAgo(before(20), now)).toBe('just now');
    expect(timeAgo(before(-5), now)).toBe('just now');
    expect(timeAgo(before(5 * 60), now)).toBe('5 min ago');
    expect(timeAgo(before(3 * 3600), now)).toBe('3 h ago');
    expect(timeAgo(before(24 * 3600), now)).toBe('1 day ago');
    expect(timeAgo(before(3 * 24 * 3600), now)).toBe('3 days ago');
  });
});
