import { Dialog } from '@angular/cdk/dialog';
import { Injectable, inject } from '@angular/core';

import { StartDraftFields, StartDraftStore } from '../../core/state/start-draft-store';
import { ToastStore } from '../../core/state/toast-store';
import { toAppError } from '../../core/wails/app-error';
import { Backend, Operation, TaskProposal } from '../../core/wails/backend';
import { showSent } from '../assistant/sent-dialog';

/** Eén vraag om taken; `operation` is er zodra hij verstuurd is. */
interface Run {
  operation: Operation<TaskProposal> | null;
}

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

  private readonly runs = new Map<StartDraftFields, Run>();


  /** Eerst de preview van wat verstuurd wordt, als de repository daarom vraagt. Er start niets. */
  async propose(root: string, spec: string): Promise<void> {

    const draft = this.drafts.of(root);

    if (this.runs.has(draft)) {
      return;
    }

    const run: Run = { operation: null };

    this.runs.set(draft, run);
    draft.planning.set(true);

    try {
      const preview = await this.backend.previewTasks(root, spec);
      let excluded: string[] = [];

      if (preview.confirm) {
        const choice = await showSent(this.dialog, { preview, setConfirm: (confirm) => this.backend.setConfirmBeforeSending(root, confirm) });

        if (choice === null) {
          await this.backend.discardPreview(preview.prompt.id);

          return;
        }

        excluded = choice.excluded;
      }

      if (this.runs.get(draft) !== run) {
        return;
      }

      run.operation = this.backend.sendTasks(root, preview.prompt.id, excluded);

      const { tasks } = await run.operation.result;

      // Na Stop telt een laat antwoord niet meer.
      if (this.runs.get(draft) === run) {
        draft.proposal.set({ spec, tasks, plan: null, taken: [] });
        await this.group(root);
      }
    } catch (error) {
      const failure = toAppError(error);

      if (failure.code !== 'cancelled') {
        this.toasts.failure(failure);
      }
    } finally {
      if (this.runs.get(draft) === run) {
        this.runs.delete(draft);
        draft.planning.set(false);
      }
    }
  }

  stop(root: string): void {

    const draft = this.drafts.of(root);

    this.runs.get(draft)?.operation?.cancel();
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
