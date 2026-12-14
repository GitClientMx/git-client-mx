import { Signal, computed } from '@angular/core';

import { agentNameError, taskError } from './agent-rules';

/** De velden van een formulier dat een agent start. */
export interface AgentFields {
  task: Signal<string>;
  name: Signal<string>;
  attempts: Signal<number>;
}

/**
 * Wat New agent en het startvak op Dossiers uit hun velden afleiden: de fouten en of het zo kan starten.
 */
export function agentFormState({ task, name, attempts }: AgentFields) {

  const taskProblem = computed(() => taskError(task()));
  const nameProblem = computed(() => agentNameError(name().trim(), attempts()));
  /** Alles klopt; een lege opdracht mag hier, wie die verplicht stelt vraagt dat zelf. */
  const complete = computed(() => name().trim() !== '' && nameProblem() === null && taskProblem() === null);

  return { taskError: taskProblem, nameError: nameProblem, complete };
}
