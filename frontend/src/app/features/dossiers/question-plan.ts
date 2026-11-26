import { AgentStatus } from '../../core/wails/backend';

/** Waar een stap van het plan van de agent staat. */
export type PlanState = 'done' | 'current' | 'todo';

/** Eén stap van het plan, met waar de agent nu is. */
export interface PlanStep {
  text: string;
  state: PlanState;
}

/**
 * Het plan dat de agent met report_status meldde, als volgorde: de stappen vóór de gemelde stap zijn klaar, die stap loopt (of
 * wacht op de gebruiker), de rest moet nog. Meldde de agent geen stap, dan weten we niet waar hij is en zijn alle stappen nog te
 * doen: we verzinnen geen voortgang. Zonder plan een lege lijst.
 */
export function planSteps(status: AgentStatus | null | undefined): PlanStep[] {

  const plan = status?.plan ?? [];
  const current = status?.step ?? 0;

  return plan.map((text, index): PlanStep => {
    const number = index + 1;

    if (current > 0 && number < current) {
      return { text, state: 'done' };
    }

    return { text, state: number === current ? 'current' : 'todo' };
  });
}
