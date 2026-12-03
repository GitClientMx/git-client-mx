import { Dialog } from '@angular/cdk/dialog';
import { Injectable, inject } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { toAppError } from '../../core/wails/app-error';
import { Backend, RequestInfo } from '../../core/wails/backend';
import { describeForgeAction } from '../../core/wails/error-messages';
import { confirmForgeAction } from './forge-action-dialog';
import { shortHash } from '../../shared/format';

/** Wat een handeling op de forge opleverde: een regel voor de gebruiker, en of de forge veranderde. */
export interface ActionOutcome {
  message: string;
  /** De forge is veranderd: de stand van de request moet opnieuw gelezen worden. */
  changed: boolean;
  failed: boolean;
}

/** De regels waar een reactie op de forge bij hoort: dezelfde als bij een lokaal gesprek. */
export interface LineSpot {
  path: string;
  line: number;
  /** De laatste regel van een bereik; 0 voor één regel. */
  endLine: number;
  /** `new` of `old`. */
  side: string;
  /** Wat al in het veld staat, zoals de tekst van een lokaal gesprek. */
  text: string;
}

/** De request en de plek ("codeberg.org/team/app") in woorden, voor de bevestigingen. */
function requestLabel(info: RequestInfo): string {

  return `${info.name} #${info.number} "${info.title}"`;
}

function place(info: RequestInfo): string {

  return info.where === '' ? 'the forge' : info.where;
}

/**
 * De handelingen op een pull of merge request die iets op de forge veranderen (H1): mergen en daarna de branch opruimen.
 * Elke handeling vraagt eerst om een bevestiging die zegt wat er gebeurt en waar, en geeft `null` als de gebruiker annuleert.
 * Een weigering van de forge komt met zijn reden terug; een token zonder recht met het recht dat mist.
 */
@Injectable({ providedIn: 'root' })
export class RequestActions {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly dialog = inject(Dialog);

