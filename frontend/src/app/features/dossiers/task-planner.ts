import { Dialog } from '@angular/cdk/dialog';
import { Injectable, inject } from '@angular/core';

import { StartDraftFields, StartDraftStore } from '../../core/state/start-draft-store';
import { ToastStore } from '../../core/state/toast-store';
import { toAppError } from '../../core/wails/app-error';
import { Backend } from '../../core/wails/backend';
import { PreviewedRun } from '../assistant/previewed-run';

/**
 * Vraagt Claude een spec in taken te splitsen en laat de app ze in golven indelen (ROADMAP 101). Een
 * root-service en geen component: wie tijdens het wachten van weergave wisselt, houdt het antwoord.
 */
@Injectable({ providedIn: 'root' })
export class TaskPlanner {

  private readonly backend = inject(Backend);
  private readonly dialog = inject(Dialog);
  private readonly toasts = inject(ToastStore);
  private readonly drafts = inject(StartDraftStore);

  private readonly runs = new Map<StartDraftFields, PreviewedRun>();

  /** Eerst de preview van wat verstuurd wordt, als de repository daarom vraagt. Er start niets. */
  async propose(root: string, spec: string): Promise<void> {

    const draft = this.drafts.of(root);

    if (this.runs.has(draft)) {
      return;
    }

    const run = new PreviewedRun(this.backend, this.dialog);

    this.runs.set(draft, run);
    draft.planning.set(true);

    try {
      const answer = await run.run({
        root,
        preview: () => this.backend.previewTasks(root, spec),
        send: (id, excluded) => this.backend.sendTasks(root, id, excluded),
      });

      if (answer !== null) {
        draft.proposal.set({ spec, tasks: answer.tasks, plan: null, taken: [] });
        await this.group(root);
      }
    } catch (error) {
      this.toasts.failure(toAppError(error));
    } finally {
      if (this.runs.get(draft) === run) {
        this.runs.delete(draft);
        draft.planning.set(false);
      }
    }
  }

  stop(root: string): void {

    const draft = this.drafts.of(root);

    this.runs.get(draft)?.stop();
    this.runs.delete(draft);
    draft.planning.set(false);
  }

  /** Deelt de taken (opnieuw) in: wat bestaat en waar agents werken verandert. Mislukt het, dan blijven de taken. */
  async group(root: string): Promise<void> {

    const draft = this.drafts.of(root);
    const tasks = draft.proposal()?.tasks;

    if (tasks === undefined) {
      return;
    }

    try {
      const plan = await this.backend.planTasks(root, tasks);

      draft.proposal.update((current) => (current?.tasks === tasks ? { ...current, plan } : current));
    } catch (error) {
      this.toasts.failure(toAppError(error));
    }
  }
}
