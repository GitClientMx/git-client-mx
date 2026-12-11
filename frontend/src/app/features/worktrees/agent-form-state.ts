import { Signal, computed, inject } from '@angular/core';

import { PromptStore } from '../../core/state/prompt-store';
import { agentNameError, taskError } from './agent-rules';
import { askFirstTask } from './ask-first';
import { normalizeLabel, promptFields, suggestionText } from './prompt-library-text';

/** De velden van een formulier dat een agent start. */
export interface AgentFields {
  task: Signal<string>;
  name: Signal<string>;
  label: Signal<string>;
  attempts: Signal<number>;
  /** Of de app er "stel eerst vragen" achter zet. */
  askFirst: Signal<boolean>;
}

/**
 * Wat New agent en het startvak op Dossiers uit hun velden afleiden: de fouten, de open `{velden}`, de suggestie bij de
 * soort en of het zo kan starten. Alleen in een injectiecontext.
 */
export function agentFormState({ task, name, label, attempts, askFirst }: AgentFields) {

  const prompts = inject(PromptStore);
  /** Het gekozen label zoals Go het bewaart; leeg als er geen is. */
  const chosen = computed(() => normalizeLabel(label()));
  /** De suggestie voor het gekozen label, met de aantallen; leeg zolang er te weinig gegevens zijn. */
  const suggestion = computed(() => {
    const found = prompts.suggestions().find((item) => item.label === chosen());

    return found === undefined ? null : suggestionText(found);
  });
  /** De `{plaats}`-velden die een sjabloon uit de promptbibliotheek nog heeft staan. */
  const fields = computed(() => promptFields(task()));
  const taskProblem = computed(() => taskError(task(), askFirst() ? askFirstTask('', true).length : 0));
  const nameProblem = computed(() => agentNameError(name().trim(), attempts()));
  /** Alles klopt; een lege opdracht mag hier, wie die verplicht stelt vraagt dat zelf. */
  const complete = computed(() => name().trim() !== '' && nameProblem() === null && taskProblem() === null && fields().length === 0);

  return { chosen, suggestion, fields, taskError: taskProblem, nameError: nameProblem, complete };
}