  /**
   * Merget de request, met de manier die de gebruiker kiest uit wat de forge toestaat, en biedt daarna aan de branch op te ruimen.
   */
  async merge(info: RequestInfo): Promise<ActionOutcome | null> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return null;
    }

    try {
      const options = await this.backend.mergeOptions(root);

      if (!options.supported) {
        return { message: `This forge cannot merge a ${info.name} from the app. Open it on the forge.`, changed: false, failed: true };
      }

      if (!options.hasToken) {
        return { message: 'The app has no token for this forge. Add one under Settings → Forge tokens to merge from here.', changed: false, failed: true };
      }

      if (options.methods.length === 0) {
        return { message: 'The repository allows no way of merging. Change that in its settings on the forge.', changed: false, failed: true };
      }

      const picked = await confirmForgeAction(this.dialog, {
        title: `Merge ${info.name}…`,
        summary: [
          `Merge ${requestLabel(info)} (${info.head} into ${info.base}) on ${place(info)}.`,
          'This changes the repository on the forge and cannot be undone from here.',
        ].join('\n'),
        choices: {
          label: 'How to merge',
          options: options.methods.map((method) => ({ value: method.id, label: method.label, description: method.description })),
          value: options.methods.some((method) => method.id === options.default) ? options.default : options.methods[0].id,
        },
        note: options.note === '' ? undefined : options.note,
        confirm: 'Merge',
        danger: true,
      });

      if (picked === null) {
        return null;
      }

      const result = await this.backend.mergeRequest(root, info.number, picked.choice, info.headSha);

      if (!result.merged) {
        return {
          message: `The forge accepted the merge of ${requestLabel(info)} but has not merged it yet: it waits for the checks. Refresh later.`,
          changed: true,
          failed: false,
        };
      }

      return { message: `Merged ${requestLabel(info)} into ${info.base} on ${place(info)}.${await this.offerCleanup(root, info)}`, changed: true, failed: false };
    } catch (error) {
      return { message: describeForgeAction(toAppError(error)), changed: false, failed: true };
    }
  }

  /** Zet een algemene reactie onder de request, na een bevestiging die zegt waar hij komt. */
  async comment(info: RequestInfo): Promise<ActionOutcome | null> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return null;
    }

    const picked = await confirmForgeAction(this.dialog, {
      title: 'Comment on the request',
      summary: [
        `Post a comment under ${requestLabel(info)} on ${place(info)}.`,
        `Everyone who can see the ${info.name} can read it, and under your name.`,
      ].join('\n'),
      text: { label: 'Your comment', required: true },
      confirm: 'Post comment',
    });

    if (picked === null) {
      return null;
    }

    try {
      await this.backend.commentOnRequest(root, info.number, picked.text);

      return { message: `Posted your comment under ${info.name} #${info.number} on ${place(info)}.`, changed: true, failed: false };
    } catch (error) {
      return { message: describeForgeAction(toAppError(error)), changed: false, failed: true };
    }
  }

  /** Antwoordt op een gesprek van de request, na een bevestiging die zegt waar het antwoord komt. */
  async reply(info: RequestInfo, thread: { id: string; where: string }): Promise<ActionOutcome | null> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return null;
    }

    const picked = await confirmForgeAction(this.dialog, {
      title: 'Reply to the conversation',
      summary: [
        `Reply to the conversation at ${thread.where} of ${requestLabel(info)} on ${place(info)}.`,
        `Everyone who can see the ${info.name} can read it, and under your name.`,
      ].join('\n'),
      text: { label: 'Your reply', required: true },
      confirm: 'Post reply',
    });

    if (picked === null) {
      return null;
    }

    try {
      await this.backend.replyToThread(root, info.number, thread.id, picked.text);

      return { message: `Posted your reply at ${thread.where} on ${place(info)}.`, changed: true, failed: false };
    } catch (error) {
      return { message: describeForgeAction(toAppError(error)), changed: false, failed: true };
    }
  }

  /**
   * Zet een reactie bij een regel op de pull of merge request van `branch`, vanuit Compare of vanuit een lokaal gesprek. Zoekt de
   * request eerst op de forge; is er geen, of kan de forge het niet, dan zegt de uitkomst dat. De bevestiging noemt bestand, regel en request.
   */
  async commentOnLine(branch: string, spot: LineSpot): Promise<ActionOutcome | null> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return null;
    }

    try {
      const [info, abilities] = await Promise.all([this.backend.pullRequestStatus(root, branch), this.backend.requestAbilities(root)]);

      if (!info.supported || !abilities.lineComment) {
        return { message: 'This forge cannot take a comment on a line from the app. Comment on it on the forge.', changed: false, failed: true };
      }

      if (!info.found) {
        return { message: `There is no ${info.name} for ${branch} yet, so there is nothing to comment on. Create it first.`, changed: false, failed: true };
      }

      if (!abilities.hasToken) {
        return { message: 'The app has no token for this forge. Add one under Settings → Forge tokens to comment from here.', changed: false, failed: true };
      }

      const where = spot.endLine > spot.line ? `lines ${spot.line} to ${spot.endLine}` : `line ${spot.line}`;
      const picked = await confirmForgeAction(this.dialog, {
        title: 'Comment on the forge',
        summary:
          `Post a comment on ${spot.path}, ${where}${spot.side === 'old' ? ' (old version)' : ''} of ${requestLabel(info)} on ${place(info)}.
` +
          `It goes on the version the forge has (${shortHash(info.headSha) || 'the pushed tip'}), under your name. Push first if this branch is ahead.`,
        text: { label: 'Your comment', value: spot.text, required: true },
        confirm: 'Post comment',
      });

      if (picked === null) {
        return null;
      }

      await this.backend.commentOnLine(root, info.number, spot.path, spot.line, spot.endLine, spot.side, picked.text, info.headSha);

      return { message: `Posted your comment on ${spot.path}, ${where} of ${info.name} #${info.number} on ${place(info)}.`, changed: true, failed: false };
    } catch (error) {
      return { message: describeForgeAction(toAppError(error)), changed: false, failed: true };
    }
  }

  /** Keurt de request goed, na een bevestiging die zegt wat er gebeurt en waar. */
  async approve(info: RequestInfo): Promise<ActionOutcome | null> {

    return this.review(info, 'approve');
  }

  /** Vraagt om wijzigingen, met een toelichting die verplicht is, na een bevestiging. */
  async requestChanges(info: RequestInfo): Promise<ActionOutcome | null> {

    return this.review(info, 'changes');
  }

  private async review(info: RequestInfo, verdict: 'approve' | 'changes'): Promise<ActionOutcome | null> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return null;
    }

    const approve = verdict === 'approve';
    const picked = await confirmForgeAction(this.dialog, {
      title: approve ? `Approve ${info.name}` : 'Request changes',
      summary: (approve
        ? [
          `Approve ${requestLabel(info)} on ${place(info)} as the account of your token.`,
          `Your approval counts for the version you see now (${shortHash(info.headSha) || 'the latest'}) and is visible to everyone.`,
        ]
        : [
          `Ask for changes on ${requestLabel(info)} on ${place(info)} as the account of your token.`,
          'The author sees your explanation, and the forge may block the merge until you approve.',
        ]).join('\n'),
      text: { label: approve ? 'Comment (optional)' : 'What should change?', required: !approve },
      confirm: approve ? 'Approve' : 'Request changes',
    });

    if (picked === null) {
      return null;
    }

    try {
      const outcome = await this.backend.reviewRequest(root, info.number, verdict, picked.text, info.headSha);
      const text = approve ? `Approved ${requestLabel(info)} on ${place(info)}.` : `Asked for changes on ${requestLabel(info)} on ${place(info)}.`;

      return { message: outcome.note === '' ? text : `${text} ${outcome.note}`, changed: true, failed: false };
    } catch (error) {
      return { message: describeForgeAction(toAppError(error)), changed: false, failed: true };
    }
  }

  /** Biedt aan de branch van een gemergede request op te ruimen, op de forge en hier; geeft een zin voor wat er gebeurde. */
  private async offerCleanup(root: string, info: RequestInfo): Promise<string> {

    if (info.head === '' || info.head === info.base) {
      return '';
    }

    const picked = await confirmForgeAction(this.dialog, {
      title: 'Clean up the branch?',
      summary: `${info.name} #${info.number} is merged. The branch ${info.head} is no longer needed.`,
      checks: [
        { value: 'remote', label: `Remove ${info.head} on ${place(info)}`, checked: true },
        { value: 'local', label: `Remove ${info.head} in this repository`, checked: true },
      ],
      confirm: 'Remove',
    });

    if (picked === null || picked.checks.length === 0) {
      return '';
    }

    const done: string[] = [];

    if (picked.checks.includes('remote')) {
      try {
        await this.backend.deleteRequestBranch(root, info.head);
        done.push(`removed ${info.head} on ${place(info)}`);
      } catch (error) {
        done.push(`could not remove it on the forge: ${describeForgeAction(toAppError(error))}`);
      }
    }

    if (picked.checks.includes('local')) {
      try {
        const result = await this.backend.deleteBranches(root, [info.head]);

        done.push(result.failed.length === 0 ? `removed ${info.head} here` : `could not remove it here: ${result.failed[0].error}`);
      } catch (error) {
        done.push(`could not remove it here: ${describeForgeAction(toAppError(error))}`);
      }
    }

    return ` Cleanup: ${done.join('; ')}.`;
  }
}
