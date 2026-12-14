import { Dialog } from '@angular/cdk/dialog';
import { CdkContextMenuTrigger, CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, effect, inject, input, signal, untracked } from '@angular/core';

import { BoundaryStore } from '../../core/state/boundary-store';
import { ForgeStore } from '../../core/state/forge-store';
import { GoldenStore } from '../../core/state/golden-store';
import { LessonStore } from '../../core/state/lesson-store';
import { MergeQueueStore } from '../../core/state/merge-queue-store';
import { OperationStore } from '../../core/state/operation-store';
import { PromptStore } from '../../core/state/prompt-store';
import { RoutineStore } from '../../core/state/routine-store';
import { ScheduleStore } from '../../core/state/schedule-store';
import { SemanticStore } from '../../core/state/semantic-store';
import { TaskQueueStore } from '../../core/state/task-queue-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { QueueState, WorktreeGroup, WorktreeInfo } from '../../core/wails/backend';
import { describeError, errorText } from '../../core/wails/error-messages';
import { plural, timeAgo } from '../../shared/format';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { Icon, IconName } from '../../shared/ui/icon';
import { Splitter } from '../../shared/ui/splitter';
import { NoteSuggestions } from '../settings/note-suggestions';
import { AttemptGroup } from './attempt-group';
import { editBoundaries } from './boundaries-dialog';
import { Golden } from './golden';
import { runScore } from './golden-text';
import { Lessons } from './lessons';
import { MergeQueue } from './merge-queue';
import { wslLabel } from './merge-queue-text';
import { PromptLibrary } from './prompt-library';
import { Routines } from './routines';
import { Scheduled } from './scheduled';
import { momentText } from './scheduled-text';
import { TaskQueue } from './task-queue';
import { WorktreeActions } from './worktree-actions';
import { WorktreeDetails } from './worktree-details';
import { RowLook, SECTION_ORDER, SECTION_TITLE, SECTION_TONE, SectionKey, groupLine, groupSection, rowLook, sectionOf } from './worktree-sections';
import { readStored, writeStored } from '../../shared/storage';
import { CopyText } from '../../shared/ui/copy-text';
import { QueueSettingsActions } from './queue-settings-actions';
import { TaskActions } from './task-actions';
import { PullRequestActions } from './pull-request-actions';
import { AgentLaunchActions } from './agent-launch-actions';

/** Een bord rond de agents, rechts in plaats van een worktree. */
export type BoardKey = 'queue' | 'tasks' | 'routines' | 'scheduled' | 'library' | 'lessons' | 'golden';

/** De borden, voor `?show=` in de route. */
const BOARDS: readonly BoardKey[] = ['queue', 'tasks', 'routines', 'scheduled', 'library', 'lessons', 'golden'];

/** Een rij in de lijst: een worktree, of een opdracht met pogingen (Best-of-N) met die pogingen eronder. */
interface ListRow {
  key: string;
  worktree: WorktreeInfo | null;
  group: WorktreeGroup | null;
  look: RowLook;
  /** Een poging onder zijn opdracht: ingesprongen. */
  child: boolean;
  when: string;
}

interface ListSection {
  key: SectionKey;
  title: string;
  tone: string;
  rows: ListRow[];
}

/** Een bord in het lijstje Around the agents. */
interface BoardRow {
  key: BoardKey;
  name: string;
  icon: IconName;
  hint: string;
  tone: 'muted' | 'success' | 'danger';
}

const LIST_WIDTH_KEY = 'worktrees-list-width';

/**
 * Worktrees (canvas D10 en D11): alle worktrees van de repository, op wat ze van je vragen.
 *
 * Bovenaan één zin over alle worktrees, en rechts wat je hier begint: Checks (wat de merge-wachtrij
 * controleert), Queue task… en New agent…. Links de worktrees in secties (Needs you, Ready,
 * Working, Other), elk met één regel en hoogstens één chip; daaronder de borden rond de agents
 * (merge-wachtrij, takenrij, routines, promptbibliotheek, lessen). Rechts de gekozen worktree als
 * dossier, de pogingen van een opdracht naast elkaar, of het gekozen bord.
 *
 * Zolang de weergave open is, kijkt de store elke paar seconden opnieuw: wijzigingen die een
 * agent nog niet committe, meldt de watcher niet.
 */
