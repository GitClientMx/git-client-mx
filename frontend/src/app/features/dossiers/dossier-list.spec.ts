import { AgentState, AgentStatus, ChangeKind, ConflictKind, OperationKind, QueueState, SmellKind } from '../../core/wails/backend';
import { stepSummary } from '../../shared/dossier/dossier-step';
import { agentWorktree, file, HEAD, localStatus, localThread, queueItem, requestInfo, runningOperation, status, worktree } from '../../testing/fake-backend';
import { reviewRound } from '../review/review-round';
import { attentionTarget, buildDossiers, DossierSources, jumpsToQuestion, QUESTION_DOSSIER, REVIEW_DOSSIER, WORKTREES_VIEW } from './dossier-list';

/** Een melding van een agent, zoals report_status die geeft. */
function reported(state: AgentState, message = '', at = '2026-11-22T09:00:00Z'): AgentStatus {

  return { state, message, options: [], plan: [], step: 0, checks: [], at: new Date(at) };
}

function sources(overrides: Partial<DossierSources> = {}): DossierSources {

  return { worktrees: [worktree()], queue: [], status: status([]), base: 'main', ...overrides };
}

describe('buildDossiers', () => {

  it('is leeg als niemand iets van je nodig heeft', () => {
    expect(buildDossiers(sources())).toEqual({ yourTurn: [], working: [] });
  });

  it('zet een vraag van een agent bovenaan, met zijn bericht, en een agent die vastzit nog daarboven', () => {
    const overview = buildDossiers(sources({
      worktrees: [
        worktree(),
        agentWorktree('rate-limit', { status: reported(AgentState.AgentDone) }),
        agentWorktree('api-docs', { status: reported(AgentState.AgentWaiting, 'Should errors follow RFC 9457?') }),
        agentWorktree('timezone-fix', { status: reported(AgentState.AgentBlocked, '', '2026-11-22T10:00:00Z') }),
      ],
    }));

    expect(overview.yourTurn.map((item) => item.title)).toEqual(['timezone-fix is stuck', 'api-docs needs an answer', 'Review rate-limit']);

    const [stuck, question] = overview.yourTurn;

    expect(stuck.detail).toBe('The agent cannot continue without help');
    expect(stuck.noteTone).toBe('danger');
    expect(question.kind).toBe('question');
    expect(question.detail).toBe('Should errors follow RFC 9457?');
    expect(question.note).toBe('Agent is paused');
    expect(stepSummary(question.steps)).toBe('Asks you · 2 of 4');
    expect(question.target).toEqual({ route: '/dossiers/question', worktree: 'C:\\projects\\demo\\.claude\\worktrees\\api-docs' });
  });

  it('noemt een review opnieuw als de agent na je opmerkingen terugkwam, en zegt het als je nog op hem wacht', () => {
    const sent = new Date('2026-12-16T10:00:00Z');
    const threads = [localThread({ id: 'a', sent }), localThread({ id: 'b', sent })];
    const statuses = [localStatus({ id: 'a', state: 'addressed' }), localStatus({ id: 'b' })];
    const back = agentWorktree('rate-limit', { status: reported(AgentState.AgentDone), commitTime: new Date('2026-12-16T11:00:00Z') });
    const waiting = agentWorktree('api-docs', { status: reported(AgentState.AgentDone), commitTime: new Date('2026-12-16T09:00:00Z') });

    const overview = buildDossiers(sources({
      worktrees: [worktree(), back, waiting],
      rounds: new Map([
        [back.branch, reviewRound(threads, statuses, back.commitTime)],
        [waiting.branch, reviewRound(threads, statuses, waiting.commitTime)],
      ]),
    }));

    const [again, still] = overview.yourTurn;

    expect(again.title).toBe('Review rate-limit again');
    expect(again.detail).toBe('1 of 2 comments addressed');
    expect(still.title).toBe('Review api-docs');
    expect(still.note).toBe('Comments sent, no new commits yet');
  });

  it('noemt een agent zonder eigen commits niet als review, en een werkende agent onder Agents working', () => {
    const overview = buildDossiers(sources({
      worktrees: [
        worktree(),
        agentWorktree('empty', { ahead: 0 }),
        agentWorktree('station-search', { status: reported(AgentState.AgentWorking), changed: 3 }),
        agentWorktree('locked', { locked: true }),
      ],
    }));

    expect(overview.yourTurn).toEqual([]);
    // Het oudste eerst: locked deed sinds 18 nov. niets, station-search meldde zich vandaag.
    expect(overview.working.map((agent) => [agent.name, agent.label, agent.detail])).toEqual([
      ['locked', 'Running', 'Werk van locked'],
      ['station-search', 'Working', '3 files changed so far'],
    ]);
  });

  it('laat de wachtrij zeggen hoe het met een agent-branch staat', () => {
    const tested = { command: 'npm test', passed: true, exitCode: 0, timedOut: false, output: '', checkoutMs: 0, durationMs: 1000, wsl: false, distro: '', quick: false };
    const overview = buildDossiers(sources({
      worktrees: [worktree(), agentWorktree('ready'), agentWorktree('clash'), agentWorktree('broken'), agentWorktree('fixing', { status: reported(AgentState.AgentWorking) }), agentWorktree('later')],
      queue: [
        queueItem('ready', { test: tested, smells: [{ kind: SmellKind.SmellSkippedTest, pattern: 'it.skip', file: 'a.test.ts', line: 1, text: 'it.skip(...)' }] }),
        queueItem('clash', { state: QueueState.QueueConflict, conflicts: ['src/api/server.ts'] }),
        queueItem('broken', { state: QueueState.QueueFailed, test: { ...tested, passed: false, exitCode: 1 } }),
        queueItem('fixing', { state: QueueState.QueueFailed }),
        queueItem('later', { state: QueueState.QueueWaiting }),
      ],
    }));

    expect(overview.yourTurn.map((item) => item.title)).toEqual(['clash can’t enter main', 'Review ready', 'broken failed in the merge queue']);

    const [clash, ready, broken] = overview.yourTurn;

    expect(clash.detail).toBe('Conflicts with main in server.ts');
    expect(clash.target.route).toBe('/dossiers/review');
    expect(stepSummary(clash.steps)).toBe('Resolve · 2 of 4');
    expect(ready.note).toBe('1 smell');
    expect(stepSummary(ready.steps)).toBe('You review · 4 of 5');
    expect(broken.note).toBe('Tests failed');
    expect(stepSummary(broken.steps)).toBe('Tested · 3 of 5');
    expect(overview.working.map((agent) => [agent.name, agent.label])).toEqual([
      ['later', 'Waiting in the merge queue'],
      ['fixing', 'Fixing failed tests'],
    ]);
  });

  it('schrijft een conflict achter een voorganger niet aan de basis toe', () => {
    const [two] = buildDossiers(sources({
      worktrees: [worktree(), agentWorktree('two')],
      queue: [queueItem('two', { state: QueueState.QueueConflict, conflicts: ['b.txt'], behind: ['agent/one'] })],
    })).yourTurn;

    expect(two.title).toBe('two conflicts on top of agent/one');
    expect(two.detail).toBe('Conflicts in b.txt');
    expect(two.note).toBe('Not final until agent/one lands');
  });

  it('slaat Tested over voor een agent die nog niet in de wachtrij stond', () => {
    const [review] = buildDossiers(sources({ worktrees: [worktree(), agentWorktree('one', { conflicts: ['a.txt', 'b.txt'] })] })).yourTurn;

    expect(review.steps.map((s) => s.state)).toEqual(['done', 'done', 'skipped', 'current', 'todo']);
    expect(review.note).toBe('Conflicts with main in 2 files');
    expect(review.target).toEqual({ route: '/dossiers/review', worktree: 'C:\\projects\\demo\\.claude\\worktrees\\one' });
  });

  it('maakt van eigen wijzigingen een dossier, met de botsing met een agent erbij', () => {
    const current = worktree({ editing: [{ name: 'api-docs', path: 'C:\\x', files: ['server.ts'] }] });
    const [work] = buildDossiers(sources({
      worktrees: [current],
      status: status([file('a.ts', { unstaged: ChangeKind.ChangeModified }), file('b.ts', { staged: ChangeKind.ChangeAdded })]),
    })).yourTurn;

    expect(work.title).toBe('Your work on main');
    expect(work.detail).toBe('2 changed files, not committed yet · 1 staged');
    expect(work.note).toBe('Clash ahead with api-docs');
    expect(stepSummary(work.steps)).toBe('Committed · 3 of 4');
    expect(work.target).toEqual({ route: '/dossiers/work', worktree: null });
  });

  it('noemt commits die niet gepusht zijn als er niets meer te committen is', () => {
    const [work] = buildDossiers(sources({ status: { ...status([]), upstream: 'origin/main', ahead: 2 } })).yourTurn;

    expect(work.title).toBe('2 commits not pushed');
    expect(work.detail).toBe('Your work on main · ahead of origin/main');
    expect(stepSummary(work.steps)).toBe('Pushed · 4 of 4');
  });

  it('noemt een eigen branch die nog op geen remote staat, ook al zegt git 0 vooruit', () => {
    const [work] = buildDossiers(
      sources({ status: { ...status([]), head: { ...HEAD, branch: 'ontwerp/x' } }, landing: { base: 'main', ahead: 1, request: null } }),
    ).yourTurn;

    expect(work.title).toBe('1 commit not on a remote');
    expect(work.detail).toBe('Your work on ontwerp/x · not published yet');
    expect(work.note).toBe('Not in main yet');
    expect(stepSummary(work.steps)).toBe('Pushed · 4 of 5');
  });

  it('houdt een gepushte eigen branch in de werkbak tot hij in main zit, of tot de pull request gemerged is', () => {
    const pushed = { ...status([]), head: { ...HEAD, branch: 'ontwerp/x' }, upstream: 'origin/ontwerp/x' };
    const [work] = buildDossiers(sources({ status: pushed, landing: { base: 'main', ahead: 2, request: null } })).yourTurn;

    expect(work.title).toBe('ontwerp/x is not in main yet');
    expect(work.detail).toBe('2 commits · pushed to origin/ontwerp/x');
    expect(stepSummary(work.steps)).toBe('In main · 5 of 5');
    expect(buildDossiers(sources({ status: pushed, landing: { base: 'main', ahead: 0, request: null } })).yourTurn).toEqual([]);

    const merged = requestInfo({ supported: true, found: true, number: 12, state: 'merged', base: 'main' });

    expect(buildDossiers(sources({ status: pushed, landing: { base: 'main', ahead: 2, request: merged } })).yourTurn).toEqual([]);
  });

  it('zegt dat de pull request open is, en of hij conflicteert', () => {
    const pushed = { ...status([]), head: { ...HEAD, branch: 'ontwerp/x' }, upstream: 'origin/ontwerp/x' };
    const open = requestInfo({ supported: true, found: true, number: 12, title: 'Commit panel', state: 'open', base: 'main', mergeable: 'conflicts' });
    const [work] = buildDossiers(sources({ status: pushed, landing: { base: 'main', ahead: 2, request: open } })).yourTurn;

    expect(work.title).toBe('Pull request #12 is open');
    expect(work.detail).toBe('ontwerp/x → main · Commit panel');
    expect(work.note).toBe('Has conflicts');
    expect(work.noteTone).toBe('danger');
  });

  it('maakt van een lopende merge met conflicten een conflict-dossier, en laat bisect aan zijn balk', () => {
    const conflicted = file('a.txt', { conflict: ConflictKind.ConflictBothModified });
    const [merge] = buildDossiers(sources({ status: status([conflicted, file('b.txt', { staged: ChangeKind.ChangeModified })], HEAD, runningOperation()) })).yourTurn;

    expect(merge.title).toBe('Merging feature into main');
    expect(merge.note).toBe('Stopped on a conflict');
    expect(merge.detail).toBe('1 file with a conflict · Werk op feature');
    expect(stepSummary(merge.steps)).toBe('Resolve · 2 of 3');
    expect(merge.target).toEqual({ route: '/dossiers/conflict', worktree: null });

    const bisect = buildDossiers(sources({ status: status([file('a.txt', { unstaged: ChangeKind.ChangeModified })], HEAD, runningOperation({ kind: OperationKind.OperationBisect })) }));

    expect(bisect.yourTurn).toEqual([]);
  });
});

