import { describe, expect, it } from 'vitest';

import { AgentState, AgentStatus } from '../../core/wails/backend';
import { planSteps } from './question-plan';

function status(plan: string[], step: number): AgentStatus {

  return { state: AgentState.AgentWaiting, message: 'Which one?', options: [], plan, step, checks: [], at: new Date() };
}

describe('planSteps', () => {
  it('zet de stappen voor de gemelde stap op klaar, die stap op nu en de rest op nog', () => {
    expect(planSteps(status(['Read', 'Write', 'Test'], 2))).toEqual([
      { text: 'Read', state: 'done' },
      { text: 'Write', state: 'current' },
      { text: 'Test', state: 'todo' },
    ]);
  });

  it('verzint geen voortgang als de agent geen stap meldde', () => {
    expect(planSteps(status(['Read', 'Write'], 0)).map((step) => step.state)).toEqual(['todo', 'todo']);
  });

  it('geeft niets zonder plan of zonder melding', () => {
    expect(planSteps(status([], 0))).toEqual([]);
    expect(planSteps(null)).toEqual([]);
  });
});
