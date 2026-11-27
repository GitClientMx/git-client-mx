import { Dialog } from '@angular/cdk/dialog';
import { Injectable, inject, signal } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { toAppError } from '../../core/wails/app-error';
import { Backend, FileDiff } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { DiffMenuAction } from '../../shared/diff/diff-panel';
import { DiffLines } from '../../shared/diff/diff-rows';
import { prompt } from '../../shared/ui/prompt-dialog';
import { LineSpot, RequestActions } from '../requests/request-actions';
import { reviewTarget } from './review-target';

/**
 * Commentaar bij regels van de diff van een branch (nice 65): de actie "Comment on these lines" in het contextmenu van de
 * diff. Het commentaar wordt lokaal bij de branch bewaard; Send to agent staat in het merge-dossier (zie LocalReview).
 */
@Injectable({ providedIn: 'root' })
export class ReviewComments {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly dialog = inject(Dialog);
  private readonly requests = inject(RequestActions);

  /** Wat de laatste keer gebeurde, voor een regel naast de diff; leeg als er niets te melden is. */
  readonly notice = signal('');
  /** Telt de bewaarde gesprekken: lijsten die gesprekken tonen lezen opnieuw als dit verandert. */
  readonly saved = signal(0);

  /**
   * De actie om commentaar te schrijven bij de geselecteerde regels van `path` in `diff`, voor `branch`; geen actie
   * zonder regels. Een fout of een bewaard commentaar komt in `notice`.
   */
  actions(branch: string, path: string, diff: FileDiff | null, lines: DiffLines): DiffMenuAction[] {

    const target = diff === null ? null : reviewTarget(diff, lines);

    if (target === null) {
      return [];
    }

    const many = target.endLine > 0;

    const hint = many ? `${target.line} to ${target.endLine}` : `${target.line}`;

    return [
      {
        label: many ? 'Comment on these lines…' : 'Comment on this line…',
        icon: 'plus',
        hint,
        run: () => void this.write(branch, path, target),
      },
      {
        label: 'Comment on the pull request…',
        icon: 'plus',
        hint,
        run: () => void this.postToForge(branch, { path, line: target.line, endLine: target.endLine, side: target.side, text: '' }),
      },
    ];
  }

  /** Zet een reactie bij deze regels op de pull of merge request van de branch, na een bevestiging. */
  private async postToForge(branch: string, spot: LineSpot): Promise<void> {

    const outcome = await this.requests.commentOnLine(branch, spot);

    if (outcome !== null) {
      this.notice.set(outcome.message);
    }
  }

  private async write(branch: string, path: string, target: NonNullable<ReturnType<typeof reviewTarget>>): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    const lines = target.endLine > 0 ? `lines ${target.line} to ${target.endLine}` : `line ${target.line}`;
    const result = await prompt(this.dialog, {
      title: 'Comment for the agent',
      label: `On ${path}, ${lines} (${branch})`,
      confirm: 'Save comment',
      hint: 'Saved with the branch on this computer. Send it to the agent from the merge dossier.',
      command: true,
    });

    if (result === null || result.value.trim() === '') {
      return;
    }

    try {
      await this.backend.addLocalReviewComment(root, branch, path, target.line, target.endLine, target.side, target.code, result.value);
      this.saved.update((count) => count + 1);
      this.notice.set(`Comment saved with ${branch}. Send it to the agent from its merge dossier.`);
    } catch (error) {
      this.notice.set(describeError(toAppError(error)));
    }
  }
}
