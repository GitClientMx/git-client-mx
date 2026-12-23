import { Dialog } from '@angular/cdk/dialog';
import { Injectable, inject } from '@angular/core';

import { AgentModelStore } from '../../core/state/agent-model-store';
import { LessonStore } from '../../core/state/lesson-store';
import { MergeQueueStore } from '../../core/state/merge-queue-store';
import { ToastStore } from '../../core/state/toast-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { QueueItem } from '../../core/wails/backend';
import { plural } from '../../shared/format';
import { AgentDelivery } from '../../shared/ui/agent-delivery';
import { prompt } from '../../shared/ui/prompt-dialog';
import { mergedBoundaryFiles } from './boundaries';
import { reviewRunning, smellsText } from './merge-queue-text';
import { retestText } from './queue-card';
import { makeRule } from './rule-dialog';
import { WorktreeActions } from './worktree-actions';

/**
 * Wat er met een kaart in de merge-wachtrij kan, met de vragen eromheen: landen in de basis na het merge-dossier,
 * terugsturen naar de agent, afwijzen, een correctie noteren en er een regel van maken. Voor de wachtrij, het detailpaneel
 * en het reviewdossier.
 */
@Injectable({ providedIn: 'root' })
export class QueueItemActions {

  private readonly worktrees = inject(WorktreeActions);
  private readonly agentDelivery = inject(AgentDelivery);
  private readonly agents = inject(AgentModelStore);
  private readonly dialog = inject(Dialog);
  private readonly lessons = inject(LessonStore);
  private readonly queue = inject(MergeQueueStore);
  private readonly store = inject(WorktreeStore);
  private readonly toasts = inject(ToastStore);

  /**
   * Toont het merge-dossier en vraagt of de geteste proef-merge in de basis mag, en zet hem er dan
   * in. Een ander bericht maakt een nieuwe proef-merge, die opnieuw getest wordt.
   */
  async land(item: QueueItem): Promise<void> {

    // Of er getest is, staat in het dossier; hier alleen wat er gebeurt.
    const lines = [
      `The trial merge of ${item.branch} is added to ${this.worktrees.base()} exactly as it was tested: a merge commit, so History shows what came from this worktree.`,
    ];

    // De review houdt het item niet meer tegen: wie nu mergt, hoort te weten dat hij nog loopt of iets vond.
    if (reviewRunning(item)) {
      lines.push('The AI review is still running. Wait for it if you want its findings first.');
    }

    const findings = (item.review?.findings ?? []).filter((finding) => finding.severity !== 'info');

    if (findings.length > 0) {
      lines.push(`The AI review found ${plural(findings.length, 'thing')} to look at. Check them below before you merge.`);
    }

    if (item.skippedRetestAfter !== '') {
      lines.push(retestText(item.skippedRetestAfter));
    }

    // De smells houden de merge niet tegen, maar wie mergt, hoort ze gezien te hebben; ze staan
    // ook per stuk in het dossier.
    if (item.smells.length > 0) {
      lines.push(`The agent may have lowered the bar: ${smellsText(item.smells)}. Check them below before you merge.`);
    }

    // Een test van de tegenspeler die op deze branch faalt, houdt Land tegen; bevestigen in dit dossier is de keuze om het toch te doen.
    const found = item.adversary?.blocking === true;

    if (found) {
      const saved = item.adversary?.proposal ?? '';

      lines.push(`An adversary found a test that fails on this branch${saved === '' ? '' : ` (saved on branch ${saved})`}. Look at it under Try to break it; confirming merges the branch anyway.`);
    }

    // De grenzen voor agents: wat de branch in eigen commits verandert, komt mee met de proef-merge.
    const guarded = mergedBoundaryFiles(this.store.worktrees().find((worktree) => worktree.path === item.path));
    const choice = await this.worktrees.confirmDossier(item.path, item.branch, lines, true, guarded);

    if (choice?.action === 'retest') {
      await this.queue.setMessage(item, choice.message);
    } else if (choice !== null && (await (found ? this.queue.landAnyway(item) : this.queue.land(item)))) {
      await this.store.load(true);
    }
  }

  /**
   * Send to agent op een kaart in de merge-wachtrij: de opdracht om te herstellen wat de wachtrij
   * vond. Draait de agent in een terminal van de app, dan zet Go hem daar in, en toont het paneel
   * die terminal. Anders, of als Claude Code hem niet aannam, gaat hij naar het klembord.
   */
  async sendToAgent(item: QueueItem): Promise<void> {

    const delivery = await this.queue.sendFeedback(item);

    if (delivery === null) {
      return;
    }

    const agent = this.agents.nameAt(item.path);

    this.agentDelivery.deliver(delivery, {
      sent: `Sent what the merge queue found to ${agent} in ${item.name}. When it reports done, the queue tests it again.`,
      what: `the request for ${item.name}`,
      copied: `Copied the request for ${item.name}: paste it into its ${agent} session. An agent can also read it with get_queue_feedback.`,
      refused: `${agent} in ${item.name} did not take the request; it may be asking you something. The request is on the clipboard: `
        + 'if it is not in its input yet, paste it there when it is ready.',
    });
  }

  /**
   * Reject op een kaart in de merge-wachtrij: de branch gaat uit de rij, en wat de gebruiker ervan
   * vond wordt een gebeurtenis van de leerlus. De reden mag leeg blijven. De branch en de worktree
   * blijven bestaan.
   */
  async reject(item: QueueItem): Promise<void> {

    const answer = await prompt(this.dialog, {
      title: `Reject ${item.name}`,
      label: 'What was wrong with it? (optional)',
      hint: 'The branch leaves the queue and stays as it is. Your words are kept on this computer.',
      checkbox: { label: 'Make a rule from this', value: false },
      confirm: 'Reject',
      command: true,
      optional: true,
    });

    if (answer !== null && (await this.queue.reject(item, answer.value))) {
      this.toasts.success(`Rejected ${item.name}. It is out of the merge queue.`);

      if (answer.checked && answer.value !== '') {
        await makeRule(this.dialog, this.lessons, answer.value);
      }
    }
  }

  /** Van de falende tests van een kaart een regel voor CLAUDE.md maken. */
  async ruleFromFailures(item: QueueItem): Promise<void> {

    const noted = this.lessons.events().find((event) => event.kind === 'failed' && event.branch === item.branch);

    await makeRule(this.dialog, this.lessons, noted?.note ?? item.feedback);
  }

  /** Noteert bij een herstelronde van een kaart wat de agent verkeerd deed; de branch blijft in de rij. */
  async noteRound(item: QueueItem): Promise<void> {

    const answer = await prompt(this.dialog, {
      title: `Note a correction for ${item.name}`,
      label: 'What did the agent do wrong?',
      hint: 'Kept on this computer next to your rejections.',
      checkbox: { label: 'Make a rule from this', value: false },
      confirm: 'Note',
      command: true,
    });

    if (answer !== null && (await this.queue.noteRound(item, answer.value))) {
      this.toasts.success(`Noted the correction for ${item.name}.`);

      if (answer.checked) {
        await makeRule(this.dialog, this.lessons, answer.value);
      }
    }
  }
}