@Component({
  selector: 'app-worktrees-page',
  imports: [
    AttemptGroup,
    CdkContextMenuTrigger,
    CdkMenu,
    CdkMenuItem,
    CdkMenuTrigger,
    ErrorBanner,
    Icon,
    Golden,
    Lessons,
    MergeQueue,
    NoteSuggestions,
    NgTemplateOutlet,
    PromptLibrary,
    Routines,
    Scheduled,
    Splitter,
    TaskQueue,
    WorktreeDetails,
  ],
  templateUrl: './worktrees-page.html',
  styleUrl: './worktrees-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class WorktreesPage {

  protected readonly store = inject(WorktreeStore);
  protected readonly queue = inject(MergeQueueStore);
  protected readonly semantic = inject(SemanticStore);
  protected readonly lessons = inject(LessonStore);
  protected readonly golden = inject(GoldenStore);
  protected readonly prompts = inject(PromptStore);
  protected readonly tasks = inject(TaskQueueStore);
  protected readonly routines = inject(RoutineStore);
  protected readonly schedule = inject(ScheduleStore);
  protected readonly forge = inject(ForgeStore);
  protected readonly actions = inject(WorktreeActions);
  protected readonly queueSettings = inject(QueueSettingsActions);
  protected readonly taskActions = inject(TaskActions);
  protected readonly pullRequests = inject(PullRequestActions);
  protected readonly agentLaunch = inject(AgentLaunchActions);
  protected readonly operations = inject(OperationStore);
  protected readonly copyText = inject(CopyText);
  protected readonly boundaries = inject(BoundaryStore);
  private readonly dialog = inject(Dialog);

  protected readonly describe = describeError;
  protected readonly listWidth = signal(Number(readStored(LIST_WIDTH_KEY)) || 320);
  protected readonly errorMessage = errorText(this.store.error);

  /** Het bord dat rechts staat; `null` toont de gekozen worktree. */
  protected readonly board = signal<BoardKey | null>(null);
  /** Een bord om mee te openen, uit `?show=` in de route (bijvoorbeeld vanaf Dossiers: `lessons`). */
  readonly show = input<string>();

  /** De lijst in secties; een opdracht met pogingen staat in de sectie van de poging die het meest vraagt. */
  protected readonly sections = computed<ListSection[]>(() => {
    const rows = new Map<SectionKey, ListRow[]>(SECTION_ORDER.map((key) => [key, []]));
    const shown = new Set<string>();

    for (const worktree of this.store.worktrees()) {
      const group = this.store.groupOf(worktree);

      if (group === null) {
        rows.get(sectionOf(worktree, this.queue.itemOf(worktree)))?.push(this.row(worktree, false));
      } else if (!shown.has(group.name)) {
        shown.add(group.name);

        const attempts = this.store.attemptsOf(group);
        const section = groupSection(attempts.map((attempt) => sectionOf(attempt, this.queue.itemOf(attempt))));
        const tone = SECTION_TONE[section];

        rows.get(section)?.push({
          key: `group:${group.name}`,
          worktree: null,
          group,
          look: { icon: 'list', tone, line: groupLine(group), lineTone: 'muted', chip: { text: plural(group.attempts, 'attempt'), tone: 'muted', title: '' } },
          child: false,
          when: this.ago(group.created),
        });
        rows.get(section)?.push(...attempts.map((attempt) => this.row(attempt, true)));
      }
    }

    return SECTION_ORDER.map((key) => ({ key, title: SECTION_TITLE[key], tone: SECTION_TONE[key], rows: rows.get(key) ?? [] })).filter(
      (section) => section.rows.length > 0,
    );
  });

  /** Eén zin boven alles: hoeveel worktrees, en hoeveel daarvan van je vragen, klaar zijn of bezig. */
  protected readonly title = computed(() => plural(this.store.worktrees().length, 'worktree'));

  protected readonly summary = computed(() => {
    const count = (key: SectionKey): number =>
      this.store.worktrees().filter((worktree) => sectionOf(worktree, this.queue.itemOf(worktree)) === key).length;
    const parts = [
      count('needs') > 0 ? `${count('needs')} ${count('needs') === 1 ? 'needs' : 'need'} you` : '',
      count('working') > 0 ? `${count('working')} working` : '',
      count('ready') > 0 ? `${count('ready')} ready` : '',
      `compared with ${this.actions.base()}`,
    ];

    return parts.filter((part) => part !== '').join(' · ');
  });

  /** De borden rond de agents, met hun stand in een paar woorden. */
  protected readonly boards = computed<BoardRow[]>(() => {
    const items = this.queue.items();
    const ready = items.filter((item) => item.state === QueueState.QueueReady).length;
    const failed = items.filter((item) => item.state === QueueState.QueueFailed || item.state === QueueState.QueueConflict).length;
    const routines = this.routines.list()?.routines ?? [];
    let queueHint = 'empty';

    if (failed > 0) {
      queueHint = `${failed} failed`;
    } else if (ready > 0) {
      queueHint = `${ready} ready`;
    } else if (items.length > 0) {
      queueHint = `${items.length} waiting`;
    }

    return [
      { key: 'queue', name: 'Merge queue', icon: 'merge', hint: queueHint, tone: failed > 0 ? 'danger' : ready > 0 ? 'success' : 'muted' },
      { key: 'tasks', name: 'Task queue', icon: 'list', hint: this.tasks.tasks().length === 0 ? 'empty' : `${this.tasks.tasks().length} waiting`, tone: 'muted' },
      { key: 'routines', name: 'Routines', icon: 'refresh', hint: routines.length === 0 ? 'none' : String(routines.length), tone: 'muted' },
      { key: 'scheduled', name: 'Scheduled', icon: 'play', hint: this.scheduledHint(), tone: 'muted' },
      { key: 'library', name: 'Prompt library', icon: 'book', hint: plural(this.prompts.records().length, 'task'), tone: 'muted' },
      { key: 'lessons', name: 'Lessons', icon: 'eye', hint: plural(this.lessons.events().length, 'note'), tone: 'muted' },
      { key: 'golden', name: 'Golden set', icon: 'check', hint: this.goldenHint(), tone: 'muted' },
    ];
  });

  /** Wat het bord Golden set zegt: de score van de laatste run, een lopende run, of hoeveel taken erin zitten. */
  private goldenHint(): string {

    if (this.golden.running()) {
      return 'running';
    }

    const last = this.golden.runs()[0];

    if (last !== undefined) {
      return `${runScore(last).percent}%`;
    }

    const tasks = this.golden.tasks().length;

    return tasks === 0 ? 'none' : plural(tasks, 'task');
  }

  /** Wat het bord Scheduled in één woord zegt: gepauzeerd, het eerstvolgende uur, of leeg. */
  private scheduledHint(): string {

    const overview = this.schedule.value();

    if (overview === null || !overview.enabled) {
      return 'off';
    }

    if (overview.paused) {
      return 'paused';
    }

    const next = this.schedule.upcoming()[0];

    return next === undefined ? 'none' : (momentText(next.at, new Date()) ?? 'none');
  }

  /** Het testcommando in Checks, met waar het draait als dat WSL is; Off zonder commando. */
  protected readonly testsValue = computed(() => {
    const command = this.queue.testCommand();
    const where = wslLabel(this.queue.testEnvironment());

    if (command === '') {
      return 'Off';
    }

    return where === '' ? command : `${command} · ${where}`;
  });

  /** De stand van Checks in een paar woorden: wat aan staat. */
  protected readonly checksLabel = computed(() => {
    const on = [
      this.queue.testCommand() ? 'tests' : '',
      this.queue.autoFeedback() > 0 ? 'auto-send' : '',
      this.queue.skipRetest() ? 'no retest' : '',
      this.queue.nightOnly() ? 'night only' : '',
      this.queue.testRound() ? 'main tested on a schedule' : '',
      this.queue.speculativeDepth() > 1 ? 'test ahead' : '',
      this.semantic.command() ? 'build' : '',
      this.boundaries.boundaries().length > 0 ? plural(this.boundaries.boundaries().length, 'boundary', 'boundaries') : '',
    ].filter((part) => part !== '');

    if (on.length === 0) {
      return 'Checks: off';
    }

    // Alleen tests is het gewone geval: zeg dat de rest uit staat.
    return on.length === 1 && on[0] === 'tests' ? 'Checks: tests only' : `Checks: ${on.join(', ')}`;
  });

  constructor() {

    const destroyRef = inject(DestroyRef);

    destroyRef.onDestroy(this.store.watch());
    destroyRef.onDestroy(this.queue.watch());
    destroyRef.onDestroy(this.semantic.watch());

    // Vanaf een andere pagina met ?show= meteen dat bord; daarna kiest de gebruiker zelf.
    effect(() => {
      const wanted = this.show();

      if (wanted !== undefined && (BOARDS as readonly string[]).includes(wanted)) {
        untracked(() => this.board.set(wanted as BoardKey));
      }
    });
  }

  /** Hoe lang geleden, gerekend vanaf het laatste laden van de lijst. */
  protected ago(date: Date): string {

    return timeAgo(date, this.store.loadedAt());
  }

  /** Opent de grenzen voor agents van deze repository. */
  protected editBoundaries(): Promise<boolean> {

    return editBoundaries(this.dialog);
  }

  /** Kiest een worktree, maar niet opnieuw: dat zou zijn bestanden opnieuw laden. */
  protected choose(worktree: WorktreeInfo): void {

    this.board.set(null);

    if (worktree.path !== this.store.selected()?.path) {
      this.store.select(worktree.path);
    }
  }

  protected chooseGroup(group: WorktreeGroup): void {

    this.board.set(null);
    this.store.selectGroup(group.name);
  }

  protected isSelected(row: ListRow): boolean {

    if (this.board() !== null) {
      return false;
    }

    return row.group !== null ? row.group.name === this.store.selectedGroup()?.name : row.worktree?.path === this.store.selected()?.path && this.store.selectedGroup() === null;
  }

  protected setListWidth(width: number): void {

    this.listWidth.set(width);
    writeStored(LIST_WIDTH_KEY, String(width));
  }

  private row(worktree: WorktreeInfo, child: boolean): ListRow {

    return {
      key: worktree.path,
      worktree,
      group: null,
      look: rowLook({ worktree, queue: this.queue.itemOf(worktree), semantic: this.semantic.warningsOf(worktree), base: this.actions.base() }),
      child,
      when: worktree.current ? 'this tab' : this.ago(worktree.status?.at ?? worktree.lastActivity),
    };
  }
}
