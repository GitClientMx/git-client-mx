import { AgentRound, RoundState } from '../core/wails/backend';

/** Een ronde van een agent voor tests: groen, zonder commits, tenzij `overrides` iets anders zegt. */
export function agentRound(id: string, overrides: Partial<AgentRound> = {}): AgentRound {

  return {
    id,
    started: new Date('2026-12-22T10:00:00Z'),
    prompt: '',
    point: '',
    snapshot: `snap-${id}`.padEnd(40, '0'),
    head: 'h'.padEnd(40, '0'),
    commits: [],
    changed: true,
    command: 'go test ./pkg',
    related: true,
    wsl: false,
    distro: '',
    state: RoundState.RoundPassed,
    waiting: false,
    exitCode: 0,
    durationMs: 1200,
    timedOut: false,
    output: '',
    failed: [],
    failedCut: false,
    against: '',
    newFailed: [],
    fixed: [],
    problem: '',
    shot: false,
    ...overrides,
  };
}
