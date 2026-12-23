import { Clipboard } from '@angular/cdk/clipboard';
import { Dialog, DialogRef } from '@angular/cdk/dialog';
import { DatePipe, NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, signal } from '@angular/core';

import { FileNavigation } from '../../core/state/file-navigation';
import { HOTSPOT_MONTHS } from '../../core/state/hotspot-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, Operation, RiskLevel, Tour, TourCoFile, TourDir, TourMapStatus, TourProposal, TourSummary } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { plural } from '../../shared/format';
import { Icon } from '../../shared/ui/icon';
import { openDialog } from '../../shared/ui/open-dialog';
import { previewedRun } from '../assistant/previewed-run';

import { dirLabel, madeText, mapLine, recency, share, tourSentence, windowLabel } from './tour-format';
import { baseName } from '../../shared/paths';
import { toggled } from '../../shared/toggled';
import { AssistantStore } from '../../core/state/assistant-store';
import { CopiedFlag } from '../../shared/ui/copied-flag';

/** Hoeveel paren "Changes together" laat zien voordat de rest achter "N more pairs" zit. */
const PAIR_LIMIT = 5;

/**
 * De Repository tour (ROADMAP 79): een kaart van de mappen uit wat de geschiedenis zegt, zonder Claude. Canvas D29: één zin
 * bovenaan met waar het werk zat, links de mappen als balken met hun hotspots als bestandslabels, rechts drie kaarten (wat
 * Claude kan toevoegen, welke mappen samen veranderen, en hoe ARCHITECTURE.md ervoor staat). Elk getal is een knop naar de
 * commits erachter. Het is een "map from history": het kan afwijken van hoe de code echt is opgebouwd, en de dialoog zegt dat.
 *
 * De app schrijft ARCHITECTURE.md nooit zelf: een voorstel is een diff om over te nemen, net als bij Suggest rules. De
 * samenvatting van Claude gaat via de preview (Show what is sent).
 */
