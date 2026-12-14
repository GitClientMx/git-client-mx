import { AgentState, QueueState } from '../../core/wails/backend';
import { agentWorktree, queueItem, worktree } from '../../testing/fake-backend';
import { worktreeState } from './worktree-text';
import { groupSection, rowLook, sectionOf } from './worktree-sections';

describe('worktree-sections', () => {
  const at = new Date('2026-11-23T10:00:00Z');

  it('zet wat van je vraagt bij Needs you, wat klaar is bij Ready, wat loopt bij Working', () => {
    expect(sectionOf(worktree(), null)).toBe('other');
    expect(sectionOf(agentWorktree('a', { status: { state: AgentState.AgentWaiting, message: 'Approve?', options: [], plan: [], step: 0, checks: [], at } }), null)).toBe('needs');
    expect(sectionOf(agentWorktree('a', { conflicts: ['x.ts'] }), null)).toBe('needs');
    expect(sectionOf(agentWorktree('a', { prunable: true }), null)).toBe('needs');
    expect(sectionOf(agentWorktree('a'), queueItem('a', { state: QueueState.QueueFailed }))).toBe('needs');
    expect(sectionOf(agentWorktree('a'), queueItem('a', { state: QueueState.QueueReady }))).toBe('ready');
    expect(sectionOf(agentWorktree('a', { ahead: 2 }), null)).toBe('ready');
    expect(sectionOf(agentWorktree('a', { locked: true }), null)).toBe('working');
    expect(sectionOf(agentWorktree('a'), queueItem('a', { state: QueueState.QueueTesting }))).toBe('working');
    expect(sectionOf(agentWorktree('a', { ahead: 0 }), null)).toBe('other');
  });

  it('zet een agent die vast lijkt te zitten bij Needs you, met de reden in de regel en op het label', () => {
    const stuck = { kind: 'repeat', reason: 'The same step 5 times in a row: Bash: go test', since: at };
    const working = { state: AgentState.AgentWorking, message: 'Fixing', options: [], plan: [], step: 0, checks: [], at };
    const w = agentWorktree('a', { stuck, status: working, locked: true });

    expect(sectionOf(w, null)).toBe('needs');
    expect(rowLook({ worktree: w, queue: null, semantic: [], base: 'main' })).toMatchObject({
      tone: 'warning', line: 'Looks stuck: The same step 5 times in a row: Bash: go test', lineTone: 'warning',
    });
    expect(worktreeState(w)).toEqual({ label: 'Looks stuck', tone: 'warning', title: stuck.reason });

    // Een agent die zelf vraagt of vastloopt, houdt zijn eigen melding: die is duidelijker dan wat de app van buiten ziet.
    const asking = agentWorktree('a', { stuck, status: { ...working, state: AgentState.AgentWaiting, message: 'Which database?' } });

    expect(rowLook({ worktree: asking, queue: null, semantic: [], base: 'main' }).line).toBe('Which database?');
    expect(worktreeState(asking)?.label).toBe('Waiting for you');
    expect(sectionOf(asking, null)).toBe('needs');
  });

  it('zet een opdracht met pogingen bij de poging die het meest van je vraagt', () => {
    expect(groupSection(['working', 'ready'])).toBe('ready');
    expect(groupSection(['working', 'needs'])).toBe('needs');
    expect(groupSection([])).toBe('other');
  });

  it('geeft een rij één regel en hoogstens één chip, met de rest in de title', () => {
    const look = rowLook({
      worktree: agentWorktree('a', {
        conflicts: ['x.ts', 'y.ts'],
        overlaps: [{ name: 'b', path: 'C:\\b', files: ['x.ts'] }],
        editing: [{ name: 'c', path: 'C:\\c', files: ['y.ts', 'z.ts'] }],
      }),
      queue: null,
      semantic: [],
      base: 'main',
    });

    expect(look).toEqual({
      icon: 'sparkles',
      tone: 'danger',
      line: 'Conflicts with main in 2 files',
      lineTone: 'danger',
      chip: { text: 'Conflicts with b in 1 file +1', tone: 'danger', title: 'Conflicts with b in 1 file\nSame 2 files as c right now' },
    });
  });

  it('zegt per stand wat er speelt', () => {
    const line = (w: ReturnType<typeof agentWorktree>, state?: QueueState): string =>
      rowLook({ worktree: w, queue: state === undefined ? null : queueItem(w.name, { state }), semantic: [], base: 'main' }).line;

    expect(line(agentWorktree('a', { status: { state: AgentState.AgentWaiting, message: '', options: [], plan: [], step: 0, checks: [], at } }))).toBe('Waits for your answer');
    expect(line(agentWorktree('a'), QueueState.QueueReady)).toBe('Tested · 1 commit');
    expect(line(agentWorktree('a', { ahead: 3 }))).toBe('3 commits · ready to review');
    expect(line(agentWorktree('a', { locked: true, ahead: 0 }))).toBe('Running');
    expect(line(agentWorktree('a'), QueueState.QueueWaiting)).toBe('Waiting in the merge queue · 1 commit');
    expect(line(agentWorktree('a', { ahead: 0 }))).toBe('agent/a · no commits of its own');
    expect(line(worktree())).toBe('main · this tab');
  });
});
