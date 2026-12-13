import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { TerminalStore } from '../../core/state/terminal-store';
import { AppError } from '../../core/wails/app-error';
import { QueueState, RoundSource, SmellKind, WorktreeInfo, WorktreeList } from '../../core/wails/backend';
import {
  agentWorktree,
  attemptGroup,
  createFakeBackend,
  FakeBackend,
  mergeQueueList,
  noRound,
  promptLibrary,
  provideFakeBackend,
  queueItem,
  REPOSITORY,
  worktree,
  worktreeList,
} from '../../testing/fake-backend';
import { lastErrorText, lastErrorToast, lastSuccessText } from '../../testing/toasts';
import { attemptDuration, attemptReview, attemptSmells, attemptTests, firstLine, statText } from './attempt-text';
import { agentNameError, taskError } from './agent-rules';
import { ASK_FIRST } from './ask-first';
import { WorktreesPage } from './worktrees-page';

describe('Best-of-N in de cockpit', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    localStorage.removeItem('agent-ask-first');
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

    return [...scope.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.replace(/\s+/g, ' ').trim() === label);
  }

  function choose(select: HTMLSelectElement | undefined, value: string): void {

    if (select === undefined) {
      throw new Error('select ontbreekt');
    }

    select.value = value;
    select.dispatchEvent(new Event('change'));
  }

  function texts(scope: ParentNode, selector: string): string[] {

    return [...scope.querySelectorAll(selector)].map((element) => element.textContent?.replace(/\s+/g, ' ').trim() ?? '');
  }

  /** De teksten in de kolom van poging `index` van de vergelijking, van boven naar onder. */
  function column(root: HTMLElement, index: number): string[] {

    return [...root.querySelectorAll('.compare tbody tr')].map((row) => row.querySelectorAll('td')[index]?.textContent?.replace(/\s+/g, ' ').trim() ?? '');
  }

  /** De worktrees met een groep pogingen erin. */
  function listWith(worktrees: WorktreeInfo[], group: ReturnType<typeof attemptGroup>['group']): WorktreeList {

    return { ...worktreeList(worktrees), groups: [group] };
  }

  /** De knop van de groep in de lijst: kiest de vergelijking. */
  function groupButton(root: HTMLElement): HTMLButtonElement {

    return root.querySelector('.group > .pick') as HTMLButtonElement;
  }

  /** Opent New agent… en geeft het formulier. */
  async function openDialog(root: HTMLElement): Promise<HTMLFormElement> {

    button(root, 'New agent…')?.click();

    return vi.waitFor(() => {
      const form = document.querySelector<HTMLFormElement>('form.new-agent');

      // Pas na de eerste change detection staan de teksten erin.
      expect(button(form as HTMLFormElement, 'Create agent')).toBeDefined();

      return form as HTMLFormElement;
    });
  }

  function type(field: HTMLInputElement | HTMLTextAreaElement, value: string): void {

    field.value = value;
    field.dispatchEvent(new Event('input'));
  }

  /** Het veld voor de naam: na `agent/`. */
  function nameField(form: HTMLFormElement): HTMLInputElement {

    return form.querySelector('#new-agent-name') as HTMLInputElement;
  }

  /** De schakelaar 1 | 2 | 3. */
  function attemptOptions(form: HTMLFormElement): HTMLButtonElement[] {

    return [...form.querySelectorAll<HTMLButtonElement>('.new-agent__attempts [role="radio"]')];
  }

  /** Vult de dialoog in: naam, opdracht, aantal pogingen en waar Claude Code start; zonder start blijft de standaard staan. */
  async function fill(form: HTMLFormElement, name: string, task: string, attempts: number, start?: 'terminal' | 'app' | 'none'): Promise<void> {

    type(nameField(form), name);
    type(form.querySelector('textarea') as HTMLTextAreaElement, task);
    attemptOptions(form)[attempts - 1]?.click();

    if (start !== undefined) {
      form.querySelector<HTMLInputElement>(`input[name="new-agent-start"][value="${start}"]`)?.click();
    }

    await vi.waitFor(() => expect(button(form, attempts === 1 ? 'Create agent' : `Create ${attempts} agents`)?.disabled).toBe(false));
  }

  describe('de dialoog New agent', () => {
    it('vraagt naam, opdracht, pogingen en waar Claude Code start, en zegt welke branches er komen', async () => {
      const root = await render();
      const form = await openDialog(root);

      expect(form.querySelector('.dialog__title')?.textContent).toBe('New agent');
      expect(form.querySelector('.new-agent__sub')?.textContent).toBe('Claude Code works on its own branch from main; your working folder stays as it is.');
      expect(form.querySelector('.new-agent__issue')).toBeNull();
      expect(form.querySelector('.new-agent__prefix')?.textContent).toBe('agent/');
      expect(button(form, 'Create agent')?.disabled).toBe(true);
      expect(attemptOptions(form).map((option) => option.textContent?.trim())).toEqual(['1', '2', '3']);
      expect(attemptOptions(form)[0]?.getAttribute('aria-checked')).toBe('true');
      expect(texts(form, '.new-agent__start-title')).toEqual(['In the app default', 'In a terminal window', 'Do not start it']);
      expect(texts(form, '.new-agent__start-line')).toEqual(['In the terminal panel, next to the cockpit', 'Its own window, outside the app', 'Only the branch and the worktree']);
      expect(form.textContent).not.toContain('Best of');

      await fill(form, 'fix', 'Fix the parser', 3, 'terminal');

      expect(attemptOptions(form)[2]?.getAttribute('aria-checked')).toBe('true');
      expect(form.querySelector('.new-agent__best')?.textContent).toBe('Best of 3: side by side in the cockpit, keep the best');
      expect(form.querySelector('.new-agent__summary')?.textContent).toBe('Creates agent/fix-1 to agent/fix-3 from main. Each one starts on the same task.');

      attemptOptions(form)[0]?.click();
      await vi.waitFor(() => expect(form.querySelector('.new-agent__summary')?.textContent).toBe('Creates agent/fix from main, in .claude/worktrees/fix.'));
    });

    it('start Claude Code standaard in de app', async () => {
      const login = agentWorktree('login', { ahead: 0 });
      const root = await render();

      backend.worktrees.mockResolvedValue(worktreeList([worktree(), login]));

      const form = await openDialog(root);

      expect(form.querySelector<HTMLInputElement>('input[name="new-agent-start"][value="app"]')?.checked).toBe(true);
      expect(form.querySelector('.new-agent__start--on .new-agent__start-title')?.textContent?.trim()).toBe('In the app default');

      await fill(form, 'login', 'Fix the login form', 1);
      button(form, 'Create agent')?.click();

      // "Ask me questions first" staat standaard aan: de vraag gaat achter wat Claude Code krijgt, niet achter wat bewaard wordt.
      await vi.waitFor(() => expect(backend.startTaskInApp).toHaveBeenCalledWith(REPOSITORY.root, login.path, `Fix the login form\n\n${ASK_FIRST}`));
      expect(backend.createAgents).toHaveBeenCalledWith(REPOSITORY.root, expect.objectContaining({ task: 'Fix the login form' }));
      expect(backend.startTask).not.toHaveBeenCalled();
    });

    it('geeft Claude Code de kale opdracht als je "Ask me questions first" uitzet', async () => {
      const login = agentWorktree('login', { ahead: 0 });
      const root = await render();

      backend.worktrees.mockResolvedValue(worktreeList([worktree(), login]));

      const form = await openDialog(root);

      await fill(form, 'login', 'Fix the login form', 1);
      form.querySelector<HTMLInputElement>('.new-agent__ask input')?.click();
      button(form, 'Create agent')?.click();

      await vi.waitFor(() => expect(backend.startTaskInApp).toHaveBeenCalledWith(REPOSITORY.root, login.path, 'Fix the login form'));
    });

    it('bevestigt met Ctrl+Enter in de opdracht', async () => {
      const root = await render();
      const form = await openDialog(root);

      await fill(form, 'fix', 'Fix the parser', 1, 'none');
      form.querySelector('textarea')?.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', ctrlKey: true }));

      await vi.waitFor(() => expect(backend.createAgents).toHaveBeenCalledWith(REPOSITORY.root, { name: 'fix', base: '', attempts: 1, task: 'Fix the parser', label: '' }));
    });

    it('houdt een ongeldige naam of een opdracht van één woord tegen', async () => {
      const root = await render();
      const form = await openDialog(root);

      type(nameField(form), 'a b');
      await vi.waitFor(() => expect(texts(form, '.dialog__error')).toEqual(['Use letters, digits, "-" and "_", starting with a letter or digit.']));
      expect(button(form, 'Create agent')?.disabled).toBe(true);

      type(nameField(form), 'fix');
      type(form.querySelector('textarea') as HTMLTextAreaElement, 'update');
      await vi.waitFor(() => expect(texts(form, '.dialog__error')).toEqual(['Describe the task in more than one word.']));
      expect(button(form, 'Create agent')?.disabled).toBe(true);

      button(form, 'Cancel')?.click();
      await vi.waitFor(() => expect(document.querySelector('form.new-agent')).toBeNull());
      expect(backend.createAgents).not.toHaveBeenCalled();
    });

    it('geeft het label door en toont een suggestie met de aantallen, alleen bij een label met genoeg gegevens', async () => {
      backend.promptLibrary.mockResolvedValue(promptLibrary([], { suggestions: [{ label: 'migration', model: 'opus', clean: 4, finished: 5 }] }));

      const root = await render();
      const form = await openDialog(root);
      const pressed = (): string[] => texts(form, '.new-agent__chip[aria-pressed="true"]');

      expect(texts(form, '.new-agent__chip')).toEqual(['refactor', 'test', 'ui', 'migration', 'bugfix', 'docs', '+ your own']);
      expect(pressed()).toEqual([]);

      // Eén soort tegelijk; nog eens klikken zet hem uit.
      button(form, 'refactor')?.click();
      await vi.waitFor(() => expect(pressed()).toEqual(['refactor']));
      expect(form.textContent).not.toContain('landed without a repair round');
      button(form, 'migration')?.click();
      await vi.waitFor(() => expect(pressed()).toEqual(['migration']));
      expect(form.textContent).toContain('For migration, opus landed without a repair round in 4 of 5.');
      button(form, 'migration')?.click();
      await vi.waitFor(() => expect(pressed()).toEqual([]));
      expect(form.textContent).not.toContain('landed without a repair round');

      // Een eigen soort: een veldje in plaats van de knop; na Enter staat hij als chip naast de andere.
      button(form, '+ your own')?.click();
      await vi.waitFor(() => expect(form.querySelector('.new-agent__own')).not.toBeNull());

      const own = form.querySelector('.new-agent__own') as HTMLInputElement;

      await vi.waitFor(() => expect(document.activeElement).toBe(own));
      type(own, ' Data Fix ');
      own.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', cancelable: true }));
      await vi.waitFor(() => expect(pressed()).toEqual(['data fix']));
      expect(button(form, '+ your own')).toBeDefined();

      // Een eigen soort die al een chip is, zet die chip aan.
      button(form, '+ your own')?.click();
      await vi.waitFor(() => expect(form.querySelector('.new-agent__own')).not.toBeNull());
      type(form.querySelector('.new-agent__own') as HTMLInputElement, ' Migration ');
      await vi.waitFor(() => expect(form.textContent).toContain('For migration, opus landed without a repair round in 4 of 5.'));
      expect(pressed()).toEqual(['migration']);

      await fill(form, 'move', 'Move the users table', 1, 'none');
      button(form, 'Create agent')?.click();
      await vi.waitFor(() => expect(backend.createAgents).toHaveBeenCalledWith(REPOSITORY.root, { name: 'move', base: '', attempts: 1, task: 'Move the users table', label: 'migration' }));
    });

    it('maakt één agent en start Claude Code met de opdracht als los argument', async () => {
      const login = agentWorktree('login', { ahead: 0 });
      const task = 'Fix the login & run "the tests" | 100%\nthen commit';
      const root = await render();

      backend.worktrees.mockResolvedValue(worktreeList([worktree(), login]));
      await fill(await openDialog(root), 'login', task, 1, 'terminal');
      button(document.querySelector('form.new-agent') as HTMLElement, 'Create agent')?.click();

      await vi.waitFor(() => expect(backend.createAgents).toHaveBeenCalledWith(REPOSITORY.root, { name: 'login', base: '', attempts: 1, task, label: '' }));
      await vi.waitFor(() => expect(backend.startTask).toHaveBeenCalledWith(REPOSITORY.root, login.path, `${task}\n\n${ASK_FIRST}`));
      expect(backend.startAgent).not.toHaveBeenCalled();
      await vi.waitFor(() => expect(lastSuccessText()).toContain('Started Claude Code in login.'));
    });

    it('start Claude Code zonder opdracht zoals voorheen, of helemaal niet', async () => {
      const login = agentWorktree('login', { ahead: 0 });
      const root = await render();

      backend.worktrees.mockResolvedValue(worktreeList([worktree(), login]));
      await fill(await openDialog(root), 'login', '', 1, 'terminal');
      button(document.querySelector('form.new-agent') as HTMLElement, 'Create agent')?.click();
      await vi.waitFor(() => expect(backend.startAgent).toHaveBeenCalledWith(REPOSITORY.root, login.path));
      expect(backend.startTask).not.toHaveBeenCalled();

      await fill(await openDialog(root), 'other', 'Do something else', 1, 'none');
      button(document.querySelector('form.new-agent') as HTMLElement, 'Create agent')?.click();
      await vi.waitFor(() => expect(backend.createAgents).toHaveBeenCalledTimes(2));
      expect(backend.startTask).not.toHaveBeenCalled();
      expect(backend.startAgent).toHaveBeenCalledTimes(1);
    });

    it('maakt drie pogingen, start ze in de app en zet ze naast elkaar', async () => {
      const { group, worktrees } = attemptGroup('fix', 3, [{ ahead: 0, stat: null }, { ahead: 0, stat: null }, { ahead: 0, stat: null }]);
      const root = await render();

      backend.worktrees.mockResolvedValue(listWith([worktree(), ...worktrees], group));
      await fill(await openDialog(root), 'fix', 'Fix the parser', 3, 'app');
      button(document.querySelector('form.new-agent') as HTMLElement, 'Create 3 agents')?.click();

      await vi.waitFor(() => expect(backend.createAgents).toHaveBeenCalledWith(REPOSITORY.root, { name: 'fix', base: '', attempts: 3, task: 'Fix the parser', label: '' }));
      await vi.waitFor(() => expect(backend.startTaskInApp).toHaveBeenCalledTimes(3));
      expect(backend.startTaskInApp.mock.calls.map((call) => call[1])).toEqual(worktrees.map((attempt) => attempt.path));
      expect(TestBed.inject(TerminalStore).terminals().map((terminal) => terminal.path)).toEqual(worktrees.map((attempt) => attempt.path));

      // De groep is gekozen: rechts staan de pogingen naast elkaar.
      await vi.waitFor(() => expect(texts(root, '.attempt__name')).toEqual(['fix-1', 'fix-2', 'fix-3']));
      expect(lastSuccessText()).toContain('Started Claude Code in fix-1, fix-2 and fix-3, in the terminal panel.');
    });

    it('stopt bij de eerste poging waarin Claude Code niet start', async () => {
      const { group, worktrees } = attemptGroup('fix', 2);
      const root = await render();

      backend.worktrees.mockResolvedValue(listWith([worktree(), ...worktrees], group));
      backend.startTask.mockRejectedValueOnce(new AppError('claude_script', 'claude.cmd'));
      await fill(await openDialog(root), 'fix', 'Fix the parser', 2, 'terminal');
      button(document.querySelector('form.new-agent') as HTMLElement, 'Create 2 agents')?.click();

      await vi.waitFor(() => expect(lastErrorText()).toContain('installed as a script'));
      expect(backend.startTask).toHaveBeenCalledTimes(1);
    });
  });

  describe('de groep pogingen', () => {
    it('zet de pogingen onder hun opdracht in de lijst', async () => {
      const { group, worktrees } = attemptGroup('fix', 3);

      backend.worktrees.mockResolvedValue(listWith([worktree(), ...worktrees.slice(0, 1), agentWorktree('other'), ...worktrees.slice(1)], group));

      const root = await render();

      // De opdracht staat op de plek van zijn eerste poging, met de pogingen eronder.
      expect(texts(root, '.worktree__name')).toEqual(['fix', 'attempt 1', 'attempt 2', 'attempt 3', 'other', 'demo']);
      expect(root.querySelectorAll('.pick--child')).toHaveLength(3);
      expect(texts(root, '.group .chip')).toEqual(['3 attempts']);
      expect(texts(root, '.group .worktree__line')).toEqual(['Do fix']);
    });

    it('zet twee pogingen naast elkaar met git range-diff', async () => {
      const { group, worktrees } = attemptGroup('fix', 3, [{ ahead: 1 }, { ahead: 1 }, { ahead: 0 }]);

      backend.worktrees.mockResolvedValue(listWith([worktree(), ...worktrees], group));
      backend.compareTips.mockResolvedValue(noRound({
        found: true,
        old: 'a'.repeat(40),
        new: 'b'.repeat(40),
        output: '1:  aaaaaaa ! 1:  bbbbbbb one\n    @@ Metadata\n    +new\n',
        changed: 1,
        matched: true,
        source: RoundSource.RoundFromTips,
      }));

      const root = await render();

      groupButton(root).click();
      await vi.waitFor(() => expect(root.querySelectorAll('.attempt')).toHaveLength(3));

      const compare = button(root, 'Compare');
      const [left, right] = [...root.querySelectorAll<HTMLSelectElement>('.range__select')];

      // Zonder twee verschillende pogingen is er niets te vergelijken.
      expect(compare?.disabled).toBe(true);
      choose(left, worktrees[0]?.path ?? '');
      choose(right, worktrees[0]?.path ?? '');
      await vi.waitFor(() => expect(compare?.disabled).toBe(true));
      choose(right, worktrees[1]?.path ?? '');
      await vi.waitFor(() => expect(compare?.disabled).toBe(false));

      compare?.click();

      await vi.waitFor(() => expect(root.querySelector('.round__output')).not.toBeNull());
      expect(backend.compareTips).toHaveBeenCalledWith(REPOSITORY.root, worktrees[0]?.head, worktrees[1]?.head);
      expect(root.textContent).toContain('1 changed. fix-1 against fix-2.');
      expect(root.querySelectorAll('.round__plus')).toHaveLength(1);
    });

    it('vergelijkt de pogingen in één tabel: commit, diffstat, looptijd, wachtrij, tests, rondes, review en smells', async () => {
      const { group, worktrees } = attemptGroup('fix', 3, [
        { ahead: 2, subject: 'Fix the parser', stat: { files: 3, added: 40, deleted: 12 }, lastActivity: new Date('2026-11-18T08:45:00Z') },
        { ahead: 1, subject: 'Fix it smaller', lastActivity: new Date('2026-11-18T09:05:00Z') },
        { ahead: 0, stat: null, locked: true, lockReason: 'Claude Code, started by Git Client MX (pid 1, x)' },
      ]);
      const test = { command: 'npm test', passed: true, exitCode: 0, timedOut: false, output: '', checkoutMs: 0, durationMs: 63_000, wsl: false, distro: '', quick: false };
      const review = { summary: 'Small and focused.', findings: [{ severity: 'warning', file: 'a.ts', line: 1, message: 'x' }], smells: [] };
      const smells = [{ kind: SmellKind.SmellSkippedTest, pattern: 'it.skip', file: 'src/a.spec.ts', line: 12, text: "it.skip('parses', () => {" }];

      backend.worktrees.mockResolvedValue(listWith([worktree(), ...worktrees], group));
      backend.mergeQueue.mockResolvedValue(mergeQueueList([
        queueItem('fix-1', { rounds: 2, test, review, smells }),
        queueItem('fix-2', { state: QueueState.QueueFailed, rounds: 1, test: { ...test, passed: false, exitCode: 1 } }),
      ], 'npm test'));

      const root = await render();

      groupButton(root).click();
      await vi.waitFor(() => expect(root.querySelectorAll('.attempt')).toHaveLength(3));

      expect(texts(root, '.compare tbody th')).toEqual([
        'Last commit', 'Changes', 'Commits', 'Ran', 'Merge queue', 'Tests', 'Test rounds', 'Review', 'Smells', 'Review says',
      ]);

      const [first, second, third] = [0, 1, 2].map((index) => column(root, index));

      expect(first).toEqual([
        'Fix the parser', '3 files, +40 −12', '↑2', '45 min', 'Ready to merge', 'Tests passed in 1 min 3 s', '2', '1 warning', '1 skipped test', 'Small and focused.',
      ]);
      expect(second).toEqual(['Fix it smaller', '1 file, +10 −2', '↑1', '1 h 5 min', 'Failed', 'Tests failed (exit code 1)', '1', 'No review', 'None found', '–']);
      expect(third?.slice(0, 3)).toEqual(['No commits yet', 'No commits yet', 'None yet']);
      expect(third?.[3]).toMatch(/so far$/);
      expect(third?.slice(4)).toEqual(['Not in the queue', 'Not tested: not in the merge queue', '–', 'No review yet', 'Not checked yet', '–']);
      expect(root.querySelector('.task__text')?.textContent).toBe('Do fix');

      // De kleur zegt de uitslag; de kolom die de wachtrij goedkeurde is groen.
      const cells = (row: string): HTMLElement[] => [...root.querySelectorAll<HTMLElement>(`.compare tr[data-row="${row}"] td`)];

      expect(cells('tests').map((td) => td.classList.contains('cell--good'))).toEqual([true, false, false]);
      expect(cells('tests')[1]?.classList).toContain('cell--bad');
      expect(cells('review')[0]?.classList).toContain('cell--warning');
      expect(cells('smells')[0]?.classList).toContain('cell--warning');
      expect(cells('smells')[0]?.title).toBe('Skipped test: src/a.spec.ts:12');
      expect(cells('smells')[1]?.classList).toContain('cell--good');
      expect(cells('tests').map((td) => td.classList.contains('ready'))).toEqual([true, false, false]);

      // De grootte als balkje: de grootste poging vol.
      const bars = [...root.querySelectorAll<HTMLElement>('.size__bar')].map((bar) => parseFloat(bar.style.width));

      // fix-3 heeft geen commits en dus geen balkje.
      expect(bars).toHaveLength(2);
      expect(bars[0]).toBe(100);
      expect(bars[1]).toBeCloseTo(23.08, 1);
    });

    it('zegt wat je moet beslissen: de stappen, een advies en waarom kiezen nog niet kan', async () => {
      const { group, worktrees } = attemptGroup('fix', 2, [{ locked: true }, {}]);
      const test = { command: 'npm test', passed: true, exitCode: 0, timedOut: false, output: '', checkoutMs: 0, durationMs: 63_000, wsl: false, distro: '', quick: false };

      backend.worktrees.mockResolvedValue(listWith([worktree(), ...worktrees], group));
      backend.mergeQueue.mockResolvedValue(mergeQueueList([
        queueItem('fix-1', { state: QueueState.QueueTesting }),
        queueItem('fix-2', { test }),
      ], 'npm test'));

      const root = await render();

      groupButton(root).click();
      await vi.waitFor(() => expect(root.querySelectorAll('.attempt')).toHaveLength(2));

      expect(root.querySelector('.decide__title')?.textContent).toBe('Your move: keep the best attempt');
      expect(texts(root, '.steps__item')).toEqual(['1 of 2 agents working', 'Tested 1 of 2', 'You pick', 'Merge into main']);
      expect([...root.querySelectorAll('.steps__item')].map((step) => step.className.split('--')[1])).toEqual(['busy', 'busy', 'you', 'todo']);
      expect(root.querySelector('.decide__advice')?.textContent?.trim())
        .toBe('Attempt 2 is tested and ready. Attempt 1 is not tested yet: wait to compare them, or pick now.');
      expect(root.querySelector('.header__title')?.textContent).toBe('Do fix');

      // Waarom kiezen niet kan staat onder de knop, niet alleen in de tooltip.
      expect(texts(root, '.attempt__hint')).toEqual(['An agent is still running in fix-1']);
      expect(root.querySelectorAll('.attempt')[1]?.querySelector('.attempt__hint')?.textContent).toBe('An agent is still running in fix-1');
    });

    it('zet alle pogingen met commits in de wachtrij om ze te testen, zonder te mergen', async () => {
      const { group, worktrees } = attemptGroup('fix', 3, [{}, {}, { ahead: 0, stat: null }]);

      backend.worktrees.mockResolvedValue(listWith([worktree(), ...worktrees], group));
      backend.mergeQueue.mockResolvedValue(mergeQueueList([queueItem('fix-1')]));

      const root = await render();

      groupButton(root).click();
      await vi.waitFor(() => expect(button(root, 'Test all in the merge queue')?.disabled).toBe(false));
      button(root, 'Test all in the merge queue')?.click();

      // fix-1 staat er al in, fix-3 heeft geen commits: alleen fix-2.
      await vi.waitFor(() => expect(backend.enqueueMerge).toHaveBeenCalledTimes(1));
      expect(backend.enqueueMerge).toHaveBeenCalledWith(REPOSITORY.root, worktrees[1]?.path);
      expect(backend.landMerge).not.toHaveBeenCalled();
    });

    it('springt van een poging naar zijn details en terug naar de vergelijking', async () => {
      const { group, worktrees } = attemptGroup('fix', 2);

      backend.worktrees.mockResolvedValue(listWith([worktree(), ...worktrees], group));

      const root = await render();

      groupButton(root).click();
      await vi.waitFor(() => expect(root.querySelectorAll('.attempt')).toHaveLength(2));
      button(root.querySelector('.compare') as HTMLElement, 'fix-2')?.click();

      await vi.waitFor(() => expect(root.querySelector('app-worktree-details .head__title')?.textContent).toContain('fix-2'));
      expect(root.querySelector('app-attempt-group')).toBeNull();
      expect(texts(root, 'app-worktree-details .attempt-of').join(' ')).toContain('Attempt 2 of the task fix');

      button(root.querySelector('app-worktree-details') as HTMLElement, 'fix')?.click();
      await vi.waitFor(() => expect(root.querySelectorAll('.attempt')).toHaveLength(2));
    });
  });

  describe('Pick this one', () => {
    async function pickFromGroup(root: HTMLElement, name: string): Promise<void> {

      groupButton(root).click();

      const attempt = await vi.waitFor(() => {
        const section = root.querySelector<HTMLElement>(`.attempt[aria-label$=": ${name}"]`);

        expect(button(section as HTMLElement, 'Pick this one')?.disabled).toBe(false);

        return section as HTMLElement;
      });

      button(attempt, 'Pick this one')?.click();
      await vi.waitFor(() => expect(document.querySelector('.confirm .dialog__title')?.textContent).toBe(`Pick ${name}?`));
    }

    it('zet de poging in de wachtrij en ruimt de andere op, na een bevestiging', async () => {
      const { group, worktrees } = attemptGroup('fix', 3, [{}, {}, { changed: 2 }]);

      backend.worktrees.mockResolvedValue(listWith([worktree(), ...worktrees], group));
      backend.pickAttempt.mockResolvedValue(['fix-1', 'fix-3']);

      const root = await render();

      await pickFromGroup(root, 'fix-2');

      const message = document.querySelector('.confirm .dialog__message')?.textContent ?? '';

      expect(message).toContain('agent/fix-2 goes into the merge queue');
      expect(message).toContain('The other attempts are removed: fix-1 and fix-3. Their branches are deleted; Undo brings them back.');
      expect(message).toContain('fix-3 has 2 uncommitted files: its folder goes to the Recycle Bin.');

      button(document.querySelector('.confirm') as HTMLElement, 'Pick this one')?.click();

      await vi.waitFor(() => expect(backend.pickAttempt).toHaveBeenCalledWith(REPOSITORY.root, worktrees[1]?.path));
      expect(backend.enqueueMerge).toHaveBeenCalledWith(REPOSITORY.root, worktrees[1]?.path);
      expect(backend.enqueueMerge.mock.invocationCallOrder[0]).toBeLessThan(backend.pickAttempt.mock.invocationCallOrder[0]);
      await vi.waitFor(() => expect(lastSuccessText()).toContain('Picked fix-2. Removed fix-1 and fix-3; Undo brings their branches back.'));
    });

    it('verandert niets als je annuleert, of als de wachtrij de poging weigert', async () => {
      const { group, worktrees } = attemptGroup('fix', 3);

      backend.worktrees.mockResolvedValue(listWith([worktree(), ...worktrees], group));

      const root = await render();

      await pickFromGroup(root, 'fix-1');
      button(document.querySelector('.confirm') as HTMLElement, 'Cancel')?.click();
      await vi.waitFor(() => expect(document.querySelector('.confirm')).toBeNull());
      expect(backend.enqueueMerge).not.toHaveBeenCalled();

      backend.enqueueMerge.mockRejectedValueOnce(new AppError('nothing_to_merge', 'agent/fix-1'));
      await pickFromGroup(root, 'fix-1');
      button(document.querySelector('.confirm') as HTMLElement, 'Pick this one')?.click();
      await vi.waitFor(() => expect(backend.enqueueMerge).toHaveBeenCalled());
      await vi.waitFor(() => expect(lastErrorToast()).toBeDefined());
      expect(backend.pickAttempt).not.toHaveBeenCalled();
    });

    it('wacht tot de agents in de andere pogingen gestopt zijn, en kiest geen poging zonder commits', async () => {
      const { group, worktrees } = attemptGroup('fix', 3, [{ locked: true }, {}, { ahead: 0, stat: null }]);

      backend.worktrees.mockResolvedValue(listWith([worktree(), ...worktrees], group));

      const root = await render();

      groupButton(root).click();
      await vi.waitFor(() => expect(root.querySelectorAll('.attempt')).toHaveLength(3));

      const picks = [...root.querySelectorAll('.attempt')].map((attempt) => button(attempt, 'Pick this one'));

      // fix-1 zelf kiezen mag: zijn agent mag doorwerken. De andere pas als fix-1 stopt.
      expect(picks.map((pick) => pick?.disabled)).toEqual([false, true, true]);
      expect(picks[1]?.title).toBe('An agent is still running in fix-1');
      expect(picks[2]?.title).toBe('This attempt has no commits yet');
    });

    it('kan ook vanuit de details van een poging', async () => {
      const { group, worktrees } = attemptGroup('fix', 2);

      backend.worktrees.mockResolvedValue(listWith([worktree(), ...worktrees], group));

      const root = await render();

      // De eerste agent is vanzelf gekozen: fix-1.
      await vi.waitFor(() => expect(button(root.querySelector('app-worktree-details') as HTMLElement, 'Pick this one…')?.disabled).toBe(false));
      button(root.querySelector('app-worktree-details') as HTMLElement, 'Pick this one…')?.click();
      await vi.waitFor(() => expect(document.querySelector('.confirm .dialog__title')?.textContent).toBe('Pick fix-1?'));
    });
  });
});

