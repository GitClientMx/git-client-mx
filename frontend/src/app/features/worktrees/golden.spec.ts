import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { GoldenCandidate, GoldenRun, GoldenTaskInfo } from '../../core/wails/backend';
import {
  agentWorktree,
  createFakeBackend,
  FakeBackend,
  goldenRun,
  goldenRunState,
  goldenSet,
  provideFakeBackend,
  REPOSITORY,
  worktree,
  worktreeList,
} from '../../testing/fake-backend';
import { openBoard } from '../../testing/worktrees-page';
import { goldenSentence, replayLine, resultDetail, runScore, trendText } from './golden-text';
import { WorktreesPage } from './worktrees-page';

const TASK: GoldenTaskInfo = { id: 't1', promptId: 'p1', task: 'Add a login page', label: 'ui', added: new Date(2026, 11, 1), refFiles: ['login.ts', 'login.html'] };
const CANDIDATE: GoldenCandidate = { promptId: 'p2', task: 'Fix the date format', label: '', finished: new Date(2026, 11, 3) };

describe('Herhaalset op de worktrees-pagina', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), agentWorktree('one', { ahead: 1 })]));
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(WorktreesPage);

    await fixture.whenStable();

    const root = fixture.nativeElement as HTMLElement;

    await openBoard(root, 'Golden set');
    await vi.waitFor(() => expect(root.querySelector('.golden, .board-empty')).not.toBeNull());

    return root;
  }

  function button(scope: ParentNode, label: string): HTMLButtonElement | undefined {

    return [...scope.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.replace(/\s+/g, ' ').trim() === label);
  }

  function texts(scope: ParentNode, selector: string): string[] {

    return [...scope.querySelectorAll(selector)].map((element) => element.textContent?.replace(/\s+/g, ' ').trim() ?? '');
  }

  async function answer(title: string, label: string): Promise<void> {

    await vi.waitFor(() => expect(document.querySelector('.confirm .dialog__title')?.textContent).toBe(title));
    button(document.querySelector('.confirm') as HTMLElement, label)?.click();
  }

  it('toont de taken, wat erbij kan en de uitslagen met hun redenen', async () => {
    const failed: GoldenRun = goldenRun({
      id: 'run2', passed: 0, cause: 'Reworded the lint rule',
      results: [{
        taskId: 't1', task: 'Add a login page', verdict: 'fail', reasons: ['The tests fail on the repeat.'], tests: 'failed', smells: [], overlap: 50,
        files: ['login.ts'], compare: { verdict: 'partly', note: 'Only the page, not the route.' },
      }],
    });

    backend.golden.mockResolvedValue(goldenSet({ tasks: [TASK], candidates: [CANDIDATE], runs: [failed, goldenRun()] }));

    const root = await render();

    await vi.waitFor(() => expect(root.querySelectorAll('.task')).toHaveLength(2));

    expect(texts(root, '.task__text')).toEqual(['Add a login page', 'Fix the date format']);
    expect(texts(root, '.run__score')).toEqual(['0%', '100%']);
    expect(root.querySelector('.run__score--missed')?.textContent?.trim()).toBe('0%');
    expect(texts(root, '.run__trend')).toEqual(['down 100 points']);

    // De nieuwste run staat open, met waarom het misging en wat Claude zei.
    expect(texts(root, '.result__verdict')).toEqual(['Failed']);
    expect(texts(root, '.result__reason')).toEqual(['The tests fail on the repeat.']);
    expect(texts(root, '.result__note')).toEqual(['Claude: Only the page, not the route.']);
    expect(texts(root, '.result__detail')).toEqual(['tests failed · 50% of the files · Claude: partly']);
    expect(texts(root, '.run__cause')[0]).toContain('Reworded the lint rule');
  });

  it('zet een opdracht in de set en haalt een taak eruit', async () => {
    backend.golden.mockResolvedValue(goldenSet({ tasks: [TASK], candidates: [CANDIDATE] }));

    const root = await render();

    await vi.waitFor(() => expect(button(root, 'Add to the set')).toBeDefined());
    button(root, 'Add to the set')?.click();
    await vi.waitFor(() => expect(backend.markGolden).toHaveBeenCalledWith(REPOSITORY.root, 'p2'));

    button(root, 'Take out')?.click();
    await vi.waitFor(() => expect(backend.unmarkGolden).toHaveBeenCalledWith(REPOSITORY.root, 't1'));
  });

  it('start een run na bevestiging en zet Claude Code in elke worktree met zijn eigen opdracht', async () => {
    backend.golden.mockResolvedValue(goldenSet({ tasks: [TASK, { ...TASK, id: 't2', promptId: 'p3', task: 'Fix the date format' }] }));
    backend.startGolden.mockResolvedValue([
      { paths: [`${REPOSITORY.root}\\.claude\\worktrees\\golden-a-1`], name: 'golden-a-1', task: 'Add a login page\n\nCommit.' },
      { paths: [`${REPOSITORY.root}\\.claude\\worktrees\\golden-a-2`], name: 'golden-a-2', task: 'Fix the date format\n\nCommit.' },
    ]);
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), agentWorktree('golden-a-1'), agentWorktree('golden-a-2')]));

    const root = await render();
    const cause = root.querySelector<HTMLInputElement>('.golden__cause') as HTMLInputElement;

    await vi.waitFor(() => expect(button(root, 'Run the set…')?.disabled).toBe(false));
    cause.value = '  Reworded the lint rule  ';
    cause.dispatchEvent(new Event('input'));
    button(root, 'Run the set…')?.click();
    await answer('Run the set: 2 tasks?', 'Run the set');

    await vi.waitFor(() => expect(backend.startGolden).toHaveBeenCalledWith(REPOSITORY.root, 'Reworded the lint rule'));
    await vi.waitFor(() => expect(backend.startTaskInApp).toHaveBeenCalledTimes(2));

    const tasks = backend.startTaskInApp.mock.calls.map((call) => call[2]);

    expect(tasks).toEqual(['Add a login page\n\nCommit.', 'Fix the date format\n\nCommit.']);
  });

  it('doet niets als de bevestiging wordt geannuleerd, en weigert een lege set', async () => {
    backend.golden.mockResolvedValue(goldenSet({ tasks: [TASK] }));

    const root = await render();

    await vi.waitFor(() => expect(button(root, 'Run the set…')?.disabled).toBe(false));
    button(root, 'Run the set…')?.click();
    await answer('Run the set: 1 task?', 'Cancel');

    await vi.waitFor(() => expect(document.querySelector('.confirm')).toBeNull());
    expect(backend.startGolden).not.toHaveBeenCalled();
  });

  it('toont een lopende run met wat de agents melden, en laat hem oordelen of stoppen', async () => {
    backend.golden.mockResolvedValue(goldenSet({ tasks: [TASK] }));
    backend.goldenState.mockResolvedValue(goldenRunState('running', {
      replays: [
        { taskId: 't1', task: 'Add a login page', message: 'Writing the form', judged: false, verdict: '', judging: false, waiting: false },
        { taskId: 't2', task: 'Fix the date format', message: '', judged: true, verdict: 'pass', judging: false, waiting: false },
        { taskId: 't3', task: 'Rename the helper', message: 'Done', judged: false, verdict: '', judging: true, waiting: true },
        { taskId: 't4', task: 'Remove the flag', message: 'Done', judged: false, verdict: '', judging: true, waiting: false },
      ],
    }));

    const root = await render();

    await vi.waitFor(() => expect(root.querySelectorAll('.replays__item')).toHaveLength(4));

    expect(texts(root, '.replays__line')).toEqual(['Writing the form', 'judged: passed', 'waiting for tests', 'judging…']);
    expect(button(root, 'Run the set…')).toBeUndefined();

    button(root, 'Judge what is there now')?.click();
    await vi.waitFor(() => expect(backend.finishGolden).toHaveBeenCalledWith(REPOSITORY.root));
    // Zolang de eerste actie loopt, staan de knoppen uit en doet een tweede klik niets.
    await vi.waitFor(() => expect(button(root, 'Stop and discard')?.disabled).toBe(false));

    button(root, 'Stop and discard')?.click();
    await vi.waitFor(() => expect(backend.discardGolden).toHaveBeenCalledWith(REPOSITORY.root));
  });

  it('bewaart de drempel als het veld verlaten is, en negeert een waarde buiten 1 tot 100', async () => {
    backend.golden.mockResolvedValue(goldenSet({ tasks: [TASK], bar: 80 }));

    const root = await render();
    const bar = root.querySelector<HTMLInputElement>('.golden__bar input') as HTMLInputElement;

    bar.value = '150';
    bar.dispatchEvent(new Event('change'));
    bar.value = '90';
    bar.dispatchEvent(new Event('change'));

    await vi.waitFor(() => expect(backend.setGoldenBar).toHaveBeenCalledWith(REPOSITORY.root, 90));
    expect(backend.setGoldenBar).toHaveBeenCalledTimes(1);
  });

  it('toont een lege uitleg zolang er niets te herhalen valt', async () => {
    const root = await render();

    expect(root.textContent).toContain('Nothing to repeat yet');
  });
});