describe('attentionTarget', () => {

  const agents = sources({
    worktrees: [
      worktree(),
      agentWorktree('api-docs', { status: reported(AgentState.AgentWaiting, 'Which format?') }),
      agentWorktree('rate-limit', { status: reported(AgentState.AgentDone) }),
      agentWorktree('busy', { status: reported(AgentState.AgentWorking) }),
    ],
  });

  it('opent het question-dossier van een agent die wacht of vastzit', () => {
    const waiting = agents.worktrees.find((item) => item.name === 'api-docs');

    expect(attentionTarget(waiting?.path ?? '', agents)).toEqual({ route: QUESTION_DOSSIER, worktree: waiting?.path });
  });

  it('opent het review-dossier van een agent die klaar is', () => {
    const done = agents.worktrees.find((item) => item.name === 'rate-limit');

    expect(attentionTarget(done?.path ?? '', agents)).toEqual({ route: REVIEW_DOSSIER, worktree: done?.path });
  });

  it('blijft bij de cockpit voor een agent zonder dossier en voor een melding zonder pad', () => {
    const busy = agents.worktrees.find((item) => item.name === 'busy');

    expect(attentionTarget(busy?.path ?? '', agents)).toEqual({ route: WORKTREES_VIEW, worktree: null });
    expect(attentionTarget('', agents)).toEqual({ route: WORKTREES_VIEW, worktree: null });
  });
});