@Component({
  selector: 'app-repo-tour-dialog',
  imports: [DatePipe, NgTemplateOutlet, Icon],
  templateUrl: './repo-tour-dialog.html',
  styleUrl: './repo-tour-dialog.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RepoTourDialog {

  /** Wie het zware werk doet, voor de naam op knoppen en in uitleg. */
  protected readonly ai = inject(AssistantStore);
  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly navigation = inject(FileNavigation);
  private readonly clipboard = inject(Clipboard);

  private readonly ref = inject<DialogRef<void>>(DialogRef);

  protected readonly tour = signal<Tour | null>(null);
  protected readonly status = signal<TourMapStatus | null>(null);
  protected readonly proposal = signal<TourProposal | null>(null);
  protected readonly summary = signal<TourSummary | null>(null);
  /** Per hotspot de bestanden die er vaak mee veranderen, nadat de gebruiker ernaar vroeg. */
  protected readonly coChange = signal<ReadonlyMap<string, TourCoFile[]>>(new Map());
  /** Een voorstel of samenvatting is bezig (naast de telling van de kaart zelf). */
  protected readonly busy = signal(false);
  private readonly copiedDiffFlag = new CopiedFlag();
  protected readonly copiedDiff = this.copiedDiffFlag.key;
  protected readonly error = signal<AppError | null>(null);
  protected readonly loading = signal(false);
  private readonly copiedFlag = new CopiedFlag();
  protected readonly copied = this.copiedFlag.key;
  protected readonly selectedMonths = signal(12);
  protected readonly opened = signal<ReadonlySet<string>>(new Set());
  protected readonly monthChoices = HOTSPOT_MONTHS;
  protected readonly root = '.';
  protected readonly plural = plural;
  protected readonly describe = describeError;
  protected readonly label = dirLabel;

  protected readonly windowLabel = windowLabel;
  protected readonly share = share;
  protected readonly risks = RiskLevel;
  protected readonly pairLimit = PAIR_LIMIT;
  /** Alle paren in plaats van de bovenste vijf. */
  protected readonly allPairs = signal(false);

  protected readonly topDirs = computed(() => (this.tour()?.dirs ?? []).filter((dir) => dir.depth === 1).sort((a, b) => b.commits - a.commits));
  protected readonly pairs = computed(() => (this.tour()?.pairs ?? []).filter((pair) => pair.depth === 1).sort((a, b) => b.commits - a.commits));
  protected readonly shownPairs = computed(() => (this.allPairs() ? this.pairs() : this.pairs().slice(0, PAIR_LIMIT)));
  /** De grootste map bepaalt de lengte van alle balken, ook die van de submappen. */
  protected readonly maxCommits = computed(() => Math.max(0, ...this.topDirs().map((dir) => dir.commits)));
  protected readonly pairMax = computed(() => Math.max(0, ...this.pairs().map((pair) => pair.commits)));
  protected readonly mapFile = computed(() => this.status()?.file ?? 'ARCHITECTURE.md');
  protected readonly mapState = computed(() => {
    const status = this.status();

    return status === null ? null : mapLine(status);
  });
  protected readonly sentence = computed(() => {
    const tour = this.tour();

    return tour === null ? 'A map from history: where the changes happened, per folder.' : tourSentence(tour);
  });

  private readonly sending = previewedRun();
  private current: Operation<Tour> | null = null;
  /** Het voorstel of de samenvatting die nu loopt; Cancel stopt die eerst. */
  private side: Operation<unknown> | null = null;
  /** Het laatst gevraagde venster; een traag antwoord op een eerder telt niet meer. */
  private latest = 0;

  constructor() {

    inject(DestroyRef).onDestroy(() => {
      this.current?.cancel();
      this.side?.cancel();
    });
    this.load();
  }

  /** Leest de geschiedenis (opnieuw). De backend onthoudt het resultaat per HEAD en dag, dus herhalen kost niets. */
  protected load(): void {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {

      return;
    }

    const request = ++this.latest;

    this.current?.cancel();
    this.error.set(null);
    this.copiedFlag.clear();
    this.proposal.set(null);
    this.coChange.set(new Map());
    this.loading.set(true);

    const operation = this.backend.repositoryTour(root, { months: this.selectedMonths(), maxCommits: 0 });

    // De melding dat de kaart in ARCHITECTURE.md verouderd is hoort niet bij het venster; een fout daarin laat hem weg.
    void this.backend
      .tourMapStatus(root)
      .then((status) => this.status.set(status))
      .catch(() => this.status.set(null));

    this.current = operation;
    void operation.result
      .then((tour) => {
        if (request === this.latest) {
          this.tour.set(tour);
        }
      })
      .catch((error: unknown) => {
        const failure = toAppError(error);

        // Annuleren is geen fout om te tonen.
        if (request === this.latest && failure.code !== 'cancelled') {
          this.error.set(failure);
        }
      })
      .finally(() => {
        if (request === this.latest) {
          this.loading.set(false);
          this.current = null;
        }
      });
  }

  protected setMonths(months: number): void {

    if (months === this.selectedMonths()) {

      return;
    }

    this.selectedMonths.set(months);
    this.opened.set(new Set());
    this.allPairs.set(false);
    this.load();
  }

  /** De mappen een niveau dieper onder een map van het bovenste niveau. */
  protected children(path: string): TourDir[] {

    return (this.tour()?.dirs ?? []).filter((dir) => dir.parent === path);
  }

  protected isOpen(path: string): boolean {

    return this.opened().has(path);
  }

  protected toggle(path: string): void {

    this.opened.update((set) => toggled(set, path));
  }

  protected ago(dir: TourDir): string {

    return recency(dir.lastChange, new Date());
  }

  /** Wanneer de kaart gemaakt is, voor de voet. */
  protected made(date: Date): string {

    return madeText(date, new Date());
  }

  protected readonly base = baseName;

  protected copy(): void {

    const tour = this.tour();

    if (tour !== null) {
      if (this.clipboard.copy(tour.markdown)) {
        this.copiedFlag.show(true);
      }
    }
  }

  /** Het voorstel voor ARCHITECTURE.md als diff. De app schrijft niets; de gebruiker neemt de diff zelf over. */
  protected propose(): void {

    const root = this.repositories.repository()?.root;

    if (root === undefined || this.busy()) {

      return;
    }

    this.error.set(null);
    this.copiedDiffFlag.clear();
    this.busy.set(true);

    const operation = this.backend.proposeTourMap(root, { months: this.selectedMonths(), maxCommits: 0 });

    this.side = operation;
    void operation.result
      .then((proposal) => {
        this.proposal.set(proposal);
        this.status.set(proposal.status);
      })
      .catch((error: unknown) => this.fail(error))
      .finally(() => this.idle());
  }

  protected copyDiff(): void {

    const proposal = this.proposal();

    if (proposal !== null) {
      if (this.clipboard.copy(proposal.diff)) {
        this.copiedDiffFlag.show(true);
      }
    }
  }

  /**
   * Bouwt de preview en stuurt hem. Vraagt de repository om bevestiging, of is `show` gezet (Show what is sent), dan komt eerst
   * het venster met de exacte tekst; sluiten daarvan is niet versturen.
   */
  protected async summarize(show: boolean): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined || this.busy()) {

      return;
    }

    this.summary.set(null);
    this.error.set(null);
    this.busy.set(true);

    try {
      this.summary.set(
        await this.sending.run({
          root,
          show,
          preview: () => this.backend.previewTour(root),
          send: (id, excluded) => this.backend.sendTour(root, id, excluded),
        }),
      );
    } catch (error) {
      this.fail(error);
    } finally {
      this.idle();
    }
  }

  /** De bestanden die vaak met een hotspot veranderen, aan of uit; ze worden één keer opgehaald. */
  protected toggleCoChange(path: string): void {

    const root = this.repositories.repository()?.root;

    if (this.coChange().has(path)) {
      this.coChange.update((map) => {
        const next = new Map(map);

        next.delete(path);

        return next;
      });

      return;
    }

    if (root === undefined) {

      return;
    }

    void this.backend
      .fileCoChange(root, path)
      .then((files) => this.coChange.update((map) => new Map(map).set(path, files)))
      .catch((error: unknown) => this.fail(error));
  }

  /** Annuleren is geen fout om te tonen. */
  private fail(error: unknown): void {

    const failure = toAppError(error);

    if (failure.code !== 'cancelled') {
      this.error.set(failure);
    }
  }

  private idle(): void {

    this.side = null;
    this.busy.set(false);
  }

  /** Tijdens het lezen stopt dit de telling, of het voorstel of de samenvatting; anders sluit het de dialoog. */
  protected close(): void {

    if (this.sending.running()) {
      this.sending.stop();

      return;
    }

    if (this.side !== null) {
      this.side.cancel();

      return;
    }

    if (this.current !== null) {
      this.latest++;
      this.current.cancel();
      this.current = null;
      this.loading.set(false);

      return;
    }

    this.ref.close();
  }

  /** De commits van een map of bestand, in Historie. */
  protected openDir(path: string): void {

    this.ref.close();
    void this.navigation.showHistory(path);
  }

  /** Een commit uit de lijst achter een getal, in Historie. */
  protected openCommit(hash: string): void {

    this.ref.close();
    void this.navigation.showCommit(hash);
  }
}

/** Opent de Repository tour. */
export async function showRepoTour(dialog: Dialog): Promise<void> {

  await openDialog<void>(dialog, RepoTourDialog, { ariaLabelledBy: 'tour-title', ariaDescribedBy: 'tour-message' });
}
