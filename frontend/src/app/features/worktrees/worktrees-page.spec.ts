import { Clipboard } from '@angular/cdk/clipboard';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { TerminalStore } from '../../core/state/terminal-store';
import { AppError } from '../../core/wails/app-error';
import { AgentState, ChangeKind, QueueFinding, QueueSmell, QueueState, SmellKind } from '../../core/wails/backend';
import {
  agentWorktree,
  createFakeBackend,
  FakeBackend,
  mergeDossier,
  mergeQueueList,
  provideFakeBackend,
  queueItem,
  REPOSITORY,
  terminal,
  worktree,
  worktreeList,
} from '../../testing/fake-backend';
import { lastErrorText, lastSuccessText, successToasts } from '../../testing/toasts';
import { MergeQueue } from './merge-queue';
import { distroChoices, durationText, findingsText, queueState, smellLabel, smellLocation, smellsText, testText, wslLabel } from './merge-queue-text';
import { divergenceText, editingText, worktreeState } from './worktree-text';
import { WorktreesPage } from './worktrees-page';
import { timeAgo } from '../../shared/format';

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

  /** Een keuze in het open menu, op zijn label (de eerste regel, zonder uitleg). */
  function menuItem(label: string): Promise<HTMLButtonElement> {

    return vi.waitFor(() => {
      const found = [...document.querySelectorAll<HTMLButtonElement>('.cdk-overlay-container .menu__item')].find(
        (item) => {
          // Bij Checks staat de stand naast het label, in dezelfde regel.
          const first = item.querySelector('span');

          return (first?.firstElementChild ?? first)?.textContent?.trim() === label;
        },
      );

      expect(found).toBeDefined();

      return found as HTMLButtonElement;
    });
  }

  /** Opent een menu met de knop op tekst of aria-label, en geeft de keuze daarin. */
  async function fromMenu(root: HTMLElement, trigger: string, label: string): Promise<HTMLButtonElement> {

    const find = (): HTMLButtonElement | null => button(root, trigger) ?? root.querySelector<HTMLButtonElement>(`button[aria-label="${trigger}"]`);

    await vi.waitFor(() => expect(find()).not.toBeNull());
    find()?.click();

    return menuItem(label);
  }

  /** De knop Checks in de kop; zijn tekst hangt af van wat er aan staat. */
  function checks(root: HTMLElement): HTMLButtonElement | null {

    return root.querySelector<HTMLButtonElement>('.head button[title^="What the merge queue checks"]');
  }

  async function fromChecks(root: HTMLElement, label: string): Promise<HTMLButtonElement> {

    await vi.waitFor(() => expect(checks(root)).not.toBeNull());
    checks(root)?.click();

    return menuItem(label);
  }

  /** Opent een bord rond de agents, zoals de merge-wachtrij. */
  async function openBoard(root: HTMLElement, name: string): Promise<void> {

    const find = (): HTMLButtonElement | undefined =>
      [...root.querySelectorAll<HTMLButtonElement>('.boards__item')].find((item) => item.querySelector('.boards__name')?.textContent?.trim() === name);

    await vi.waitFor(() => expect(find()).toBeDefined());
    find()?.click();
  }

  it('legt uit wat een worktree is als er geen andere zijn', async () => {
    const root = await render();

    expect(texts(root, '.worktree__name')).toEqual(['demo']);
    expect(root.querySelector('.message')?.textContent).toContain('There are no other worktrees yet.');
    expect(root.querySelector('.head__title')?.textContent).toBe('1 worktree');
    expect(root.querySelector('.head__summary')?.textContent).toBe('compared with main');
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
          status: { state: AgentState.AgentWaiting, message: 'Approve the plan', options: [], plan: [], step: 0, checks: [], at: new Date(now.getTime() - 4 * 60_000) },
        }),
        agentWorktree('two', { locked: true, lockReason: 'claude agent two' }),
      ]),
    );

    const root = await render();

    // Wat van je vraagt eerst: de vraag van one, dan two die draait, dan de worktree van deze tab.
    expect(texts(root, '.section')).toEqual(['Needs you 1', 'Working 1', 'Other 1']);
    expect(texts(root, '.worktree__name')).toEqual(['one', 'two', 'demo']);
    expect(root.querySelector('.head__summary')?.textContent).toBe('1 needs you · 1 working · compared with main');

    const one = root.querySelectorAll<HTMLElement>('.pick')[0];

    expect(texts(one, '.worktree__line')).toEqual(['Approve the plan']);
    expect(texts(one, '.pick__when')).toEqual(['4 min ago']);
    expect(texts(one, '.chip')).toEqual(['Conflicts with two in 2 files']);
    expect(texts(root.querySelectorAll<HTMLElement>('.pick')[1], '.worktree__line')).toEqual(['Running · 1 commit']);
    expect(texts(root.querySelectorAll<HTMLElement>('.pick')[2], '.worktree__line')).toEqual(['main · this tab']);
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
    const one = [...root.querySelectorAll<HTMLElement>('.pick')].find((row) => row.querySelector('.worktree__name')?.textContent === 'one') as HTMLElement;

    // In de lijst één chip, met de rest in de title.
    expect(texts(one, '.chip')).toEqual(['Same file as demo right now +1']);
    expect(one.querySelector('.chip')?.getAttribute('title')).toBe('Same file as demo right now\nSame 2 files as two right now');

    // Het dossier van de gekozen agent noemt ze in het bewijs.
    await vi.waitFor(() => expect(texts(root, 'app-evidence-card .heading')).toContain('Your working copy edits the same files'));
    expect(texts(root, 'app-evidence-card .heading')).toContain('two edits the same files');
  });

  it('toont van de gekozen agent de conflicten, de bestanden en de diff', async () => {
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), agentWorktree('one', { conflicts: ['a.txt'], changed: 1 })]));
    backend.worktreeFiles.mockResolvedValue([{ path: 'src/a.txt', origPath: '', change: ChangeKind.ChangeModified, lines: null }]);

    const root = await render();

    await vi.waitFor(() => expect(root.querySelectorAll('.files__row')).toHaveLength(1));
    expect(texts(root, 'app-evidence-card .heading')).toContain('Conflicts with main');
    expect(root.querySelector('.decision__text')?.textContent).toBe('Merging into main would conflict in 1 file');
    expect(backend.worktreeDiff).toHaveBeenCalledWith(REPOSITORY.root, agentWorktree('one').path, 'src/a.txt', '', false);

    // De volledige diff heeft de lijst ernaast, en gaat weer terug naar de tijdlijn.
    expect(root.querySelector('nav.order')).toBeNull();
    button(root, 'Open full diff')?.click();
    await vi.waitFor(() => expect(root.querySelectorAll('nav.order .file')).toHaveLength(1));
    expect(root.querySelector('.files__count')?.textContent).toBe('1');
    expect(root.querySelector('.material__place')?.textContent).toBe('File 1 of 1');

    button(root, 'Back to timeline')?.click();
    await vi.waitFor(() => expect(root.querySelector('app-agent-timeline')).not.toBeNull());
  });

  it('toont in het dossier waarom een agent vast lijkt te zitten, en laat je dat wegklikken', async () => {
    const stuck = { kind: 'repeat', reason: 'The same step 5 times in a row: Read: README.md', since: new Date(2026, 11, 14, 17, 38) };

    backend.worktrees.mockResolvedValue(worktreeList([worktree(), agentWorktree('one', { stuck })]));

    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.stuck')).not.toBeNull());
    expect(root.querySelector('.stuck')?.textContent).toContain('Looks stuck. The same step 5 times in a row: Read: README.md');
    expect(texts(root, '.badge')).toContain('Looks stuck');

    button(root.querySelector('.stuck') as HTMLElement, 'Dismiss')?.click();
    await vi.waitFor(() => expect(backend.dismissStuck).toHaveBeenCalledWith(REPOSITORY.root, agentWorktree('one').path));
  });

  it('toont geen waarschuwing voor een agent die niet vast lijkt te zitten', async () => {
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), agentWorktree('one')]));

    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('app-dossier-layout')).not.toBeNull());
    expect(root.querySelector('.stuck')).toBeNull();
  });

  it('ververst de bestanden en het dossier als main de agent binnenkrijgt', async () => {
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), agentWorktree('one', { ahead: 2 })]));
    backend.worktreeFiles.mockResolvedValue([{ path: 'src/a.txt', origPath: '', change: ChangeKind.ChangeModified, lines: null }]);

    const root = await render();

    await vi.waitFor(() => expect(root.querySelectorAll('.files__row')).toHaveLength(1));
    await vi.waitFor(() => expect(root.textContent).toContain('2 commits · 2 files · +40 −3'));

    // De merge in main: de agent staat nog op dezelfde commit, alleen de basis schoof.
    backend.worktrees.mockResolvedValue({ ...worktreeList([worktree(), agentWorktree('one', { ahead: 0 })]), baseCommit: 'e'.repeat(40) });
    backend.worktreeFiles.mockResolvedValue([]);
    backend.mergeDossier.mockResolvedValue(mergeDossier('one', { commits: [], files: 0, insertions: 0, deletions: 0 }));
    backend.emitRepositoryChanged(REPOSITORY.root);

    await vi.waitFor(() => expect(root.querySelectorAll('.files__row')).toHaveLength(0));
    await vi.waitFor(() => expect(root.textContent).toContain('0 commits · 0 files · +0 −0'));
    expect(root.querySelector('.decision__text')?.textContent).toBe('No commits of its own yet');
  });

  it('opent een worktree als eigen tab', async () => {
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), agentWorktree('one')]));

    const root = await render();

    (await fromMenu(root, 'More actions', 'Open as tab')).click();
    await vi.waitFor(() => expect(backend.openRepository).toHaveBeenCalledWith(agentWorktree('one').path));
  });

  it('merget een agent altijd met een merge-commit, na het dossier en een waarschuwing over conflicten', async () => {
    const one = agentWorktree('one', { ahead: 2, behind: 1, conflicts: ['a.txt'] });

    backend.worktrees.mockResolvedValue(worktreeList([worktree(), one]));

    const root = await render();

    button(root, 'Merge into main…')?.click();
    await vi.waitFor(() => expect(document.querySelector('.dossier .dialog__title')?.textContent).toBe('Merge agent/one into main?'));
    expect(document.querySelector('.dossier .dialog__message')?.textContent).toContain('Git expects conflicts in a.txt');
    await vi.waitFor(() => expect(document.querySelector('.dossier__question')?.textContent).toBe('Add rate limiting to the login'));
    expect(backend.mergeDossier).toHaveBeenCalledWith(REPOSITORY.root, one.path);

    // Met een API-sleutel schrijft Claude het bericht uit het dossier; dat gaat mee in de merge-commit.
    await vi.waitFor(() => expect(backend.suggestMergeMessage).toHaveBeenCalledWith(REPOSITORY.root, one.path));
    await vi.waitFor(() => expect((document.querySelector('.dossier textarea') as HTMLTextAreaElement).value).toContain('Suggested by Claude.'));
    button(document.querySelector('.dossier') as HTMLElement, 'Merge into main')?.click();
    await vi.waitFor(() => expect(backend.mergeWithMessage).toHaveBeenCalledWith(REPOSITORY.root, 'agent/one', expect.stringContaining('Suggested by Claude.')));
    expect(backend.merge).not.toHaveBeenCalled();
  });

  it('haalt een worktree weg met zijn branch; ongecommit werk gaat naar de prullenbak', async () => {
    const one = agentWorktree('one', { changed: 2, ahead: 1 });

    backend.worktrees.mockResolvedValue(worktreeList([worktree(), one]));

    const root = await render();

    (await fromMenu(root, 'More actions', 'Remove…')).click();
    await vi.waitFor(() => expect(document.querySelector('.remove__warning')?.textContent).toContain('It has 2 uncommitted files'));
    expect(document.querySelector('.remove .dialog__hint')?.textContent).toContain('agent/one has 1 commit that is not in main');
    button(document.querySelector('.remove') as HTMLElement, 'Remove')?.click();

    await vi.waitFor(() => expect(backend.removeWorktree).toHaveBeenCalledWith(REPOSITORY.root, one.path, { deleteBranch: true, force: true, forceBranch: true, unlock: false }));
    // De verwijderde branch meldt het undo-aanbod rechtsonder, met Undo; de pagina zegt het niet nog eens.
    await vi.waitFor(() => expect(backend.worktrees).toHaveBeenCalledTimes(2));
    expect(successToasts()).toEqual([]);
  });

  it('haalt een vergrendelde worktree geforceerd weg: de agent stopt eerst', async () => {
    const reason = 'Claude Code, started by Git Client MX (pid 29388, 2026-12-25T16:02:42Z)';
    const one = agentWorktree('one', { locked: true, lockReason: reason });

    backend.worktrees.mockResolvedValue(worktreeList([worktree(), one]));

    const root = await render();

    await vi.waitFor(() => expect(button(root, 'Continue in Claude Code')?.disabled).toBe(true));
    (await fromMenu(root, 'More actions', 'Force remove…')).click();
    await vi.waitFor(() => expect(document.querySelector('.remove .dialog__title')?.textContent).toContain('Force remove the worktree one?'));
    expect(document.querySelector('.remove__warning')?.textContent).toContain(reason);
    button(document.querySelector('.remove') as HTMLElement, 'Stop agent and remove')?.click();

    await vi.waitFor(() => expect(backend.removeWorktree).toHaveBeenCalledWith(REPOSITORY.root, one.path, { deleteBranch: true, force: false, forceBranch: true, unlock: true }));
  });

  it('verplaatst een worktree naar de gekozen map', async () => {
    const one = agentWorktree('one');

    backend.worktrees.mockResolvedValue(worktreeList([worktree(), one]));

    const root = await render();

    (await fromMenu(root, 'More actions', 'Move…')).click();

    const input = () => document.querySelector<HTMLTextAreaElement | HTMLInputElement>('app-prompt-dialog .field__input');

    await vi.waitFor(() => expect(input()?.value).toBe(one.path));

    const field = input();

    if (field !== null) {
      field.value = 'C:/elders/one';
      field.dispatchEvent(new Event('input'));
    }

    await vi.waitFor(() => expect(button(document.querySelector('app-prompt-dialog') as HTMLElement, 'Move')?.disabled).toBe(false));
    button(document.querySelector('app-prompt-dialog') as HTMLElement, 'Move')?.click();

    await vi.waitFor(() => expect(backend.moveWorktree).toHaveBeenCalledWith(REPOSITORY.root, one.path, 'C:/elders/one'));
  });

  it('opent het review-dossier van een agent met eigen commits, en niet zonder', async () => {
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), agentWorktree('one')]));

    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.decision a[href*="/dossiers/review"]')?.textContent?.trim()).toBe('Review'));
    expect(decodeURIComponent(root.querySelector('.decision a[href*="/dossiers/review"]')?.getAttribute('href') ?? '')).toBe(`/dossiers/review?worktree=${agentWorktree('one').path}`);

    backend.worktrees.mockResolvedValue(worktreeList([worktree(), agentWorktree('one', { ahead: 0 })]));
    backend.emitWorktreeStatus(agentWorktree('one').path);

    await vi.waitFor(() => expect(root.querySelector('.decision a[href*="/dossiers/review"]')).toBeNull());
  });

  it('laat een worktree staan waar een agent in draait', async () => {
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), agentWorktree('one', { locked: true })]));

    const root = await render();

    // Claude Code starten kan niet: de knop van de beslissing staat uit.
    await vi.waitFor(() => expect(button(root, 'Continue in Claude Code')?.disabled).toBe(true));

    const remove = await fromMenu(root, 'More actions', 'Remove…');

    expect(remove.disabled).toBe(true);
    expect(remove.querySelector('.menu__hint')?.textContent).toBe('An agent is still running in it');
  });

  it('meldt het als Claude Code niet te vinden is', async () => {
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), agentWorktree('one')]));
    backend.startAgent.mockRejectedValue(new AppError('claude_not_found', ''));

    const root = await render();

    (await fromMenu(root, 'Continue in Claude Code', 'Start Claude Code')).click();
    await vi.waitFor(() => expect(lastErrorText()).toContain('Claude Code was not found'));
  });

  it('noemt bij een agent van een ander programma dat programma, ook als het niet te vinden is', async () => {
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), agentWorktree('one', { cli: 'vibe', agentModel: 'mistral-medium' })]));
    backend.startAgent.mockRejectedValue(new AppError('agent_not_found', 'Mistral Vibe (vibe)'));

    const root = await render();

    (await fromMenu(root, 'Continue in Mistral Vibe', 'Start Mistral Vibe')).click();
    await vi.waitFor(() => expect(lastErrorText()).toContain('Mistral Vibe (vibe) was not found'));
  });

  it('start Claude Code in het terminalpaneel van de app', async () => {
    const one = agentWorktree('one');

    backend.worktrees.mockResolvedValue(worktreeList([worktree(), one]));

    const root = await render();
    const terminals = TestBed.inject(TerminalStore);

    (await fromMenu(root, 'Continue in Claude Code', 'Start in app')).click();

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

    (await fromMenu(root, 'Continue in Claude Code', 'Open in Claude Desktop')).click();

    await vi.waitFor(() => expect(backend.openInClaudeDesktop).toHaveBeenCalledWith(REPOSITORY.root, one.path));
    await vi.waitFor(() => expect(lastSuccessText()).toContain('Opened one in Claude Desktop.'));
    expect(backend.startAgent).not.toHaveBeenCalled();
  });

  it('meldt het als Claude Desktop niet te vinden is', async () => {
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), agentWorktree('one')]));
    backend.openInClaudeDesktop.mockRejectedValue(new AppError('claude_desktop_not_found', ''));

    const root = await render();

    (await fromMenu(root, 'Continue in Claude Code', 'Open in Claude Desktop')).click();
    await vi.waitFor(() => expect(lastErrorText()).toContain('Claude Desktop was not found'));
  });

  it('zegt dat een item op het nachtvenster wacht en laat het toch nu testen', async () => {
    const one = agentWorktree('one', { ahead: 1 });

    backend.worktrees.mockResolvedValue(worktreeList([worktree(), one]));
    backend.mergeQueue.mockResolvedValue(
      mergeQueueList([queueItem('one', { state: QueueState.QueueWaiting, waitsUntil: '23:00' })], 'task test', 0, { nightOnly: true }),
    );

    const root = await render();

    await openBoard(root, 'Merge queue');
    await vi.waitFor(() => expect(texts(root, '.card__name')).toEqual(['one']));
    expect(root.querySelector('.card')?.textContent).toContain('Waits until 23:00');
    expect(checks(root)?.textContent).toContain('night only');

    button(root, 'Test now')?.click();
    await vi.waitFor(() => expect(backend.testNow).toHaveBeenCalledWith(REPOSITORY.root, one.path));
  });

  it('toont de merge-wachtrij met per branch zijn stand, en merget wat klaar is na een vraag', async () => {
    const one = agentWorktree('one', { ahead: 1 });
    const two = agentWorktree('two', { ahead: 2 });

    backend.worktrees.mockResolvedValue(worktreeList([worktree(), one, two]));
    backend.mergeQueue.mockResolvedValue(
      mergeQueueList(
        [
          queueItem('one', {
            test: { command: 'task test', passed: true, exitCode: 0, timedOut: false, output: 'ok', checkoutMs: 0, durationMs: 72_000, wsl: false, distro: '', quick: false },
            review: { summary: 'Adds a retry.', findings: [{ severity: 'warning', file: 'sync.go', line: 12, message: 'Leftover debug print.' }], smells: [] },
          }),
          queueItem('two', {
            state: QueueState.QueueFailed,
            test: { command: 'task test', passed: false, exitCode: 1, timedOut: false, output: 'FAIL TestX', checkoutMs: 0, durationMs: 5_000, wsl: false, distro: '', quick: false },
          }),
        ],
        'task test',
      ),
    );

    const root = await render();

    await openBoard(root, 'Merge queue');
    await vi.waitFor(() => expect(texts(root, '.card__name')).toEqual(['one', 'two']));
    // Eerst het oordeel: wat klaar is met wat er te bekijken is, wat faalde met waarom.
    expect(texts(root, '.card__title')).toEqual(['Ready to merge · 1 thing to look at', 'Tests failed']);
    // Checks zegt wat er aan staat; het commando zelf staat in het menu.
    expect(checks(root)?.textContent?.trim()).toBe('Checks: tests only');

    const [ready, failed] = [...root.querySelectorAll<HTMLElement>('.card')];

    // Eén regel per controle; wat Claude zwaar vond staat er meteen onder.
    expect(texts(ready, '.check__name')).toEqual(['Trial merge', 'Tests', 'Lowered the bar?', 'AI review']);
    expect(texts(ready, '.check--tests .check__outcome')).toEqual(['Passed in 1 min 12 s · task test']);
    expect(texts(ready, '.check--review .check__outcome')).toEqual(['Adds a retry. · 1 warning']);
    expect(texts(ready, 'app-queue-finding .finding')).toEqual(['sync.go:12 Leftover debug print.']);
    expect(ready.querySelector('.detail--smells')).toBeNull();
    expect(texts(failed, '.check--tests .check__outcome')).toEqual(['Failed after 5 s (exit code 1) · task test']);
    expect(button(failed, 'Merge into main')).toBeUndefined();

    // Bij een mislukte test staan de foutregels er meteen; de hele uitvoer, met het commando, op verzoek.
    expect(failed.querySelector('.output')?.textContent?.trim()).toBe('FAIL TestX');
    button(failed, 'Full output')?.click();
    await vi.waitFor(() => expect(failed.querySelector('.card__output')?.textContent).toBe('$ task test\nFAIL TestX'));

    // In de lijst staat ook waar elke branch in de rij is: wat faalde vraagt je, wat klaar is staat bij Ready.
    expect(texts(root, '.worktree__line')).toContain('Tests failed in the merge queue');
    expect(texts(root, '.worktree__line')).toContain('Tested · 1 commit');
    expect(texts(root, '.boards__hint')[0]).toBe('1 failed');

    // Opnieuw, en weghalen.
    button(failed, 'Retry')?.click();
    await vi.waitFor(() => expect(backend.retryMerge).toHaveBeenCalledWith(REPOSITORY.root, two.path));
    (await fromMenu(failed, 'More for two', 'Remove')).click();
    await vi.waitFor(() => expect(backend.dequeueMerge).toHaveBeenCalledWith(REPOSITORY.root, two.path));

    // Mergen toont eerst het dossier, en zet dan de geteste proef-merge in main.
    button(ready, 'Merge into main')?.click();
    await vi.waitFor(() => expect(document.querySelector('.dossier .dialog__title')?.textContent).toBe('Merge agent/one into main?'));
    expect(document.querySelector('.dossier .dialog__message')?.textContent).toContain('exactly as it was tested');
    expect(document.querySelector('.dossier .dialog__message')?.textContent).not.toContain('lowered the bar');
    await vi.waitFor(() => expect(document.querySelector('.dossier textarea')).not.toBeNull());
    button(document.querySelector('.dossier') as HTMLElement, 'Merge into main')?.click();
    await vi.waitFor(() => expect(backend.landMerge).toHaveBeenCalledWith(REPOSITORY.root, one.path));
    expect(backend.merge).not.toHaveBeenCalled();
    expect(backend.setMergeMessage).not.toHaveBeenCalled();
  });

  it('laat op een testende kaart de verstreken tijd oplopen', async () => {
    const startedAt = new Date(Date.now() - 72_000);

    backend.mergeQueue.mockResolvedValue(
      mergeQueueList(
        [queueItem('one', { state: QueueState.QueueTesting, startedAt }), queueItem('two', { state: QueueState.QueueWaiting }), queueItem('three', { state: QueueState.QueueReady })],
        'task test',
      ),
    );

    const root = await render();

    await openBoard(root, 'Merge queue');
    await vi.waitFor(() => expect(texts(root, '.card__name')).toEqual(['one', 'two', 'three']));
    expect(root.querySelectorAll('.check').length).toBeGreaterThan(0);

    // Alleen de testende kaart heeft een klok, en die loopt door zonder dat de rij verandert.
    expect(texts(root, '.card__elapsed')).toHaveLength(1);
    expect(texts(root, '.card__elapsed')[0]).toMatch(/^1:1\d$/);

    const first = texts(root, '.card__elapsed')[0];
    // Alleen de klok tikt: de kaarten zelf (hun controles, foutregels en bevindingen) worden niet elke seconde opnieuw uitgerekend.
    const checked = vi.spyOn(MergeQueue.prototype as unknown as { isOpen: () => boolean }, 'isOpen');

    await vi.waitFor(() => expect(texts(root, '.card__elapsed')[0]).not.toBe(first), { timeout: 3000 });

    const second = texts(root, '.card__elapsed')[0];

    await vi.waitFor(() => expect(texts(root, '.card__elapsed')[0]).not.toBe(second), { timeout: 3000 });

    const calls = checked.mock.calls.length;

    checked.mockRestore();
    expect(calls).toBe(0);
  });

  it('laat Merge dicht op de kaart van een branch die op een voorganger is getest', async () => {

    const first = agentWorktree('one', { ahead: 1 });
    const second = agentWorktree('two', { ahead: 1 });

    backend.worktrees.mockResolvedValue(worktreeList([worktree(), first, second]));
    backend.mergeQueue.mockResolvedValue(
      mergeQueueList([queueItem('one'), queueItem('two', { behind: ['agent/one'] })], 'task test', 0, { speculativeDepth: 2 }),
    );

    const root = await render();

    await openBoard(root, 'Merge queue');
    await vi.waitFor(() => expect(texts(root, '.card__name')).toEqual(['one', 'two']));

    const [ahead, behind] = Array.from(root.querySelectorAll<HTMLElement>('.card'));

    expect(button(ahead, 'Merge into main')?.disabled).toBe(false);
    expect(button(behind, 'Merge into main')?.disabled).toBe(true);
    expect(button(behind, 'Merge into main')?.title).toContain('can land after agent/one');
    expect(root.querySelector('.queue__hint')?.textContent).toContain('testing 2 branches at a time');
  });

  it('waarschuwt in het dossier voor een test van de tegenspeler en merget dan bewust met landAnyway', async () => {
    const one = agentWorktree('one', { ahead: 1 });
    const item = queueItem('one', { adversary: { blocking: true, proposal: 'adversary/one', files: ['lib_test.go'] } });

    backend.worktrees.mockResolvedValue(worktreeList([worktree(), one]));
    backend.mergeQueue.mockResolvedValue(mergeQueueList([item], 'task test'));
    backend.mergeDossier.mockResolvedValue(mergeDossier('one', { queue: item, message: item.message }));

    const root = await render();

    await openBoard(root, 'Merge queue');
    await vi.waitFor(() => expect(texts(root, '.card__name')).toEqual(['one']));
    button(root.querySelector('.card') as HTMLElement, 'Merge into main')?.click();
    await vi.waitFor(() => expect(document.querySelector('.dossier textarea')).not.toBeNull());

    const message = document.querySelector('.dossier .dialog__message')?.textContent ?? '';

    expect(message).toContain('An adversary found a test that fails on this branch (saved on branch adversary/one)');
    expect(message).toContain('confirming merges the branch anyway');

    button(document.querySelector('.dossier') as HTMLElement, 'Merge into main')?.click();

    await vi.waitFor(() => expect(backend.landMergeAnyway).toHaveBeenCalledWith(REPOSITORY.root, one.path));
    expect(backend.landMerge).not.toHaveBeenCalled();
  });

  it('merget gewoon met Land als de tegenspeler niets hield', async () => {
    const one = agentWorktree('one', { ahead: 1 });
    const item = queueItem('one');

    backend.worktrees.mockResolvedValue(worktreeList([worktree(), one]));
    backend.mergeQueue.mockResolvedValue(mergeQueueList([item], 'task test'));
    backend.mergeDossier.mockResolvedValue(mergeDossier('one', { queue: item, message: item.message }));

    const root = await render();

    await openBoard(root, 'Merge queue');
    await vi.waitFor(() => expect(texts(root, '.card__name')).toEqual(['one']));
    button(root.querySelector('.card') as HTMLElement, 'Merge into main')?.click();
    await vi.waitFor(() => expect(document.querySelector('.dossier textarea')).not.toBeNull());

    expect(document.querySelector('.dossier .dialog__message')?.textContent).not.toContain('adversary');

    button(document.querySelector('.dossier') as HTMLElement, 'Merge into main')?.click();

    await vi.waitFor(() => expect(backend.landMerge).toHaveBeenCalledWith(REPOSITORY.root, one.path));
    expect(backend.landMergeAnyway).not.toHaveBeenCalled();
  });

  it('maakt in de wachtrij een nieuwe proef-merge als het bericht verandert, in plaats van te mergen', async () => {
    const one = agentWorktree('one', { ahead: 1 });
    const item = queueItem('one');

    backend.worktrees.mockResolvedValue(worktreeList([worktree(), one]));
    backend.mergeQueue.mockResolvedValue(mergeQueueList([item], 'task test'));
    backend.mergeDossier.mockResolvedValue(mergeDossier('one', { queue: item, message: item.message }));

    const root = await render();

    await openBoard(root, 'Merge queue');
    await vi.waitFor(() => expect(texts(root, '.card__name')).toEqual(['one']));
    button(root.querySelector('.card') as HTMLElement, 'Merge into main')?.click();
    await vi.waitFor(() => expect(document.querySelector('.dossier textarea')).not.toBeNull());

    const field = document.querySelector('.dossier textarea') as HTMLTextAreaElement;

    field.value = 'Merge branch \'agent/one\': in my own words';
    field.dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(button(document.querySelector('.dossier') as HTMLElement, 'Retest with this message')).toBeDefined());
    button(document.querySelector('.dossier') as HTMLElement, 'Retest with this message')?.click();

    await vi.waitFor(() => expect(backend.setMergeMessage).toHaveBeenCalledWith(REPOSITORY.root, item.path, "Merge branch 'agent/one': in my own words"));
    expect(backend.landMerge).not.toHaveBeenCalled();
  });

  it('stuurt wat de wachtrij vond naar de agent: in zijn terminal in de app, anders via het klembord', async () => {
    const one = agentWorktree('one', { ahead: 1 });
    const two = agentWorktree('two', { ahead: 1 });

    backend.worktrees.mockResolvedValue(worktreeList([worktree(), one, two]));
    backend.mergeQueue.mockResolvedValue(
      mergeQueueList([
        queueItem('one'),
        queueItem('two', { state: QueueState.QueueConflict, conflicts: ['a.txt'], feedback: 'Merge main into your branch.' }),
      ]),
    );

    const root = await render();
    const terminals = TestBed.inject(TerminalStore);
    const copy = vi.spyOn(TestBed.inject(Clipboard), 'copy').mockReturnValue(true);

    await openBoard(root, 'Merge queue');
    await vi.waitFor(() => expect(texts(root, '.card__name')).toEqual(['one', 'two']));

    const [ready, conflict] = [...root.querySelectorAll<HTMLElement>('.card')];

    // Alleen waar iets te herstellen is.
    expect(button(ready, 'Send to agent')).toBeUndefined();

    // De agent draait in de app: Go zet de opdracht in zijn terminal, en het paneel toont die.
    terminals.add(terminal({ id: 'terminal-2', title: 'two', path: two.path }));
    terminals.add(terminal({ id: 'terminal-3', title: 'three' }));
    backend.sendQueueFeedback.mockResolvedValueOnce({ sent: true, terminal: 'terminal-2', prompt: 'Merge main into your branch.' });
    button(conflict, 'Send to agent')?.click();
    await vi.waitFor(() => expect(lastSuccessText()).toContain('Sent what the merge queue found to Claude Code in two.'));
    expect(backend.sendQueueFeedback).toHaveBeenCalledWith(REPOSITORY.root, two.path);
    expect(terminals.active()).toBe('terminal-2');
    expect(copy).not.toHaveBeenCalled();

    // Claude Code nam hem niet aan, omdat hij iets vraagt: dan op het klembord.
    terminals.select('terminal-3');
    backend.sendQueueFeedback.mockResolvedValueOnce({ sent: false, terminal: 'terminal-2', prompt: 'Merge main into your branch.' });
    button(conflict, 'Send to agent')?.click();
    await vi.waitFor(() => expect(lastSuccessText()).toContain('Claude Code in two did not take the request'));
    expect(copy).toHaveBeenLastCalledWith('Merge main into your branch.');
    expect(terminals.active()).toBe('terminal-2');

    // De agent draait elders: alleen het klembord, en de MCP-tool.
    backend.sendQueueFeedback.mockResolvedValueOnce({ sent: false, terminal: '', prompt: 'Merge main into your branch.' });
    button(conflict, 'Send to agent')?.click();
    await vi.waitFor(() => expect(lastSuccessText()).toContain('Copied the request for two'));
    expect(lastSuccessText()).toContain('get_queue_feedback');
    expect(copy).toHaveBeenCalledTimes(2);

    // Intussen opnieuw getest: dan zegt de app waarom er niets ging.
    backend.sendQueueFeedback.mockRejectedValueOnce(new AppError('no_queue_feedback', 'agent/two'));
    button(conflict, 'Send to agent')?.click();
    await vi.waitFor(() => expect(lastErrorText()).toContain('nothing (left) for the agent to fix'));
  });

  it('toont op de kaart waar de agent de lat lager legde, en noemt het bij Merge zonder het tegen te houden', async () => {
    const one = agentWorktree('one', { ahead: 1 });
    const smell = (kind: SmellKind, file: string, line: number, pattern: string, text: string): QueueSmell => ({ kind, file, line, pattern, text });
    // Per smell zijn onderdelen: soort, plek, patroon en regel. Angular haalt de witruimte ertussen weg.
    const smellParts = (card: HTMLElement): string[] => [...card.querySelectorAll('app-queue-smell .smell')]
      .map((line) => [...line.children].map((part) => part.textContent?.trim()).join(' | '));

    backend.worktrees.mockResolvedValue(worktreeList([worktree(), one]));
    backend.mergeQueue.mockResolvedValue(
      mergeQueueList([
        queueItem('one', {
          test: { command: 'task test', passed: true, exitCode: 0, timedOut: false, output: 'ok', checkoutMs: 0, durationMs: 2_000, wsl: false, distro: '', quick: false },
          // In de volgorde van de backend: de zwaarste soort eerst.
          smells: [
            smell(SmellKind.SmellSkippedTest, 'internal/b_test.go', 7, 't.Skip', 't.Skip("later")'),
            smell(SmellKind.SmellSkippedTest, 'src/app.spec.ts', 12, 'it.skip', "it.skip('works', () => {"),
            smell(SmellKind.SmellRemovedTest, 'internal/sync_test.go', 0, '', ''),
            smell(SmellKind.SmellSuppressed, 'internal/a.go', 3, '//nolint', '_ = f.Close() //nolint:errcheck'),
            smell(SmellKind.SmellEmptyCatch, 'src/a.ts', 40, 'catch {}', '} catch (e) {}'),
            smell(SmellKind.SmellLoosenedConfig, 'phpstan.neon', 2, 'level 8 → 5', 'level: 5'),
            smell(SmellKind.SmellLintConfig, '.golangci.yml', 0, '+0 −1', ''),
          ],
        }),
      ]),
    );

    const root = await render();

    await openBoard(root, 'Merge queue');
    await vi.waitFor(() => expect(texts(root, '.card__name')).toEqual(['one']));

    const card = root.querySelector<HTMLElement>('.card') as HTMLElement;

    // Een samenvatting per soort, en de eerste vijf met waar ze staan.
    expect(texts(card, '.check--smells .check__outcome')).toEqual([
      '2 skipped tests, 1 removed test file, 1 suppressed warning, 1 swallowed error, 1 loosened config, 1 changed lint config',
    ]);
    expect(smellParts(card)).toEqual([
      'Skipped test | internal/b_test.go:7 | t.Skip | t.Skip("later")',
      "Skipped test | src/app.spec.ts:12 | it.skip | it.skip('works', () => {",
      'Removed test file | internal/sync_test.go',
      'Suppressed warning | internal/a.go:3 | //nolint | _ = f.Close() //nolint:errcheck',
      'Swallowed error | src/a.ts:40 | catch {} | } catch (e) {}',
    ]);

    // De rest op verzoek, en weer terug.
    button(card, 'Show all 7')?.click();
    await vi.waitFor(() => expect(card.querySelectorAll('app-queue-smell .smell').length).toBe(7));
    expect(smellParts(card).slice(5)).toEqual(['Loosened config | phpstan.neon:2 | level 8 → 5 | level: 5', 'Changed lint config | .golangci.yml | +0 −1']);
    button(card, 'Show fewer')?.click();
    await vi.waitFor(() => expect(card.querySelectorAll('app-queue-smell .smell').length).toBe(5));

    // Ze houden de merge niet tegen: de kaart is klaar, en het dossier noemt ze bovenaan.
    expect(texts(card, '.card__title')).toEqual(['Ready to merge · 1 thing to look at']);
    button(card, 'Merge into main')?.click();
    await vi.waitFor(() => expect(document.querySelector('.dossier .dialog__title')?.textContent).toBe('Merge agent/one into main?'));
    expect(document.querySelector('.dossier .dialog__message')?.textContent).toContain(
      'The agent may have lowered the bar: 2 skipped tests, 1 removed test file, 1 suppressed warning, 1 swallowed error, 1 loosened config, 1 changed lint config. '
        + 'Check them below before you merge.',
    );
    await vi.waitFor(() => expect(document.querySelector('.dossier textarea')).not.toBeNull());
    button(document.querySelector('.dossier') as HTMLElement, 'Merge into main')?.click();
    await vi.waitFor(() => expect(backend.landMerge).toHaveBeenCalledWith(REPOSITORY.root, one.path));
  });

  describe('het aanbod om in WSL te testen', () => {

    /** Een agent klaar voor de wachtrij, met een testcommando, op Windows met WSL. */
    async function queueOne(
      environment: Partial<{ wsl: boolean; distro: string; declined: boolean }> = {},
      distributions: string[] = ['Ubuntu-24.04'],
    ): Promise<void> {

      const one = agentWorktree('one', { ahead: 1 });

      backend.worktrees.mockResolvedValue(worktreeList([worktree(), one]));
      backend.mergeQueue.mockResolvedValue(
        mergeQueueList([], 'go test ./...', 0, { wslSupported: true, testEnvironment: { wsl: false, distro: '', declined: false, ...environment } }),
      );
      backend.wslDistributions.mockResolvedValue(distributions);

      const root = await render();

      await vi.waitFor(() => expect(button(root, 'Add to merge queue')).toBeDefined());
      button(root, 'Add to merge queue')?.click();
    }

    function offer(): Promise<HTMLElement> {

      return vi.waitFor(() => {
        const dialog = document.querySelector<HTMLElement>('.confirm');

        expect(dialog?.textContent ?? '').toContain('Run tests in WSL (faster)?');

        return dialog as HTMLElement;
      });
    }

    it('zet WSL aan bij Ja, en zet de branch daarna pas in de rij', async () => {
      await queueOne();
      button(await offer(), 'Run in WSL')?.click();

      await vi.waitFor(() => expect(backend.setTestEnvironment).toHaveBeenCalledWith(REPOSITORY.root, { wsl: true, distro: '', declined: false }));
      await vi.waitFor(() => expect(backend.enqueueMerge).toHaveBeenCalled());
    });

    it('onthoudt een Nee, en stapt nooit zelf over', async () => {
      await queueOne();
      button(await offer(), 'Cancel')?.click();

      await vi.waitFor(() => expect(backend.setTestEnvironment).toHaveBeenCalledWith(REPOSITORY.root, { wsl: false, distro: '', declined: true }));
      await vi.waitFor(() => expect(backend.enqueueMerge).toHaveBeenCalled());
    });

    async function expectNoOffer(environment: Partial<{ wsl: boolean; declined: boolean }>, distributions: string[]): Promise<void> {

      await queueOne(environment, distributions);
      await vi.waitFor(() => expect(backend.enqueueMerge).toHaveBeenCalled());

      expect(document.querySelector('.confirm')).toBeNull();
      expect(backend.setTestEnvironment).not.toHaveBeenCalled();
    }

    it('komt niet terug na een Nee', () => expectNoOffer({ declined: true }, ['Ubuntu-24.04']));

    it('komt niet als WSL al aan staat', () => expectNoOffer({ wsl: true }, ['Ubuntu-24.04']));

    it('komt niet als WSL geen distributie heeft', () => expectNoOffer({}, []));
  });

  it('zet een agent in de merge-wachtrij, en bewaart het testcommando', async () => {
    const one = agentWorktree('one', { ahead: 1 });

    backend.worktrees.mockResolvedValue(worktreeList([worktree(), one]));

    const root = await render();

    // Zonder iets in de rij staat er geen wachtrij; Checks zegt dat er niets aan staat.
    expect(root.querySelector('app-merge-queue')).toBeNull();
    expect(checks(root)?.textContent?.trim()).toBe('Checks: off');

    // Het bewijs zegt dat er nog niets getest is, met de knop erbij.
    await vi.waitFor(() => expect(button(root, 'Add to merge queue')).toBeDefined());
    button(root, 'Add to merge queue')?.click();
    await vi.waitFor(() => expect(backend.enqueueMerge).toHaveBeenCalledWith(REPOSITORY.root, one.path));

    (await fromChecks(root, 'Tests')).click();

    const input = await vi.waitFor(() => {
      const element = document.querySelector<HTMLTextAreaElement>('#prompt-input');

      expect(element).not.toBeNull();

      return element as HTMLTextAreaElement;
    });

    await vi.waitFor(() => expect(document.querySelector('.prompt p.dialog__hint')?.textContent).toContain('fresh checkout of every trial merge'));
    // Een commando is vaak lang: een breed venster met een veld dat over regels doorloopt.
    expect(input.tagName).toBe('TEXTAREA');
    expect(document.querySelector('.prompt')?.classList).toContain('dialog--wide');
    // Een geplakt regeleinde wordt een spatie: het blijft één commando.
    input.value = '  npm ci &&\r\nnpm test  ';
    input.dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(button(document.querySelector('.prompt') as HTMLElement, 'Save')?.disabled).toBe(false));
    button(document.querySelector('.prompt') as HTMLElement, 'Save')?.click();
    await vi.waitFor(() => expect(backend.setTestCommand).toHaveBeenCalledWith(REPOSITORY.root, 'npm ci && npm test'));

    // Leeg opslaan wist het commando weer, zoals de hint belooft.
    await vi.waitFor(() => expect(document.querySelector('.prompt')).toBeNull());
    (await fromChecks(root, 'Tests')).click();

    const again = await vi.waitFor(() => {
      const element = document.querySelector<HTMLTextAreaElement>('#prompt-input');

      expect(element).not.toBeNull();

      return element as HTMLTextAreaElement;
    });

    again.value = '   ';
    again.dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(button(document.querySelector('.prompt') as HTMLElement, 'Save')?.disabled).toBe(false));
    button(document.querySelector('.prompt') as HTMLElement, 'Save')?.click();
    await vi.waitFor(() => expect(backend.setTestCommand).toHaveBeenLastCalledWith(REPOSITORY.root, ''));
  });

  it('laat de wachtrij een fout vanzelf aan de agent doorgeven, een beperkt aantal keren', async () => {
    const root = await render();

    (await fromChecks(root, 'Auto-send to the agent')).click();

    // Het veld stelt twee pogingen voor.
    const input = await vi.waitFor(() => {
      const element = document.querySelector<HTMLInputElement>('#prompt-input');

      expect(element).not.toBeNull();

      return element as HTMLInputElement;
    });

    expect(input.value).toBe('2');

    // Geen getal: niets bewaard.
    input.value = 'often';
    input.dispatchEvent(new Event('input'));
    button(document.querySelector('.prompt') as HTMLElement, 'Save')?.click();
    await vi.waitFor(() => expect(document.querySelector('.prompt')).toBeNull());
    expect(backend.setAutoFeedback).not.toHaveBeenCalled();

    (await fromChecks(root, 'Auto-send to the agent')).click();

    const again = await vi.waitFor(() => {
      const element = document.querySelector<HTMLInputElement>('#prompt-input');

      expect(element).not.toBeNull();

      return element as HTMLInputElement;
    });

    again.value = ' 3 ';
    again.dispatchEvent(new Event('input'));
    button(document.querySelector('.prompt') as HTMLElement, 'Save')?.click();
    await vi.waitFor(() => expect(backend.setAutoFeedback).toHaveBeenCalledWith(REPOSITORY.root, 3));
  });

  it('toont op de kaart hoe vaak de wachtrij de opdracht vanzelf gaf', async () => {
    const one = agentWorktree('one');

    backend.worktrees.mockResolvedValue(worktreeList([worktree(), one]));
    backend.mergeQueue.mockResolvedValue(
      mergeQueueList([queueItem('one', { state: QueueState.QueueFailed, autoSent: 2 })], 'task test', 2),
    );

    const root = await render();

    await openBoard(root, 'Merge queue');
    await vi.waitFor(() => expect(root.querySelector('.card')?.textContent).toContain('Sent to the agent automatically: 2 of 2'));
    expect(root.querySelector('.card')?.textContent).toContain('the rest is up to you');
    expect(checks(root)?.textContent?.trim()).toBe('Checks: tests, auto-send');
  });

  it('biedt geen pull request aan bij een forge die de app niet kent', async () => {
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), agentWorktree('one')]));

    const root = await render();

    await vi.waitFor(() => expect(backend.pullRequestSupport).toHaveBeenCalled());
    expect(root.textContent).not.toContain('request…');
  });

  it('vraagt titel en basis, pusht en opent de pagina op de forge', async () => {
    const one = agentWorktree('one');

    backend.pullRequestSupport.mockResolvedValue({ supported: true, name: 'merge request', host: 'gitlab.com', hasToken: true });
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), one]));
    backend.mergeDossier.mockResolvedValue(mergeDossier('one', { message: "Merge branch 'agent/one': Add rate limiting\n\nWhy:\n- flaky" }));
    backend.createPullRequest.mockResolvedValue({ url: 'https://gitlab.com/g/r/-/merge_requests/9', number: 9, name: 'merge request', existing: false, warnings: [] });

    const root = await render();

    (await fromMenu(root, 'More actions', 'Create merge request…')).click();

    const title = await vi.waitFor(() => {
      const element = document.querySelector<HTMLInputElement>('#pr-title');

      expect(element).not.toBeNull();

      return element as HTMLInputElement;
    });

    expect(title.value).toBe('Add rate limiting');
    expect(document.querySelector<HTMLInputElement>('#pr-base')?.value).toBe('main');
    expect(document.querySelector<HTMLTextAreaElement>('#pr-body')?.value).toBe('Why:\n- flaky');

    button(document.querySelector('.dialog') as HTMLElement, 'Push and create')?.click();
    await vi.waitFor(() =>
      expect(backend.createPullRequest).toHaveBeenCalledWith(REPOSITORY.root, {
        branch: 'agent/one',
        base: 'main',
        title: 'Add rate limiting',
        body: 'Why:\n- flaky',
        draft: false,
        labels: [],
        reviewers: [],
      }),
    );
    await vi.waitFor(() => expect(backend.openUrl).toHaveBeenCalledWith('https://gitlab.com/g/r/-/merge_requests/9'));
  });

  it('stuurt concept, labels en reviewers mee, en meldt wat de forge niet aannam', async () => {
    const one = agentWorktree('one');

    backend.pullRequestSupport.mockResolvedValue({ supported: true, name: 'pull request', host: 'github.com', hasToken: true });
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), one]));
    backend.mergeDossier.mockResolvedValue(mergeDossier('one', { message: "Merge branch 'agent/one': Add rate limiting" }));
    backend.createPullRequest.mockResolvedValue({
      url: 'https://github.com/o/r/pull/4',
      number: 4,
      name: 'pull request',
      existing: false,
      warnings: ['Could not find the label urgent.'],
    });

    const root = await render();

    (await fromMenu(root, 'More actions', 'Create pull request…')).click();
    await vi.waitFor(() => expect(document.querySelector<HTMLInputElement>('#pr-title')?.value).toBe('Add rate limiting'));

    document.querySelector<HTMLInputElement>('.dialog input[type="checkbox"]')?.click();
    const labels = document.querySelector<HTMLInputElement>('#pr-labels');
    const reviewers = document.querySelector<HTMLInputElement>('#pr-reviewers');

    expect(labels).not.toBeNull();
    expect(reviewers).not.toBeNull();

    if (labels && reviewers) {
      labels.value = 'bug, urgent,,';
      labels.dispatchEvent(new Event('input'));
      reviewers.value = ' jan ,piet';
      reviewers.dispatchEvent(new Event('input'));
    }

    button(document.querySelector('.dialog') as HTMLElement, 'Push and create')?.click();

    await vi.waitFor(() =>
      expect(backend.createPullRequest).toHaveBeenCalledWith(
        REPOSITORY.root,
        expect.objectContaining({ draft: true, labels: ['bug', 'urgent'], reviewers: ['jan', 'piet'] }),
      ),
    );
    await vi.waitFor(() => expect(lastSuccessText()).toContain('Could not find the label urgent.'));
  });

  it('opent de bestaande request als de forge er al een heeft', async () => {
    const one = agentWorktree('one');

    backend.pullRequestSupport.mockResolvedValue({ supported: true, name: 'pull request', host: 'github.com', hasToken: true });
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), one]));
    backend.mergeDossier.mockResolvedValue(mergeDossier('one', { message: "Merge branch 'agent/one': Add rate limiting" }));
    backend.createPullRequest.mockResolvedValue({ url: 'https://github.com/o/r/pull/4', number: 4, name: 'pull request', existing: true, warnings: [] });

    const root = await render();

    (await fromMenu(root, 'More actions', 'Create pull request…')).click();
    await vi.waitFor(() => expect(document.querySelector<HTMLInputElement>('#pr-title')?.value).toBe('Add rate limiting'));
    button(document.querySelector('.dialog') as HTMLElement, 'Push and create')?.click();

    await vi.waitFor(() => expect(lastSuccessText()).toContain('Opened the existing pull request #4 for agent/one'));
    expect(backend.openUrl).toHaveBeenCalledWith('https://github.com/o/r/pull/4');
  });

  it('geeft de log van de falende CI aan de agent, en zet hem anders op het klembord', async () => {
    const one = agentWorktree('one');

    backend.pullRequestSupport.mockResolvedValue({ supported: true, name: 'pull request', host: 'github.com', hasToken: true });
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), one]));
    backend.sendCiFailure.mockResolvedValue({ sent: true, terminal: 't1', prompt: 'Git Client MX CI: ...' });

    const root = await render();

    (await fromMenu(root, 'More actions', 'Fix CI failure')).click();

    await vi.waitFor(() => expect(backend.sendCiFailure).toHaveBeenCalledWith(REPOSITORY.root, one.path));
    await vi.waitFor(() => expect(lastSuccessText()).toContain('Sent the failed CI job of agent/one to Claude Code in one'));
  });

  it('zegt in gewone woorden dat er geen falende CI is', async () => {
    const one = agentWorktree('one');

    backend.pullRequestSupport.mockResolvedValue({ supported: true, name: 'pull request', host: 'github.com', hasToken: true });
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), one]));
    backend.sendCiFailure.mockRejectedValue(new AppError('no_ci_failure', ''));

    const root = await render();

    (await fromMenu(root, 'More actions', 'Fix CI failure')).click();

    await vi.waitFor(() => expect(lastErrorText()).toContain('reports no failed CI job'));
  });

  it('toont waarom de request niet gemaakt werd', async () => {
    const one = agentWorktree('one');

    backend.pullRequestSupport.mockResolvedValue({ supported: true, name: 'pull request', host: 'github.com', hasToken: false });
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), one]));
    backend.createPullRequest.mockRejectedValue(new AppError('forge_no_token', ''));

    const root = await render();

    (await fromMenu(root, 'More actions', 'Create pull request…')).click();
    await vi.waitFor(() => expect(document.querySelector('#pr-title')).not.toBeNull());
    button(document.querySelector('.dialog') as HTMLElement, 'Push and create')?.click();

    await vi.waitFor(() => expect(lastErrorText()).toContain('no login for this forge'));
    expect(backend.openUrl).not.toHaveBeenCalled();
  });

  it('stelt een testcommando voor uit de projectbestanden, maar alleen als er nog geen is', async () => {
    backend.suggestTestCommand.mockResolvedValue({ command: 'composer install && composer test', from: ['composer.json', 'package.json'] });

    const root = await render();

    (await fromChecks(root, 'Tests')).click();

    // Het voorstel staat in het veld, met waar het vandaan komt; opslaan doet de gebruiker zelf.
    await vi.waitFor(() => expect(document.querySelector<HTMLTextAreaElement>('#prompt-input')?.value).toBe('composer install && composer test'));
    expect(document.querySelector('.prompt p.dialog__hint')?.textContent).toContain('Suggested from composer.json and package.json');
    expect(backend.setTestCommand).not.toHaveBeenCalled();
    button(document.querySelector('.prompt') as HTMLElement, 'Save')?.click();
    await vi.waitFor(() => expect(backend.setTestCommand).toHaveBeenCalledWith(REPOSITORY.root, 'composer install && composer test'));
  });

  it('vult een bestaand testcommando in, zonder voorstel', async () => {
    backend.mergeQueue.mockResolvedValue(mergeQueueList([], 'task test'));

    const root = await render();

    await vi.waitFor(() => expect(checks(root)?.textContent?.trim()).toBe('Checks: tests only'));
    (await fromChecks(root, 'Tests')).click();

    await vi.waitFor(() => expect(document.querySelector<HTMLTextAreaElement>('#prompt-input')?.value).toBe('task test'));
    expect(document.querySelector('.prompt p.dialog__hint')?.textContent).not.toContain('Suggested');
    expect(backend.suggestTestCommand).not.toHaveBeenCalled();
    // Buiten Windows is er geen keuze voor WSL, en de app vraagt er ook niet naar.
    expect(document.querySelector('.prompt input[type="checkbox"]')).toBeNull();
    expect(document.querySelector('#prompt-select')).toBeNull();
    expect(document.querySelector('.prompt p.dialog__hint')?.textContent).not.toContain('WSL');
    expect(backend.wslDistributions).not.toHaveBeenCalled();
  });

  /** De invoerdialoog, zodra zijn keuzelijst er staat. */
  function wslDialog(): Promise<HTMLElement> {

    return vi.waitFor(() => {
      const dialog = document.querySelector<HTMLElement>('.prompt');

      // ?? null: zonder dialoog is het undefined, en dat is voor not.toBeNull() goed.
      expect(dialog?.querySelector('#prompt-select') ?? null).not.toBeNull();

      return dialog as HTMLElement;
    });
  }

  it('laat het testcommando op Windows in WSL draaien, met een keuze voor de distributie', async () => {
    backend.mergeQueue.mockResolvedValue(mergeQueueList([], 'go test ./...', 0, { wslSupported: true }));
    backend.wslDistributions.mockResolvedValue(['Ubuntu-24.04', 'Debian']);

    const root = await render();

    await vi.waitFor(() => expect(checks(root)?.textContent?.trim()).toBe('Checks: tests only'));
    (await fromChecks(root, 'Tests')).click();

    const dialog = await wslDialog();
    const select = dialog.querySelector<HTMLSelectElement>('#prompt-select') as HTMLSelectElement;
    const checkbox = dialog.querySelector<HTMLInputElement>('input[type="checkbox"]') as HTMLInputElement;

    // Uit: dan is de distributie niet te kiezen.
    expect(checkbox.checked).toBe(false);
    expect(select.disabled).toBe(true);
    expect([...select.options].map((option) => option.textContent?.trim())).toEqual(['Default distribution', 'Ubuntu-24.04', 'Debian']);
    expect(dialog.querySelector('p.dialog__hint')?.textContent).toContain('With Run in WSL it runs on Linux instead of in cmd.exe');

    checkbox.click();
    await vi.waitFor(() => expect(select.disabled).toBe(false));
    select.value = 'Ubuntu-24.04';
    select.dispatchEvent(new Event('change'));
    button(dialog, 'Save')?.click();

    // Eerst waar het draait, dan het commando.
    await vi.waitFor(() => expect(backend.setTestCommand).toHaveBeenCalledWith(REPOSITORY.root, 'go test ./...'));
    expect(backend.setTestEnvironment).toHaveBeenCalledWith(REPOSITORY.root, { wsl: true, distro: 'Ubuntu-24.04', declined: false });
    expect(backend.setTestEnvironment.mock.invocationCallOrder[0]).toBeLessThan(backend.setTestCommand.mock.invocationCallOrder[0]);
  });

  it('zegt in Checks en op de kaart dat de tests in WSL draaien, ook als WSL er nu niet is', async () => {
    const environment = { wsl: true, distro: 'Ubuntu-22.04', declined: false };

    backend.mergeQueue.mockResolvedValue(
      mergeQueueList(
        [queueItem('one', { test: { command: 'go test ./...', passed: true, exitCode: 0, timedOut: false, output: 'ok', checkoutMs: 0, durationMs: 3_000, quick: false, ...environment } })],
        'go test ./...',
        0,
        { wslSupported: true, testEnvironment: environment },
      ),
    );
    backend.wslDistributions.mockRejectedValue(new AppError('unsupported', 'WSL is not installed: wsl.exe was not found'));

    const root = await render();

    await openBoard(root, 'Merge queue');
    await vi.waitFor(() => expect(root.querySelector('.card')?.textContent).toContain('· WSL (Ubuntu-22.04)'));

    const tests = await fromChecks(root, 'Tests');

    expect(tests.querySelector('.checks__value')?.textContent?.trim()).toBe('go test ./... · WSL (Ubuntu-22.04)');
    tests.click();

    // De gekozen distributie blijft staan, ook al is hij er niet; de hint zegt waarom WSL ontbreekt.
    const dialog = await wslDialog();
    const select = dialog.querySelector<HTMLSelectElement>('#prompt-select') as HTMLSelectElement;
    const checkbox = dialog.querySelector<HTMLInputElement>('input[type="checkbox"]') as HTMLInputElement;

    await vi.waitFor(() => expect(select.value).toBe('Ubuntu-22.04'));
    expect(checkbox.checked).toBe(true);
    expect(select.selectedOptions[0]?.textContent?.trim()).toBe('Ubuntu-22.04 (not installed)');
    expect(dialog.querySelector('p.dialog__hint')?.textContent).toContain('WSL is not available now: WSL is not installed: wsl.exe was not found.');

    // Terug naar cmd.exe: de distributie gaat mee weg.
    checkbox.click();
    await vi.waitFor(() => expect(select.disabled).toBe(true));
    button(dialog, 'Save')?.click();
    await vi.waitFor(() => expect(backend.setTestEnvironment).toHaveBeenCalledWith(REPOSITORY.root, { wsl: false, distro: '', declined: false }));
  });

  it('laat een branch zonder eigen commits, of die al in de rij staat, niet in de rij zetten', async () => {
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), agentWorktree('one', { ahead: 0 })]));

    const root = await render();

    // Geen knop in het bewijs, en in ⋯ staat hij uit.
    expect(button(root, 'Add to merge queue')).toBeUndefined();
    expect((await fromMenu(root, 'More actions', 'Add to merge queue')).disabled).toBe(true);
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

