import { Injectable, signal } from '@angular/core';

import type { AgentStart } from '../../features/worktrees/new-agent-dialog';
import type { PlannedTask, TaskPlan } from '../wails/backend';

/** Een voorstel van taken uit een spec (ROADMAP 101). */
export interface TaskProposalDraft {
  spec: string;
  tasks: PlannedTask[];
  /** De golven; `null` zolang de app ze niet kon berekenen. */
  plan: TaskPlan | null;
  /** De nummers van de taken die al in het vak gezet zijn. */
  taken: number[];
}

/** Wat er in het vak "Start an agent" van één repository staat. */
export class StartDraftFields {

  readonly task = signal('');
  /** De naam die de gebruiker zelf typte; `null` zolang hij uit de opdracht volgt. */
  readonly ownName = signal<string | null>(null);
  readonly label = signal('');
  readonly attempts = signal(1);
  readonly start = signal<AgentStart>('app');
  readonly askFirst = signal(false);
  /** Blijft staan als het vak leeg gaat: na de eerste taak komen de andere. */
  readonly proposal = signal<TaskProposalDraft | null>(null);
  readonly planning = signal(false);
}

/**
 * Bewaart het vak zolang de app draait: de component verdwijnt bij elke wissel van weergave, en een
 * getypte opdracht of een spec van Claude mag daarbij niet weg zijn. Per repository, zodat een
 * opdracht niet in een ander project opduikt.
 */
@Injectable({ providedIn: 'root' })
export class StartDraftStore {

  private readonly drafts = new Map<string, StartDraftFields>();

  of(root: string): StartDraftFields {

    let draft = this.drafts.get(root);

    if (draft === undefined) {
      draft = new StartDraftFields();
      this.drafts.set(root, draft);
    }

    return draft;
  }
}
