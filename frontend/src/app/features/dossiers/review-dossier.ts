import { Dialog } from '@angular/cdk/dialog';
import { CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';

import { MergeQueueStore } from '../../core/state/merge-queue-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { WorktreeStore } from '../../core/state/worktree-store';
import { Backend, LocalThread, LocalThreadStatus, MergeDossier, QueueItem, QueueState, ReadEntry, ReadOrder, WorktreeInfo } from '../../core/wails/backend';
import { describeCaught } from '../../core/wails/error-messages';
import { DiffMenuAction, DiffPanel } from '../../shared/diff/diff-panel';
import { DiffReveal } from '../../shared/diff/diff-viewer';
import { DiffLines } from '../../shared/diff/diff-rows';
import { DossierLayout } from '../../shared/dossier/dossier-layout';
import { EvidenceCard } from '../../shared/dossier/evidence-card';
import { fileBadge } from '../../shared/file-badge';
import { plural } from '../../shared/format';
import { Icon } from '../../shared/ui/icon';
import { LocalReview } from '../review/local-review';
import { ReviewComments } from '../review/review-comments';
import { ReviewComposer } from '../review/review-composer';
import { reviewRound, roundStatus, roundSummary } from '../review/review-round';
import { MAX_SEND } from '../requests/request-comments';
import { RoundDiff } from '../review/round-diff';
import { readSections, readStat } from '../review/read-order-text';
import { mergedBoundaryFiles } from '../worktrees/boundaries';
import { confirmMergeDossier, dossierSummary } from '../worktrees/merge-dossier-dialog';
import { QueueItemActions } from '../worktrees/queue-item-actions';
import { WorktreeActions } from '../worktrees/worktree-actions';
import { askedText, reviewEvidence, reviewSteps, ReviewSources } from './review-evidence';
import { THREAD_NOTE, reviewNotes } from './review-notes';

/**
 * Het review-dossier van een agent-branch (docs/ONTWIKKELEN.md, Review): links de bestanden in
 * leesvolgorde met hun vinkje, in het midden de diff van het gekozen bestand, rechts het bewijs,
 * onderaan de beslissing. Gebouwd op wat de cockpit al heeft: de gekozen worktree en zijn diff
 * (WorktreeStore), de leesvolgorde en het merge-dossier uit de backend, en de acties van de
 * cockpit (WorktreeActions) voor mergen, de wachtrij en terugsturen.
 *
 * De route is `/dossiers/review?worktree=<pad>`; het pad komt via de component input binding binnen.
 * Mergen opent nog steeds het merge-dossier met het bericht en de grenzen: daar bevestigt de gebruiker.
 */
@Component({
  selector: 'app-review-dossier',
  imports: [CdkMenu, CdkMenuItem, CdkMenuTrigger, DiffPanel, DossierLayout, EvidenceCard, Icon, LocalReview, ReviewComposer, RoundDiff, RouterLink],
  templateUrl: './review-dossier.html',
  styleUrl: './review-dossier.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ReviewDossier {

  protected readonly store = inject(WorktreeStore);
  protected readonly actions = inject(WorktreeActions);
  protected readonly queueItems = inject(QueueItemActions);
  private readonly queue = inject(MergeQueueStore);
  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly dialog = inject(Dialog);
  private readonly router = inject(Router);
  protected readonly reviews = inject(ReviewComments);

  /** Het pad van de worktree van de agent, uit `?worktree=`. */
  readonly worktree = input<string | null>(null);

  protected readonly agent = computed(() => this.store.worktrees().find((item) => item.path === this.worktree()) ?? null);
  protected readonly item = computed(() => {
    const agent = this.agent();

    return agent === null ? null : this.queue.itemOf(agent);
  });
  protected readonly base = this.actions.base;
  protected readonly dossier = signal<MergeDossier | null>(null);
  protected readonly dossierError = signal<string | null>(null);
  protected readonly order = signal<ReadOrder | null>(null);
  protected readonly orderError = signal<string | null>(null);
  protected readonly threads = signal<LocalThread[]>([]);
  protected readonly statuses = signal<LocalThreadStatus[]>([]);
  /** Of de vergelijking met de vorige ronde onder de diff staat. */
  protected readonly showRound = signal(false);
  /** De regel waar de diff heen scrolt na een klik in de lijst met commentaar. */
  protected readonly reveal = signal<DiffReveal | null>(null);
  protected readonly sendingComments = signal(false);
  /** Of de ronde-vergelijking al vanzelf open ging voor deze worktree; daarna beslist de gebruiker. */
  private roundOpenedFor: string | null = null;

  /** De stand van de review: wat open is, wat nog niet verstuurd, en of de agent na het versturen terug is. */
  protected readonly round = computed(() => reviewRound(this.threads(), this.statuses(), this.agent()?.commitTime ?? null));
  /** Wat Send comments nu verstuurt: de open, nog niet verstuurde gesprekken, hoogstens zoveel als in één opdracht past. */
  protected readonly toSend = computed(() => this.round().unsent.slice(0, MAX_SEND));
  /** De opmerkingen van de gebruiker en van Claude bij het gekozen bestand, voor onder hun regel in de diff. */
  protected readonly notes = computed(() => reviewNotes(this.store.selectedFile()?.path ?? null, this.threads(), this.statuses(), this.item()?.review?.findings ?? []));

  protected readonly sections = computed(() => readSections(this.order()?.entries ?? [], false));
  /** Of de leesvolgorde er is; tot dan zegt de pagina dat hij laadt, niet dat alles gelezen is. */
  protected readonly loaded = computed(() => this.order() !== null || this.orderError() !== null);
  protected readonly total = computed(() => this.order()?.entries.length ?? 0);
  protected readonly unread = computed(() => this.order()?.unread ?? 0);
  protected readonly progress = computed(() => (this.total() === 0 ? 0 : Math.round(((this.total() - this.unread()) / this.total()) * 100)));
  protected readonly selected = computed(() => this.order()?.entries.find((entry) => entry.path === this.store.selectedFile()?.path) ?? null);

  private readonly sources = computed<ReviewSources | null>(() => {
    const agent = this.agent();

    const own = this.store.worktrees().find((item) => item.current)?.path;

    return agent === null ? null : { worktree: agent, dossier: this.dossier(), queue: this.item(), base: this.base(), own };
  });
  protected readonly steps = computed(() => {
    const sources = this.sources();

    return sources === null ? [] : reviewSteps(sources);
  });
  protected readonly evidence = computed(() => {
    const sources = this.sources();

    return sources === null ? [] : reviewEvidence(sources);
  });
  protected readonly asked = computed(() => askedText(this.dossier()));
  protected readonly subtitle = computed(() => {
    const agent = this.agent();
    const dossier = this.dossier();

    if (agent === null) {
      return '';
    }

    const where = `${agent.branch} → ${this.base()}`;

    return dossier === null ? where : `${where} · ${dossierSummary(dossier)}`;
  });
  /** Links in de beslissing: wat er nog openstaat. */
  protected readonly openText = computed(() => {
    const item = this.item();

    if (!this.loaded()) {
      return 'Loading the dossier…';
    }

    const parts = [this.unread() === 0 ? 'Everything read' : `${plural(this.unread(), 'file')} left to read`];
    const status = roundStatus(this.round());

    if (status !== '') {
      parts.push(status);
    }

    if (item !== null) {
      parts.push(QUEUE_TEXT[item.state] ?? 'In the merge queue');
    }

    return parts.join(' · ');
  });
  /** Terugsturen kan als de wachtrij iets vond: gefaalde tests of conflicten. */
  protected readonly canSendBack = computed(() => {
    const item = this.item();

    return item !== null && (item.state === QueueState.QueueFailed || item.state === QueueState.QueueConflict);
  });
  /** Landen kan alleen wat getest en klaar is; dat zet precies de geteste proef-merge in de basis. */
  protected readonly canLand = computed(() => {
    const item = this.item();

    return item?.state === QueueState.QueueReady && item.behind.length === 0;
  });

  /** Waarom Land nog niet kan: de wachtrij is nog niet klaar, of de proef steunt op een voorganger die eerst landt. */
  protected readonly landHint = computed(() => {
    const behind = this.item()?.behind ?? [];

    return behind.length > 0 ? `Tested on top of ${behind.join(' and ')}: it can land after that has landed` : 'Lands when the merge queue says it is ready';
  });

  /** De regel boven de leesvolgorde: `1 of 2 read · 2 open comments · 1 not sent`. */
  protected readonly countText = computed(() => {
    if (!this.loaded()) {
      return 'Loading…';
    }

    return [`${this.total() - this.unread()} of ${this.total()} read`, roundSummary(this.round())].filter((part) => part !== '').join(' · ');
  });

  protected readonly badge = fileBadge;
  protected readonly stat = readStat;

  /** Per worktree en commit één keer laden: de cockpit levert elke paar seconden nieuwe objecten. */
  private readonly key = computed(() => {
    const agent = this.agent();

    return agent === null ? null : `${agent.path}\n${agent.head}`;
  });

  /** Commentaar schrijven bij de geselecteerde regels, zoals in Compare: de actie staat in het menu van de diff. */
  protected readonly diffLineMenu = computed(() => {
    const agent = this.agent();
    const path = this.store.selectedFile()?.path ?? null;
    const diff = this.store.diff();

    return (lines: DiffLines): DiffMenuAction[] => (agent === null || path === null ? [] : this.reviews.actions(agent.branch, path, diff, lines));
  });

  /** De + en de toets C in de diff: een commentaar in wording, in de composer onder de diff. */
  protected readonly diffComment = computed(() => {
    const agent = this.agent();
    const path = this.store.selectedFile()?.path ?? null;
    const diff = this.store.diff();

    return agent === null || path === null ? null : (lines: DiffLines): void => this.reviews.start(agent.branch, path, diff, lines);
  });

  constructor() {

    const destroyRef = inject(DestroyRef);

    // Weg uit het dossier: een half geschreven commentaar hoort niet bij de volgende pagina.
    destroyRef.onDestroy(() => this.reviews.close());

    // De agent is terug na het versturen: dan opent het dossier met wat er sinds de vorige ronde veranderde, één keer.
    effect(() => {
      const agent = this.agent();
      const back = this.round().back;

      if (agent !== null && back && this.roundOpenedFor !== agent.path) {
        this.roundOpenedFor = agent.path;
        untracked(() => this.showRound.set(true));
      }
    });

    // Een gesprek dat in de diff geschreven is, staat meteen als rij onder zijn regel.
    effect(() => {
      const saved = this.reviews.saved();
      const root = this.repositories.root();
      const agent = this.agent();

      if (saved > 0 && root !== null && agent !== null) {
        untracked(() => void this.loadThreads(root, agent.branch));
      }
    });

    destroyRef.onDestroy(this.store.watch());
    destroyRef.onDestroy(this.queue.watch());

    effect(() => {
      if (this.key() === null) {
        return;
      }

      untracked(() => {
        const agent = this.agent();

        if (agent !== null) {
          this.store.select(agent.path, this.store.selectedFile()?.path ?? null, true);
          void this.load(agent);
        }
      });
    });
  }

  /** Een klik op een eigen opmerking in de diff toont dat gesprek in de composer; een bevinding van Claude niet. */
  protected openNote(branch: string, id: string): void {

    if (id.startsWith(THREAD_NOTE)) {
      this.reviews.open(branch, id.slice(THREAD_NOTE.length));
    }
  }

  /** Kiest een bestand uit de leesvolgorde en toont zijn diff. */
  protected choose(entry: ReadEntry): void {

    this.reveal.set(null);
    this.show(entry.path);
  }

  /** Hoeveel open opmerkingen er bij een bestand staan; 0 als geen. */
  protected openIn(path: string): number {

    return this.round().openByPath.get(path) ?? 0;
  }

  /** Een klik op de plaats van een gesprek in de lijst: zijn bestand, de diff bij zijn regel, en het gesprek in de composer. */
  protected jumpTo(branch: string, thread: LocalThread): void {

    this.show(thread.path);
    this.reveal.set({ side: thread.side === 'old' ? 'old' : 'new', line: thread.endLine > thread.line ? thread.endLine : thread.line });
    this.reviews.open(branch, thread.id);
  }

  /** Send N comments to agent: de open, nog niet verstuurde gesprekken als één opdracht naar de agent. */
  protected async sendComments(agent: WorktreeInfo): Promise<void> {

    this.sendingComments.set(true);

    try {
      await this.reviews.send(agent.path, this.toSend());
    } finally {
      this.sendingComments.set(false);
    }
  }

  private show(path: string): void {

    const file = this.store.files()?.find((item) => item.path === path);

    if (file !== undefined && file.path !== this.store.selectedFile()?.path) {
      this.store.selectFile(file);
    }
  }

  /** Zet het vinkje van een bestand om, voor de versie die nu in de lijst staat. */
  protected async toggle(entry: ReadEntry): Promise<void> {

    await this.setRead(entry, !entry.read);
  }

  /** Markeert het gekozen bestand als gelezen en gaat door naar het volgende ongelezen bestand. */
  protected async markRead(): Promise<void> {

    const entry = this.selected();

    if (entry === null) {
      return;
    }

    if (!entry.read && !(await this.setRead(entry, true))) {
      return;
    }

    const entries = this.sections().flatMap((section) => section.entries);
    const index = entries.findIndex((item) => item.path === entry.path);
    const next = [...entries.slice(index + 1), ...entries.slice(0, index)].find((item) => !item.read);

    if (next !== undefined) {
      this.choose(next);
    }
  }

  /** De zware controles en de commits van het merge-dossier, alleen om te lezen. */
  protected async moreChecks(agent: WorktreeInfo): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    await confirmMergeDossier(this.dialog, {
      root,
      path: agent.path,
      branch: agent.branch,
      base: this.base(),
      lines: [],
      queued: this.item() !== null,
      boundaries: mergedBoundaryFiles(agent),
      readOnly: true,
    });
  }

  /** Merge into …: het merge-dossier met het bericht, daarna terug naar de werkbak als er niets meer te reviewen is. */
  protected async merge(agent: WorktreeInfo): Promise<void> {

    await this.actions.merge(agent);
    await this.leaveWhenDone();
  }

  /** Land: de geteste proef-merge in de basis. */
  protected async land(item: QueueItem): Promise<void> {

    await this.queueItems.land(item);
    await this.leaveWhenDone();
  }

  /** Remove…: de worktree weg, na de vraag van de cockpit; daarna terug naar de werkbak. */
  protected async remove(agent: WorktreeInfo): Promise<void> {

    await this.actions.remove(agent);
    await this.leaveWhenDone();
  }

  private async leaveWhenDone(): Promise<void> {

    await this.store.load(true);

    const agent = this.agent();

    if (agent === null || agent.ahead === 0) {
      await this.router.navigateByUrl('/dossiers');
    }
  }

  private async setRead(entry: ReadEntry, read: boolean): Promise<boolean> {

    const root = this.repositories.repository()?.root;
    const agent = this.agent();

    if (root === undefined || agent === null) {
      return false;
    }

    try {
      await this.backend.setFileRead(root, agent.branch, entry.path, entry.blob, read);
      this.order.update((order) => (order === null ? order : withRead(order, entry.path, read)));
      this.orderError.set(null);

      return true;
    } catch (error) {
      this.orderError.set(describeCaught(error));

      return false;
    }
  }

  private async load(agent: WorktreeInfo): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    let base = this.base();
    let head = agent.head;

    try {
      const dossier = await this.backend.mergeDossier(root, agent.path);

      this.dossier.set(dossier);
      this.dossierError.set(null);
      base = dossier.baseCommit;
      head = dossier.head;
    } catch (error) {
      this.dossierError.set(describeCaught(error));
    }

    try {
      this.order.set(await this.backend.readOrderOfRange(root, agent.branch, base, head));
      this.orderError.set(null);
    } catch (error) {
      this.orderError.set(describeCaught(error));
    }

    await this.loadThreads(root, agent.branch);
  }

  private async loadThreads(root: string, branch: string): Promise<void> {

    try {
      const [threads, statuses] = await Promise.all([this.reviews.threads(root, branch), this.reviews.statuses(root, branch)]);

      this.threads.set(threads);
      this.statuses.set(statuses);
    } catch {
      // Zonder opmerkingen blijft de diff gewoon leesbaar; de lijst eronder meldt de fout zelf.
      this.threads.set([]);
      this.statuses.set([]);
    }
  }
}

/** Wat de wachtrij doet, kort, voor de regel in de beslissing. */
const QUEUE_TEXT: Partial<Record<QueueState, string>> = {
  [QueueState.QueueWaiting]: 'waiting in the merge queue',
  [QueueState.QueueTesting]: 'testing in the merge queue',
  [QueueState.QueueReady]: 'tested and ready to land',
  [QueueState.QueueConflict]: 'the trial merge has conflicts',
  [QueueState.QueueFailed]: 'the tests failed',
};

/** De leesvolgorde met één vinkje anders; `changed` is na een vinkje voorbij. */
function withRead(order: ReadOrder, path: string, read: boolean): ReadOrder {

  const entries = order.entries.map((entry) => (entry.path === path ? { ...entry, read, changed: false } : entry));

  return { entries, unread: entries.filter((entry) => !entry.read).length };
}