describe('new-agent-dialog', () => {
  it('controleert de naam, met de pogingen erachter', () => {
    expect(agentNameError('', 3)).toBeNull();
    expect(agentNameError('fix_login-2', 3)).toBeNull();
    expect(agentNameError('a'.repeat(64), 1)).toBeNull();
    expect(agentNameError('a'.repeat(63), 3)).toBe('With 3 attempts the name gets "-3" at the end: keep it at most 62 characters.');
    expect(agentNameError('-x', 1)).toContain('starting with a letter or digit');
    expect(agentNameError('a/b', 2)).toContain('Use letters, digits');
  });

  it('controleert de opdracht zoals Go', () => {
    expect(taskError('')).toBeNull();
    expect(taskError('   ')).toBeNull();
    expect(taskError('Fix "it" & test | 100%')).toBeNull();
    expect(taskError('update')).toBe('Describe the task in more than one word.');
    expect(taskError(' doctor\n')).toBe('Describe the task in more than one word.');
    expect(taskError('word '.repeat(1201))).toBe('Keep the task at most 6000 characters.');
  });
});

describe('attempt-text', () => {
  const created = new Date('2026-11-18T08:00:00Z');
  const now = new Date('2026-11-18T10:30:00Z');

  it('schrijft hoe lang een poging liep', () => {
    expect(attemptDuration(created, agentWorktree('a', { lastActivity: new Date('2026-11-18T08:00:12Z') }), now)).toBe('12 s');
    expect(attemptDuration(created, agentWorktree('a', { lastActivity: new Date('2026-11-18T08:45:20Z') }), now)).toBe('45 min');
    expect(attemptDuration(created, agentWorktree('a', { lastActivity: new Date('2026-11-18T10:00:00Z') }), now)).toBe('2 h');
    expect(attemptDuration(created, agentWorktree('a', { lastActivity: new Date('2026-11-17T08:00:00Z') }), now)).toBe('No changes yet');
    expect(attemptDuration(created, agentWorktree('a', { locked: true }), now)).toBe('2 h 30 min so far');
  });

  it('vat de diffstat, de tests en de review samen', () => {
    expect(statText(null)).toBe('No commits yet');
    expect(statText({ files: 1, added: 3, deleted: 0 })).toBe('1 file, +3 −0');
    expect(attemptTests(null)).toBe('Not tested: not in the merge queue');
    expect(attemptTests(queueItem('a', { state: QueueState.QueueWaiting, merge: '' }))).toBe('Not tested yet');
    expect(attemptTests(queueItem('a'))).toBe('No test command');
    expect(attemptReview(null)).toBe('No review yet');
    expect(attemptReview(queueItem('a'))).toBe('No review');
    expect(attemptReview(queueItem('a', { review: { summary: 'ok', findings: [], smells: [] } }))).toBe('No findings');
    expect(attemptSmells(null)).toBe('Not checked yet');
    expect(attemptSmells(queueItem('a', { state: QueueState.QueueConflict, merge: '' }))).toBe('Not checked yet');
    expect(attemptSmells(queueItem('a'))).toBe('None found');
  });

  it('neemt de eerste regel van een opdracht', () => {
    expect(firstLine('Fix the parser\nand add a test')).toBe('Fix the parser');
    expect(firstLine('')).toBe('');
  });
});
