import { MAX_TASK } from './agent-rules';
import type { AgentStart } from './new-agent-dialog';

/**
 * Wat "Ask me questions first" achter de opdracht zet. Alleen in wat Claude Code te lezen krijgt: de promptbibliotheek bewaart de
 * opdracht zonder. Eén alinea zonder opsomming, zodat hij achter een spec niet als acceptatiecriterium telt.
 */
export const ASK_FIRST = 'Before you change any file, read what you need and ask me what is unclear; if nothing is unclear, say in a few lines '
  + 'what you are going to do. If you have the report_status tool of Git Client MX, report the state waiting with your question, with up to '
  + '4 options where a choice fits. Then stop and wait for my answer.';

/**
 * Of de alinea er niet meer bij past. Het vinkje staat standaard aan, en een lange issue of CI-log vult de hele ruimte: dan
 * vervalt de alinea, en blijft de opdracht te starten.
 */
export function tooLongToAsk(task: string): boolean {

  return [...askFirstTask(task, true)].length > MAX_TASK;
}

/** Zonder opdracht is er niets om vragen over te stellen, en zonder start leest niemand de alinea. */
export function canAskFirst(task: string, start: AgentStart): boolean {

  return task.trim() !== '' && start !== 'none' && !tooLongToAsk(task);
}

/** De opdracht zoals Claude Code hem krijgt. */
export function askFirstTask(task: string, askFirst: boolean): string {

  return askFirst ? `${task.trim()}\n\n${ASK_FIRST}` : task;
}
