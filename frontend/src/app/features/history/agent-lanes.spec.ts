import { describe, expect, it } from 'vitest';

import { AgentState, EdgeKind, GraphEdge, GraphRow, LogEntry, QueueState } from '../../core/wails/backend';
import { entry, queueItem, worktree } from '../../testing/fake-backend';
import { AGENT_COLOR_BASE, agentChains, agentColor, agentTags, buildAgentLanes, tagText } from './agent-lanes';

function row(column: number, color: number, edges: GraphEdge[]): GraphRow {

  return { column, color, width: 2, edges };
}

function edge(kind: EdgeKind, from: number, to: number, color: number): GraphEdge {

  return { kind, from, to, color };
}

/** Een agent met twee commits (a2 op a1) die afsplitste van b0, met op main nog een commit m ertussen. */
function history(): LogEntry[] {

  return [
    entry('a2', { parents: ['a1'], graph: row(1, 5, [edge(EdgeKind.EdgeBottom, 1, 1, 5)]) }),
    entry('m', { parents: ['b0'], graph: row(0, 0, [edge(EdgeKind.EdgeTop, 0, 0, 0), edge(EdgeKind.EdgeThrough, 1, 1, 5), edge(EdgeKind.EdgeBottom, 0, 0, 0)]) }),
    entry('a1', { parents: ['b0'], graph: row(1, 5, [edge(EdgeKind.EdgeTop, 1, 1, 5), edge(EdgeKind.EdgeBottom, 1, 0, 5)]) }),
    entry('b0', { parents: [], graph: row(0, 0, [edge(EdgeKind.EdgeTop, 0, 0, 0), edge(EdgeKind.EdgeTop, 0, 0, 5)]) }),
  ];
}

const AGENT = worktree({ path: '/w/agent-a', name: 'agent-a', branch: 'agent/agent-a', head: 'a2', main: false, current: false, agent: true, ahead: 2 });

describe('agentColor', () => {
  it('geeft dezelfde naam altijd dezelfde kleur, binnen het palet', () => {
    expect(agentColor('agent-a')).toBe(agentColor('agent-a'));
    expect(agentColor('agent-a')).toBeGreaterThanOrEqual(0);
    expect(agentColor('agent-a')).toBeLessThan(8);
  });
});

describe('agentTags', () => {
  it('slaat de eigen werkmap en gewone worktrees over', () => {
    expect(agentTags([worktree(), AGENT, worktree({ path: '/w/x', current: false, main: false, agent: false })], [], 'base')).toHaveLength(1);
  });

  it('kiest de stand: wachtrij, geland, gemeld, anders locked of idle', () => {
    const queued = [queueItem('agent-a', { path: AGENT.path, state: QueueState.QueueReady })];
    const state = (overrides: Partial<typeof AGENT>, items = [] as typeof queued) => agentTags([{ ...AGENT, ...overrides }], items, 'base')[0].state;

    expect(state({}, queued)).toBe('queued');
    expect(state({ ahead: 0 })).toBe('landed');
    expect(state({ ahead: 0, head: 'base' })).toBe('idle');
    expect(state({ status: { state: AgentState.AgentWaiting } as never })).toBe('waiting');
    expect(state({ status: { state: AgentState.AgentWorking } as never })).toBe('working');
    expect(state({ locked: true })).toBe('working');
  });

  it('noemt de ouder van een keten in de tekst', () => {
    const [tag] = agentTags([{ ...AGENT, parentName: 'agent-b' }], [], 'base');

    expect(tagText(tag)).toBe('agent-a · Idle · on agent-b');
  });
});

