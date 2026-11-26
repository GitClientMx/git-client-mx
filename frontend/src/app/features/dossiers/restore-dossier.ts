import { Clipboard } from '@angular/cdk/clipboard';
import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, effect, inject, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';

import { BranchStore } from '../../core/state/branch-store';
import { LostFoundStore } from '../../core/state/lost-found-store';
import { SnapshotStore } from '../../core/state/snapshot-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { UndoStore } from '../../core/state/undo-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { toAppError } from '../../core/wails/app-error';
import { Backend, CommitFile, ReflogEntry, RelatedTests } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { DiffPanel } from '../../shared/diff/diff-panel';
import { DossierLayout } from '../../shared/dossier/dossier-layout';
import { EvidenceCard } from '../../shared/dossier/evidence-card';
import { fileBadge } from '../../shared/file-badge';
import { Icon } from '../../shared/ui/icon';
import { prompt } from '../../shared/ui/prompt-dialog';
import { buildTimeline, fileEvidence, groupByDay, Moment, restoreEvidence, restoreSteps, searchMoments } from './restore-timeline';

/** Wat de tijdlijn toont: alles, of alleen één soort. */
type Filter = 'all' | Moment['kind'];

const FILTERS: readonly { id: Filter; label: string }[] = [
  { id: 'all', label: 'All' },
  { id: 'undo', label: 'Actions' },
  { id: 'snapshot', label: 'Uncommitted work' },
  { id: 'lost', label: 'Lost commits' },
];

/**
 * Het Get it back-dossier (docs/ONTWERP-DOSSIERS.md, Get it back): links één tijdlijn van wat terug
 * kan (acties voor Undo, snapshots van ongecommit werk en commits die op geen branch meer staan), in
 * het midden wat er terugkomt, rechts wat terugzetten raakt, onderaan de actie die bij het moment
 * hoort: Undo, Restore these files of Restore as a branch….
 *
 * Gebouwd op de stores van Undo, de snapshots en Lost & found; die laatste weergave blijft er voor
 * de hele reflog en het terugspoelen van een worktree.
 */
