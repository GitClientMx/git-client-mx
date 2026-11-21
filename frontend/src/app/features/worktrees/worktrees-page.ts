import { Clipboard } from '@angular/cdk/clipboard';
import { Dialog } from '@angular/cdk/dialog';
import { CdkContextMenuTrigger, CdkMenu, CdkMenuItem } from '@angular/cdk/menu';
import { NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, signal } from '@angular/core';

import { BoundaryStore } from '../../core/state/boundary-store';
import { ForgeStore } from '../../core/state/forge-store';
import { LessonStore } from '../../core/state/lesson-store';
import { MergeQueueStore } from '../../core/state/merge-queue-store';
import { OperationStore } from '../../core/state/operation-store';
import { SemanticStore } from '../../core/state/semantic-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { WorktreeGroup, WorktreeInfo } from '../../core/wails/backend';
import { describeError, errorText } from '../../core/wails/error-messages';
import { Icon } from '../../shared/ui/icon';
import { Splitter } from '../../shared/ui/splitter';
import { AttemptGroup } from './attempt-group';
import { firstLine } from './attempt-text';
import { boundaryLine, boundaryText } from './boundaries';
import { editBoundaries } from './boundaries-dialog';
import { Lessons } from './lessons';
import { PromptLibrary } from './prompt-library';
import { MergeQueue } from './merge-queue';
import { Routines } from './routines';
import { TaskQueue } from './task-queue';
import { queueState } from './merge-queue-text';
import { semanticShort, semanticStatus } from './semantic-text';
import { WorktreeActions } from './worktree-actions';
import { WorktreeDetails } from './worktree-details';
import { WorktreeStateLabel } from './worktree-state';
import { divergenceText, editingText, timeAgo } from './worktree-text';
import { plural } from '../../shared/format';
import { ErrorBanner } from '../../shared/ui/error-banner';

/**
 * Een rij in de lijst: een worktree, of een opdracht met meer pogingen (Best-of-N) met die
 * pogingen eronder.
 */
interface ListRow {
  worktree: WorktreeInfo | null;
  group: WorktreeGroup | null;
  attempts: WorktreeInfo[];
}

/**
 * De agent-cockpit: alle worktrees van de repository, met wat de agent erin doet, hoe ver hij
 * voor of achter loopt op de branch van deze tab, en of hij met die branch of met een andere
 * agent zou conflicteren. Rechts de gekozen worktree met wat zijn branch veranderde.
 *
 * Bovenaan een nieuwe agent-worktree maken, het testcommando van de merge-wachtrij en de grenzen
 * voor agents, en de wachtrij zelf als er iets in staat; per worktree (menu of rechtsklik) openen
 * als tab, Claude Code erin starten, in de wachtrij zetten, mergen in de basis en weghalen.
 *
 * De pogingen van één opdracht (Best-of-N) staan samen onder die opdracht; kies je de opdracht,
 * dan staan ze rechts naast elkaar (AttemptGroup).
 *
 * Zolang de weergave open is, kijkt de store elke paar seconden opnieuw: wijzigingen die een
 * agent nog niet committe, meldt de watcher niet.
 */
@Component({
  selector: 'app-worktrees-page',
  imports: [
    AttemptGroup,
    ErrorBanner,
    CdkContextMenuTrigger,
    CdkMenu,
    CdkMenuItem,
    Icon,
    Lessons,
    MergeQueue,
    NgTemplateOutlet,
    PromptLibrary,
    Routines,
    Splitter,
    TaskQueue,
    WorktreeDetails,
    WorktreeStateLabel,
  ],
  templateUrl: './worktrees-page.html',
  styleUrl: './worktrees-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class WorktreesPage {

  protected readonly store = inject(WorktreeStore);
  protected readonly queue = inject(MergeQueueStore);
  protected readonly semantic = inject(SemanticStore);
  protected readonly semanticShort = semanticShort;
  /** Wat de knop van de semantische controle zegt; het commando zelf staat in de title. */
  protected readonly semanticLabel = computed(() => {
    const semantic = this.semantic;

    return semanticStatus(semantic.command(), semantic.pairs(), semantic.checking(), semantic.skipped());
  });
  protected readonly lessons = inject(LessonStore);
  protected readonly forge = inject(ForgeStore);
  protected readonly actions = inject(WorktreeActions);
  protected readonly operations = inject(OperationStore);
  protected readonly clipboard = inject(Clipboard);
  protected readonly boundaries = inject(BoundaryStore);
  private readonly dialog = inject(Dialog);

  protected readonly divergence = divergenceText;
  protected readonly editing = editingText;
  protected readonly plural = plural;
  protected readonly describe = describeError;
  protected readonly listWidth = signal(360);
  protected readonly errorMessage = errorText(this.store.error);
  protected readonly summary = computed(() => `${plural(this.store.worktrees().length, 'worktree')}, compared with ${this.actions.base()}`);
  /** Met het testcommando zelf: de knop zegt alleen of er een is, want een commando is vaak lang. */
  protected readonly testTitle = computed(() => {
    const command = this.queue.testCommand();

    return command ? `The command the merge queue runs on every trial merge:\n${command}` : 'The command the merge queue runs on every trial merge';
  });

  protected readonly queueState = queueState;
  protected readonly boundaryText = boundaryText;
  protected readonly boundariesLabel = computed(() => {
    const count = this.boundaries.boundaries().length;

    return count === 0 ? 'No boundaries' : plural(count, 'boundary', 'boundaries');
  });
  protected readonly boundariesTitle = computed(() => {
    const patterns = this.boundaries.boundaries().map((boundary) => boundary.pattern);
    const intro = 'Files agents should not change without your OK';

    return patterns.length === 0 ? intro : `${intro}:\n${patterns.join('\n')}`;
  });
  protected readonly firstLine = firstLine;

  /** De rijen van de lijst: een groep op de plek van zijn eerste poging, met alle pogingen eronder. */
  protected readonly rows = computed<ListRow[]>(() => {
    const rows: ListRow[] = [];
    const shown = new Set<string>();

    for (const worktree of this.store.worktrees()) {
      const group = this.store.groupOf(worktree);

      if (group === null) {
        rows.push({ worktree, group: null, attempts: [] });
      } else if (!shown.has(group.name)) {
        shown.add(group.name);
        rows.push({ worktree: null, group, attempts: this.store.attemptsOf(group) });
      }
    }

    return rows;
  });

  constructor() {

    const destroyRef = inject(DestroyRef);

    destroyRef.onDestroy(this.store.watch());
    destroyRef.onDestroy(this.queue.watch());
    destroyRef.onDestroy(this.semantic.watch());
  }

  /** Hoe lang geleden, gerekend vanaf het laatste laden van de lijst. */
  protected ago(date: Date): string {

    return timeAgo(date, this.store.loadedAt());
  }

  /** De bestanden binnen een grens met hun reden, voor de tooltip in de lijst. */
  protected boundaryLines(worktree: WorktreeInfo): string {

    return worktree.boundaries.map(boundaryLine).join('\n');
  }

  /** Opent de grenzen voor agents van deze repository. */
  protected editBoundaries(): Promise<boolean> {

    return editBoundaries(this.dialog);
  }

  /** Kiest een worktree, maar niet opnieuw: dat zou zijn bestanden opnieuw laden. */
  protected choose(worktree: WorktreeInfo): void {

    if (worktree.path !== this.store.selected()?.path) {
      this.store.select(worktree.path);
    }
  }
}
