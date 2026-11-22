import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, viewChild } from '@angular/core';
import { RouterLink } from '@angular/router';

import { Area, ChangesStore } from '../../core/state/changes-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { StashStore } from '../../core/state/stash-store';
import { SyncStore } from '../../core/state/sync-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { OperationKind } from '../../core/wails/backend';
import { DiffPanel } from '../../shared/diff/diff-panel';
import { DossierLayout } from '../../shared/dossier/dossier-layout';
import { EvidenceCard } from '../../shared/dossier/evidence-card';
import { plural } from '../../shared/format';
import { Icon } from '../../shared/ui/icon';
import { CommitPanel } from '../changes/commit-panel';
import { FileList } from '../changes/file-list';
import { stashChanges } from '../stash/stash-dialog';
import { workCounts, workEvidence, workSteps } from './work-evidence';

/**
 * Het Your work-dossier (docs/ONTWERP-DOSSIERS.md, Your work): het eigen werk in de werkmap van deze
 * tab. Links wat in de commit gaat en wat nog niet, met het commitbericht eronder; in het midden de
 * diff van het gekozen bestand; rechts het bewijs (een agent die dezelfde bestanden verandert, de
 * stand tegenover de remote, geparkeerd werk); onderaan Park everything…, Changes en de commit, of
 * Push als alles gecommit is.
 *
 * Gebouwd op Changes: dezelfde bestandenlijst (stagen en unstagen), hetzelfde commitpaneel (met
 * Suggest with Claude, de geheimwaarschuwing, amend en fixup), en de push van de sync-balk. Regels
 * los stagen kan in Changes; daar gaat Line by line in Changes heen.
 */
@Component({
  selector: 'app-work-dossier',
  imports: [CommitPanel, DiffPanel, DossierLayout, EvidenceCard, FileList, Icon, RouterLink],
  templateUrl: './work-dossier.html',
  styleUrl: './work-dossier.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class WorkDossier {

  protected readonly changes = inject(ChangesStore);
  protected readonly sync = inject(SyncStore);
  protected readonly stash = inject(StashStore);
  private readonly worktrees = inject(WorktreeStore);
  private readonly repositories = inject(RepositoryStore);
  private readonly dialog = inject(Dialog);

  /** Het commitpaneel zonder eigen knop: de commit staat in de beslissing. */
  protected readonly panel = viewChild(CommitPanel);

  protected readonly counts = computed(() => workCounts(this.changes.status()));
  protected readonly steps = computed(() => workSteps(this.changes.status()));
  protected readonly evidence = computed(() =>
    workEvidence({
      status: this.changes.status(),
      current: this.worktrees.worktrees().find((worktree) => worktree.current) ?? null,
      stashes: this.stash.stashes(),
    }),
  );
  protected readonly branch = computed(() => {
    const head = this.repositories.repository()?.head;

    return head === undefined || head.detached ? '' : head.branch;
  });
  protected readonly title = computed(() => (this.branch() === '' ? 'Your work' : `Your work on ${this.branch()}`));
  protected readonly subtitle = computed(() => {
    const status = this.changes.status();
    const { changed, staged } = this.counts();

    if (status === null) {
      return '';
    }

    const parts = [changed === 0 ? 'Nothing to commit' : `${plural(changed, 'changed file')}, ${staged} staged`];

    if (status.upstream !== '') {
      parts.push(status.upstream);
    }

    return parts.join(' · ');
  });
  /** Links in de beslissing: wat er nog openstaat. */
  protected readonly openText = computed(() => {
    const status = this.changes.status();
    const { changed, staged } = this.counts();

    if (status === null) {
      return 'Loading your changes…';
    }

    if (changed > 0) {
      return staged === 0 ? 'Tick the files that go in the commit' : `${plural(staged, 'file')} in the commit · ${changed - staged} not`;
    }

    if (status.ahead > 0) {
      return `${plural(status.ahead, 'commit')} to push`;
    }

    return 'Everything is committed and pushed';
  });
  protected readonly hasChanges = computed(() => this.counts().changed > 0);
  /** Een merge, rebase, cherry-pick of revert loopt: dan rondt het conflict-dossier af, niet een commit hier. */
  protected readonly operationRunning = computed(() => {
    const kind = this.changes.status()?.operation.kind ?? OperationKind.OperationNone;

    return kind !== OperationKind.OperationNone && kind !== OperationKind.OperationBisect;
  });
  protected readonly canStash = computed(() => this.hasChanges() && this.changes.conflicted().length === 0 && !this.stash.busy());
  protected readonly canPush = computed(() => (this.changes.status()?.ahead ?? 0) > 0 && (this.changes.status()?.upstream ?? '') !== '' && !this.sync.busy());

  constructor() {

    inject(DestroyRef).onDestroy(this.worktrees.watch());
    void this.changes.refresh();
  }

  /** Het pad dat in deze lijst gekozen is, of `null`. */
  protected selected(area: Area): string | null {

    const selection = this.changes.selection();

    return selection?.area === area ? selection.path : null;
  }

  protected choose(area: Area, path: string): void {

    this.changes.select({ path, area });
  }

  protected stage(paths: string[]): Promise<boolean> {

    return this.changes.stage(paths);
  }

  protected unstage(paths: string[]): Promise<boolean> {

    return this.changes.unstage(paths);
  }

  /** Park everything…: alles in een stash, na de vraag van Changes. */
  protected park(): Promise<boolean> {

    return stashChanges(this.dialog, this.stash, this.changes);
  }

  /** De commit met het bericht uit het paneel. */
  protected commit(): Promise<void> {

    return this.panel()?.submit() ?? Promise.resolve();
  }

  /** Push: wat de sync-balk ook doet. */
  protected push(): Promise<boolean> {

    return this.sync.push();
  }
}
