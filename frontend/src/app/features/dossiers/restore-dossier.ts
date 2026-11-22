import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';

import { BranchStore } from '../../core/state/branch-store';
import { LostFoundStore } from '../../core/state/lost-found-store';
import { SnapshotStore } from '../../core/state/snapshot-store';
import { UndoStore } from '../../core/state/undo-store';
import { CommitFile, ReflogEntry } from '../../core/wails/backend';
import { DiffPanel } from '../../shared/diff/diff-panel';
import { DossierLayout } from '../../shared/dossier/dossier-layout';
import { EvidenceCard } from '../../shared/dossier/evidence-card';
import { fileBadge } from '../../shared/file-badge';
import { Icon } from '../../shared/ui/icon';
import { prompt } from '../../shared/ui/prompt-dialog';
import { buildTimeline, groupByDay, Moment, restoreEvidence, restoreSteps } from './restore-timeline';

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

  protected readonly filters = FILTERS;
  protected readonly filter = signal<Filter>('all');
  protected readonly chosenId = signal<string | null>(null);

  private readonly moments = computed(() => buildTimeline(this.undo.items(), this.snapshots.snapshots(), this.lostFound.entries()));
  protected readonly days = computed(() => {
    const filter = this.filter();

    return groupByDay(filter === 'all' ? this.moments() : this.moments().filter((moment) => moment.kind === filter));
  });
  protected readonly chosen = computed(() => this.moments().find((moment) => moment.id === this.chosenId()) ?? null);
  protected readonly steps = computed(() => restoreSteps(this.chosen() !== null));
  protected readonly evidence = computed(() => {
    const chosen = this.chosen();

    return chosen === null ? [] : restoreEvidence(chosen);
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
  }

  protected choose(moment: Moment): void {

    this.chosenId.set(moment.id);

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