describe('Tekst van de herhaalset', () => {

  it('rekent de score af tegen de drempel van dat moment', () => {
    const run = goldenRun({ passed: 4, bar: 80, results: Array.from({ length: 5 }, (_, i) => goldenRun().results[0] && { ...goldenRun().results[0], taskId: `t${i}` }) });

    expect(runScore(run)).toEqual({ percent: 80, met: true, label: '4 of 5 tasks passed' });
    expect(runScore({ ...run, bar: 90 }).met).toBe(false);
    expect(runScore({ ...run, results: [], passed: 0 })).toEqual({ percent: 0, met: false, label: '0 of 0 tasks passed' });
  });

  it('zegt in een zin waar de set staat', () => {
    expect(goldenSentence(0, 0, [])).toContain('None are ready yet');
    expect(goldenSentence(0, 2, [])).toBe('Pick finished tasks that went well. 2 tasks can be added.');
    expect(goldenSentence(3, 0, [])).toBe('3 tasks in the set. It has not been run yet.');
    expect(goldenSentence(1, 0, [goldenRun()])).toBe('1 task in the set. The last run: 1 of 1 task passed, 100% against a bar of 80%.');
  });

  it('vergelijkt een run met de vorige', () => {
    const better = goldenRun({ passed: 1 });
    const worse = goldenRun({ passed: 0 });

    expect(trendText(better, undefined)).toBe('');
    expect(trendText(better, better)).toBe('same as the run before');
    expect(trendText(better, worse)).toBe('up 100 points');
    expect(trendText(worse, better)).toBe('down 100 points');
  });

  it('vat een taak en een lopende herhaling samen', () => {
    const [result] = goldenRun().results;

    expect(resultDetail(result)).toBe('tests passed · 100% of the files');
    expect(resultDetail({ ...result, tests: 'none', compare: { verdict: 'unknown', note: '' } })).toBe('100% of the files · Claude: unknown');
    const replay = { taskId: 't', task: 'x', message: '', judged: false, verdict: '', judging: false, waiting: false };

    expect(replayLine(replay)).toBe('working…');
    expect(replayLine({ ...replay, message: 'Almost there' })).toBe('Almost there');
    expect(replayLine({ ...replay, message: 'Done', judging: true })).toBe('judging…');
    expect(replayLine({ ...replay, message: 'Done', judging: true, waiting: true })).toBe('waiting for tests');
    expect(replayLine({ ...replay, judged: true, verdict: 'fail' })).toBe('judged: failed');
  });
});
