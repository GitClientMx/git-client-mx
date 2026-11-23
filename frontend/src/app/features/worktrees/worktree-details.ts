import { Clipboard } from '@angular/cdk/clipboard';
import { CdkMenu, CdkMenuItem } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, computed, inject, input, signal } from '@angular/core';

import { FileNavigation } from '../../core/state/file-navigation';
import { SemanticStore } from '../../core/state/semantic-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { CommitFile, WorktreeInfo } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { DiffPanel } from '../../shared/diff/diff-panel';
import { fileBadge } from '../../shared/file-badge';
import { FileItem, Files } from '../../shared/files/files';
import { Icon } from '../../shared/ui/icon';
import { Splitter } from '../../shared/ui/splitter';
import { boundaryChange } from './boundaries';
import { RequestStatus } from '../requests/request-status';
import { HandoverButton } from './handover-button';
import { PromptTimeline } from './prompt-timeline';
import { semanticTitle } from './semantic-text';
import { WorktreeActions } from './worktree-actions';
import { WorktreeStateLabel } from './worktree-state';
import { divergenceText, timeAgo } from './worktree-text';
import { plural } from '../../shared/format';

/**
 * De gekozen worktree: waar hij staat, wat de agent meldde, met welke branches hij zou
 * conflicteren, en wat zijn branch veranderde sinds hij van de basis afsplitste, met de diff.
 * Dat zijn de commits: wat de agent nog niet committe, staat in de worktree zelf (Open as tab).
 * In de kop de acties: als tab openen, Claude Code starten, mergen in de basis en weghalen.
 */
@Component({
  selector: 'app-worktree-details',
  imports: [CdkMenu, CdkMenuItem, DiffPanel, Files, HandoverButton, Icon, PromptTimeline, RequestStatus, Splitter, WorktreeStateLabel],
  templateUrl: './worktree-details.html',
  styleUrl: './worktree-details.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class WorktreeDetails {

  protected readonly store = inject(WorktreeStore);
  protected readonly actions = inject(WorktreeActions);
  protected readonly navigation = inject(FileNavigation);
  protected readonly clipboard = inject(Clipboard);
  protected readonly semantic = inject(SemanticStore);

  readonly worktree = input.required<WorktreeInfo>();

  protected readonly semanticTitle = semanticTitle;
  /** De waarschuwingen van de semantische controle waarin deze worktree een kant is. */
  protected readonly semanticWarnings = computed(() => this.semantic.warningsOf(this.worktree()));

  protected readonly divergence = divergenceText;
  protected readonly plural = plural;
  protected readonly boundaryChange = boundaryChange;
  protected readonly filesWidth = signal(280);
  /** De basis bij naam, of HEAD als die detached is. */
  protected readonly base = this.actions.base;
  protected readonly filesErrorMessage = errorText(this.store.filesError);
  protected readonly diffLabel = computed(() => this.worktree().branch || this.worktree().head.slice(0, 7));

  protected ago(date: Date): string {

    return timeAgo(date, this.store.loadedAt());
  }

  /** De bestanden voor de gedeelde lijst. */
  protected readonly items = computed<FileItem<CommitFile>[]>(() =>
    (this.store.files() ?? []).map((file) => ({ path: file.path, origPath: file.origPath, badge: fileBadge(file.change, file.origPath), lines: file.lines, source: file })),
  );

  /** De gedeelde lijst geeft het pad van het gekozen bestand. */
  protected chooseByPath(path: string): void {

    const file = this.store.files()?.find((f) => f.path === path);

    if (file !== undefined) {
      this.store.selectFile(file);
    }
  }
}