describe('merge-queue-text', () => {
  it('schrijft een duur kort', () => {
    expect(durationText(850)).toBe('850 ms');
    expect(durationText(12_400)).toBe('12 s');
    expect(durationText(180_000)).toBe('3 min');
    expect(durationText(185_000)).toBe('3 min 5 s');
  });

  it('vat de uitslag van de tests samen', () => {
    const test = { command: 'x', passed: true, exitCode: 0, timedOut: false, output: '', checkoutMs: 0, durationMs: 2_000, wsl: false, distro: '', quick: false };

    expect(testText(test)).toBe('Tests passed in 2 s');
    expect(testText({ ...test, passed: false, exitCode: 2 })).toBe('Tests failed (exit code 2)');
    expect(testText({ ...test, passed: false, exitCode: -1, timedOut: true, durationMs: 1_200_000 })).toBe('Tests stopped after 20 min');
    expect(testText({ ...test, passed: false, exitCode: -1 })).toBe('Tests could not run');
  });

  it('zegt waar de tests draaiden, en welke distributies er te kiezen zijn', () => {
    expect(wslLabel({ wsl: false, distro: 'Ubuntu-24.04' })).toBe('');
    expect(wslLabel({ wsl: true, distro: '' })).toBe('WSL');
    expect(wslLabel({ wsl: true, distro: 'Ubuntu-24.04' })).toBe('WSL (Ubuntu-24.04)');

    expect(distroChoices(['Ubuntu-24.04', 'Debian'], 'Debian').map((choice) => choice.value)).toEqual(['', 'Ubuntu-24.04', 'Debian']);
    expect(distroChoices([], '')).toEqual([{ value: '', label: 'Default distribution' }]);
    expect(distroChoices(['Debian'], 'Ubuntu-22.04').at(-1)).toEqual({ value: 'Ubuntu-22.04', label: 'Ubuntu-22.04 (not installed)' });
  });

  it('telt de bevindingen van Claude per zwaarte', () => {
    const finding = (severity: string): QueueFinding => ({ severity, file: '', line: 0, message: '' });

    expect(findingsText({ summary: '', findings: [], smells: [] })).toBe('');
    expect(findingsText({ summary: '', findings: [finding('info'), finding('error'), finding('error'), finding('warning')], smells: [] })).toBe('2 errors, 1 warning, 1 note');
  });

  it('telt de smells per soort, en zegt wat en waar ze zijn', () => {
    const smell = (kind: SmellKind, line = 0): QueueSmell => ({ kind, file: 'a_test.go', line, pattern: '', text: '' });

    expect(smellsText([])).toBe('');
    expect(smellsText([smell(SmellKind.SmellSnapshot), smell(SmellKind.SmellSkippedTest), smell(SmellKind.SmellSnapshot), smell(SmellKind.SmellBaseline)])).toBe(
      '1 skipped test, 1 baseline entry, 2 updated snapshots',
    );
    // Een soort die de frontend nog niet kent, telt toch mee.
    expect(smellsText([smell('nieuw' as SmellKind)])).toBe('1 other sign');
    expect(smellLabel(smell(SmellKind.SmellEmptyCatch))).toBe('Swallowed error');
    expect(smellLocation(smell(SmellKind.SmellSkippedTest, 4))).toBe('a_test.go:4');
    expect(smellLocation(smell(SmellKind.SmellRemovedTest))).toBe('a_test.go');
  });

  it('geeft elke stand een label', () => {
    expect(queueState(queueItem('one', { state: QueueState.QueueTesting })).label).toBe('Testing…');
    expect(queueState(queueItem('one', { state: QueueState.QueueConflict })).tone).toBe('danger');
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
    const done = { state: AgentState.AgentDone, message: '', options: [], plan: [], step: 0, checks: [], at: new Date() };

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