@Component({
  selector: 'app-restore-dossier',
  imports: [DiffPanel, DossierLayout, EvidenceCard, Icon, RouterLink],
  templateUrl: './restore-dossier.html',
  styleUrl: './restore-dossier.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RestoreDossier {

  protected readonly undo = inject(UndoStore);
  protected readonly snapshots = inject(SnapshotStore);
  protected readonly lostFound = inject(LostFoundStore);
  private readonly branches = inject(BranchStore);
  private readonly dialog = inject(Dialog);
  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly worktrees = inject(WorktreeStore);
  private readonly clipboard = inject(Clipboard);

  protected readonly filters = FILTERS;
  protected readonly filter = signal<Filter>('all');
  protected readonly chosenId = signal<string | null>(null);
  /** De zoekopdracht boven de tijdlijn: woorden uit een bestandsnaam of een bericht. */
  protected readonly query = signal('');
  /** Wat Copy old code of Restore <bestand> deed of waarom het niet lukte. */
  protected readonly notice = signal('');
  protected readonly fileBusy = signal(false);
  /** De tests naast het gekozen bestand; `null` zolang ze laden of als er geen bestand gekozen is. */
  private readonly tests = signal<RelatedTests | null>(null);

  private readonly moments = computed(() => buildTimeline(this.undo.items(), this.snapshots.snapshots(), this.lostFound.entries()));
  protected readonly days = computed(() => {
    const filter = this.filter();

    const shown = searchMoments(filter === 'all' ? this.moments() : this.moments().filter((moment) => moment.kind === filter), this.query());

    return groupByDay(shown);
  });
  protected readonly chosen = computed(() => this.moments().find((moment) => moment.id === this.chosenId()) ?? null);
  protected readonly steps = computed(() => restoreSteps(this.chosen() !== null));
  protected readonly evidence = computed(() => {
    const chosen = this.chosen();

    if (chosen === null) {
      return [];
    }

    const file = this.selectedFile()?.path;
    const editing = this.worktrees.worktrees().find((worktree) => worktree.current)?.editing ?? [];
    const own = file === undefined || chosen.kind === 'undo' ? [] : fileEvidence(file, editing, this.tests());
    const order = { danger: 0, warning: 1, accent: 2, success: 3, muted: 4 };

    return [...restoreEvidence(chosen), ...own].sort((a, b) => order[a.tone] - order[b.tone]);
  });
  /** Het bestand van het gekozen moment waar Copy old code en Restore <bestand> over gaan, en de commit waar het uit komt. */
  protected readonly source = computed(() => {
    const chosen = this.chosen();
    const file = this.selectedFile();

    if (chosen === null || file === null || file === undefined) {
      return null;
    }

    const hash = chosen.snapshot?.hash ?? chosen.lost?.hash ?? '';

    return hash === '' ? null : { hash, path: file.path, name: file.path.split('/').pop() ?? file.path, current: chosen.snapshot?.current ?? true };
  });
  protected readonly loading = computed(() => !this.snapshots.loaded() || !this.lostFound.loaded());
  protected readonly count = computed(() => this.moments().length);
  /** De bestanden van het gekozen moment, en welke er gekozen is: van de snapshot of de verloren commit. */
  protected readonly files = computed(() => {
    const kind = this.chosen()?.kind;

    if (kind === 'snapshot') {
      return this.snapshots.details()?.files ?? [];
    }

    return kind === 'lost' ? (this.lostFound.details()?.files ?? []) : [];
  });
  protected readonly selectedFile = computed(() => (this.chosen()?.kind === 'lost' ? this.lostFound.selectedFile() : this.snapshots.selectedFile()));
  protected readonly badge = fileBadge;

  constructor() {

    this.snapshots.activate();
    this.lostFound.activate();
    void this.undo.load();
    inject(DestroyRef).onDestroy(this.worktrees.watch());

    // De tests naast het gekozen bestand, per bestand één keer.
    effect(() => {
      const path = this.source()?.path ?? null;

      untracked(() => void this.loadTests(path));
    });
  }

  /** Copy old code: de inhoud van het gekozen bestand zoals hij toen was, naar het klembord. */
  protected async copyOld(): Promise<void> {

    const root = this.repositories.repository()?.root;
    const source = this.source();

    if (root === undefined || source === null || this.fileBusy()) {
      return;
    }

    this.fileBusy.set(true);

    try {
      const content = await this.backend.browseFile(root, source.hash, source.path);

      if (content.binary || content.tooLarge) {
        this.notice.set(`${source.name} is ${content.binary ? 'a binary file' : 'too large'}, so its text cannot be copied. Restore it instead.`);
      } else if (this.clipboard.copy(content.text)) {
        this.notice.set(`Copied the old ${source.name} to the clipboard.`);
      } else {
        this.notice.set(`Could not copy ${source.name} to the clipboard.`);
      }
    } catch (error) {
      this.notice.set(describeError(toAppError(error)));
    } finally {
      this.fileBusy.set(false);
    }
  }

  /**
   * Restore <bestand>: alleen dit bestand terug in de werkmap, zoals het toen was. De app bewaart de huidige versie eerst, dus Undo
   * brengt hem terug. Een snapshot van een andere worktree zet niets terug in deze.
   */
  protected async restoreFile(): Promise<void> {

    const root = this.repositories.repository()?.root;
    const source = this.source();

    if (root === undefined || source === null || !source.current || this.fileBusy()) {
      return;
    }

    this.fileBusy.set(true);

    try {
      await this.backend.restoreFile(root, source.hash, source.path);
      this.notice.set(`Restored ${source.name}. The version from before is kept: Undo brings it back.`);
      void this.undo.load();
    } catch (error) {
      this.notice.set(describeError(toAppError(error)));
    } finally {
      this.fileBusy.set(false);
    }
  }

  private async loadTests(path: string | null): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined || path === null) {
      this.tests.set(null);

      return;
    }

    try {
      const found = await this.backend.testsForFile(root, path);

      // Kozen intussen een ander bestand, dan is dit antwoord te laat.
      if (this.source()?.path === path) {
        this.tests.set(found);
      }
    } catch {
      this.tests.set(null);
    }
  }

  protected choose(moment: Moment): void {

    this.chosenId.set(moment.id);
    this.notice.set('');

    if (moment.snapshot !== null) {
      this.snapshots.select(moment.snapshot);
    } else if (moment.lost !== null) {
      this.lostFound.select(moment.lost);
    }
  }

  protected chooseFile(file: CommitFile): void {

    if (this.chosen()?.kind === 'lost') {
      this.lostFound.selectFile(file);
    } else {
      this.snapshots.selectFile(file);
    }
  }

  /** De actie van het gekozen moment. */
  protected async restore(moment: Moment): Promise<void> {

    if (moment.undo !== null) {
      await this.undo.undo(moment.undo);
    } else if (moment.snapshot !== null) {
      await this.snapshots.restore(moment.snapshot);
    } else if (moment.lost !== null) {
      await this.restoreAsBranch(moment.lost);
    }
  }

  /** Een nieuwe branch op de verloren commit, met een naam die de gebruiker kiest (zoals in Lost & found). */
  private async restoreAsBranch(entry: ReflogEntry): Promise<void> {

    const short = entry.hash.slice(0, 7);
    const answer = await prompt(this.dialog, {
      title: `Restore ${short} as a branch`,
      label: 'Branch name',
      value: `restored-${short}`,
      confirm: 'Create branch',
      checkbox: { label: 'Switch to the new branch', value: false },
      hint: 'The commit is then on a branch again, and git no longer cleans it up.',
    });

    if (answer !== null) {
      await this.branches.create(answer.value.trim(), entry.hash, answer.checked);
    }
  }

  /** Het label van de hoofdknop bij een moment. */
  protected actionLabel(moment: Moment): string {

    switch (moment.kind) {
      case 'undo':
        return 'Undo this';
      case 'snapshot':
        return 'Restore these files';
      default:
        return 'Restore as a branch…';
    }
  }

  /** Of de hoofdknop kan: een actie die nog terug kan, een snapshot van deze tab, of een verloren commit. */
  protected canRestore(moment: Moment): boolean {

    if (moment.undo !== null) {
      return moment.undo.blocked === '' && !this.undo.busy();
    }

    if (moment.snapshot !== null) {
      return moment.snapshot.current && !this.snapshots.busy();
    }

    return moment.lost !== null;
  }
}