describe('jumpsToQuestion', () => {

  const asking = agentWorktree('issue-3');
  const open = [worktree(), asking];

  it('springt naar de vraag vanaf elke pagina, ook vanaf de werkbak', () => {
    expect(jumpsToQuestion('/dossiers', 0, asking.path, open)).toBe(true);
    expect(jumpsToQuestion('/changes', 0, asking.path, open)).toBe(true);
    expect(jumpsToQuestion(`${REVIEW_DOSSIER}?worktree=C%3A%5Cwork%5Ca`, 0, asking.path, open)).toBe(true);
  });

  it('blijft staan als er een dialoog open is', () => {
    expect(jumpsToQuestion('/changes', 1, asking.path, open)).toBe(false);
  });

  it('blijft staan in een ander question-dossier, waar je misschien een antwoord schrijft', () => {
    expect(jumpsToQuestion(`${QUESTION_DOSSIER}?worktree=C%3A%5Cwork%5Ca`, 0, asking.path, open)).toBe(false);
  });

  it('blijft staan bij een vraag van een agent in een andere repository: het dossier hier kent hem niet', () => {
    expect(jumpsToQuestion('/changes', 0, 'C:\\projects\\other\\.worktrees\\issue-3', open)).toBe(false);
    expect(jumpsToQuestion('/changes', 0, asking.path, [])).toBe(false);
  });
});