describe('buildAgentLanes', () => {
  it('geeft niets zonder agents', () => {
    expect(buildAgentLanes(history(), [], [])).toBeNull();
  });

  it('zet het label bij de kop en kleurt de lijn tot waar de branch afsplitste', () => {
    const tags = agentTags([AGENT], [], 'b0');
    const lanes = buildAgentLanes(history(), tags, [AGENT]);
    const color = AGENT_COLOR_BASE + tags[0].color;

    expect(lanes?.tags.get('a2')?.[0].name).toBe('agent-a');
    expect([...(lanes?.owned ?? [])]).toEqual(['a2', 'a1']);
    expect(lanes?.rows.get('a2')?.color).toBe(color);
    expect(lanes?.rows.get('a2')?.edges[0].color).toBe(color);
    // De doorlopende lijn langs de commit van main, en het stukje naar de afsplitsing.
    expect(lanes?.rows.get('m')?.edges.find((e) => e.kind === EdgeKind.EdgeThrough)?.color).toBe(color);
    expect(lanes?.rows.get('b0')?.edges[1].color).toBe(color);
    // De commit van main zelf en zijn eigen lijnen blijven zoals ze waren.
    expect(lanes?.rows.get('m')?.color).toBe(0);
    expect(lanes?.owned.has('m')).toBe(false);
    expect(lanes?.rows.get('b0')?.edges[0].color).toBe(0);
  });

  it('geeft een geland branch alleen een label, geen lijn', () => {
    const landed = { ...AGENT, ahead: 0 };
    const lanes = buildAgentLanes(history(), agentTags([landed], [], 'b0'), [landed]);

    expect(lanes?.tags.has('a2')).toBe(true);
    expect(lanes?.rows.size).toBe(0);
  });

  it('laat een keten de commits van de ouder bij de ouder', () => {
    const entries = [entry('c1', { parents: ['a2'] }), ...history()];
    const child = { ...AGENT, path: '/w/agent-c', name: 'agent-c', branch: 'agent/agent-c', head: 'c1', ahead: 3, parentName: 'agent-a' };
    const lanes = buildAgentLanes(entries, agentTags([AGENT, child], [], 'b0'), [AGENT, child]);

    expect(lanes?.owned.has('c1')).toBe(true);
    expect(lanes?.rows.get('a2')?.color).toBe(AGENT_COLOR_BASE + agentColor('agent-a'));
  });

  it('houdt per commit bij van welke agent hij is', () => {
    const entries = [entry('c1', { parents: ['a2'] }), ...history()];
    const child = { ...AGENT, path: '/w/agent-c', name: 'agent-c', branch: 'agent/agent-c', head: 'c1', ahead: 3, parentName: 'agent-a' };
    const lanes = buildAgentLanes(entries, agentTags([AGENT, child], [], 'b0'), [AGENT, child]);

    expect(lanes?.ownedBy.get('c1')).toBe('agent-c');
    expect(lanes?.ownedBy.get('a2')).toBe('agent-a');
  });

  it('zet een keten-kind op de commit waar hij van zijn ouder afsplitste', () => {
    const entries = [entry('c1', { parents: ['a2'], graph: row(1, 6, [edge(EdgeKind.EdgeBottom, 1, 1, 6)]) }), ...history()];
    const child = { ...AGENT, path: '/w/agent-c', name: 'agent-c', branch: 'agent/agent-c', head: 'c1', ahead: 3, parentName: 'agent-a' };
    const lanes = buildAgentLanes(entries, agentTags([AGENT, child], [], 'b0'), [AGENT, child]);

    expect(lanes?.forks.get('a2')?.map((tag) => tag.name)).toEqual(['agent-c']);
    // De ouder zelf bouwt op niets voort: hij splitst nergens als kind af.
    expect(lanes?.forks.has('b0')).toBe(false);
  });
});

describe('agentChains', () => {
  const child = { ...AGENT, path: '/w/agent-c', name: 'agent-c', branch: 'agent/agent-c', head: 'c1', parentName: 'agent-a' };
  const grandchild = { ...AGENT, path: '/w/agent-d', name: 'agent-d', branch: 'agent/agent-d', head: 'd1', parentName: 'agent-c' };
  const alone = { ...AGENT, path: '/w/agent-e', name: 'agent-e', branch: 'agent/agent-e', head: 'e1' };

  it('groepeert agents die op elkaar voortbouwen onder de wortel', () => {
    const chains = agentChains(agentTags([AGENT, child, grandchild, alone], [], 'b0'));

    expect(chains).toHaveLength(1);
    expect(chains[0].root).toBe('agent-a');
    expect(chains[0].members.sort()).toEqual(['agent-a', 'agent-c', 'agent-d']);
  });

  it('kent een ouder ook op branchnaam en negeert een ouder die geen agent is', () => {
    const byBranch = { ...child, parentName: 'agent/agent-a' };
    const stranger = { ...alone, parentName: 'main' };

    expect(agentChains(agentTags([AGENT, byBranch], [], 'b0'))[0].members).toHaveLength(2);
    expect(agentChains(agentTags([AGENT, stranger], [], 'b0'))).toEqual([]);
  });

  it('loopt niet vast op een kring in de gegevens', () => {
    const a = { ...AGENT, parentName: 'agent-c' };
    const c = { ...child, parentName: 'agent-a' };

    expect(() => agentChains(agentTags([a, c], [], 'b0'))).not.toThrow();
  });
});
