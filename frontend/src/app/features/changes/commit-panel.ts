import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { ChangesStore } from '../../core/state/changes-store';
import { CommitStore } from '../../core/state/commit-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { describeError } from '../../core/wails/error-messages';
import { SUMMARY_HARD_LIMIT, SUMMARY_SOFT_LIMIT, composeMessage, splitMessage } from '../../shared/commit-message';

/**
 * Het commitbericht en de commitknop, onder de bestandenlijst. Ctrl+Enter commit.
 */
@Component({
  selector: 'app-commit-panel',
  templateUrl: './commit-panel.html',
  styleUrl: './commit-panel.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CommitPanel {

  protected readonly commits = inject(CommitStore);
  private readonly changes = inject(ChangesStore);
  private readonly repositories = inject(RepositoryStore);

  protected readonly summary = signal('');
  protected readonly description = signal('');
  protected readonly amend = signal(false);

  protected readonly softLimit = SUMMARY_SOFT_LIMIT;
  protected readonly hardLimit = SUMMARY_HARD_LIMIT;
  protected readonly countTitle = `Houd de samenvatting bij voorkeur onder ${SUMMARY_SOFT_LIMIT} tekens, en zeker onder ${SUMMARY_HARD_LIMIT}.`;
  protected readonly length = computed(() => this.summary().trim().length);

  private readonly head = computed(() => this.repositories.repository()?.head ?? null);

  /** Amend kan alleen als er al een commit is. */
  protected readonly canAmend = computed(() => this.head()?.unborn === false);
  protected readonly canCommit = computed(
    () => this.length() > 0 && !this.commits.committing() && !this.changes.busy() && (this.amend() || this.changes.staged().length > 0),
  );
  protected readonly buttonLabel = computed(() => {
    const head = this.head();

    if (this.commits.committing()) {
      return 'Bezig met committen…';
    }

    if (this.amend()) {
      return 'Laatste commit aanpassen';
    }

    return head?.detached === true || head === null ? 'Committen' : `Commit naar ${head.branch}`;
  });
  protected readonly errorMessage = computed(() => {
    const error = this.commits.error();

    return error === null ? null : describeError(error);
  });

  protected onInput(target: 'summary' | 'description', event: Event): void {

    const value = (event.target as HTMLInputElement | HTMLTextAreaElement).value;

    (target === 'summary' ? this.summary : this.description).set(value);
  }

  protected async onAmendChange(event: Event): Promise<void> {

    const checked = (event.target as HTMLInputElement).checked;

    this.amend.set(checked);

    // Bij aanpassen beginnen met het bestaande bericht, tenzij er al iets getypt is.
    if (checked && this.summary().trim() === '' && this.description().trim() === '') {
      const { summary, description } = splitMessage(await this.commits.lastMessage());

      this.summary.set(summary);
      this.description.set(description);
    }
  }

  protected onKeydown(event: KeyboardEvent): void {

    if (event.key === 'Enter' && (event.ctrlKey || event.metaKey)) {
      event.preventDefault();
      void this.commit();
    }
  }

  protected async commit(event?: Event): Promise<void> {

    event?.preventDefault();

    if (!this.canCommit()) {
      return;
    }

    if (await this.commits.commit(composeMessage(this.summary(), this.description()), this.amend())) {
      this.summary.set('');
      this.description.set('');
      this.amend.set(false);
    }
  }
}
