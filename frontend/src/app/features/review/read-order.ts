import { Dialog } from '@angular/cdk/dialog';
import { NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, effect, inject, input, output, signal, untracked } from '@angular/core';

import { AssistantStore } from '../../core/state/assistant-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { ToastStore } from '../../core/state/toast-store';
import { Backend, ReadEntry, ReadOrder } from '../../core/wails/backend';
import { describeCaught } from '../../core/wails/error-messages';
import { fileBadge } from '../../shared/file-badge';
import { splitPath } from '../../shared/paths';
import { Icon } from '../../shared/ui/icon';
import { showSent } from '../assistant/sent-dialog';
import { readSections, readStat, readSummary } from './read-order-text';
import { ChangedChecked } from '../../shared/ui/field-events';

/** Waar de bestanden van de leesvolgorde vandaan komen: het afsplitspunt (dossier) of twee commits (Compare). */
export type ReadSource = { kind: 'range'; base: string; head: string } | { kind: 'tree'; from: string; to: string };

/**
 * De bestanden van een agent-branch in een vaste leesvolgorde (nice 70): productiecode, tests,
 * lockfiles, herformatteringen. Elk bestand heeft een vinkje "gelezen" dat lokaal bij de branch
 * bewaard wordt, bij de versie van het bestand die je zag: verandert het bestand in een volgende
 * ronde, dan staat het weer als ongelezen. De volgorde is een vaste regel, geen oordeel; de diff
 * blijft het gezag.
 */
@Component({
  selector: 'app-read-order',
  imports: [ChangedChecked, Icon, NgTemplateOutlet],
  templateUrl: './read-order.html',
  styleUrl: './read-order.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ReadOrderList {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly assistant = inject(AssistantStore);
  private readonly dialog = inject(Dialog);
  private readonly toasts = inject(ToastStore);

  /** De branch waar de vinkjes bij horen. */
  readonly branch = input.required<string>();
  readonly source = input.required<ReadSource>();
  /** Het bestand waarvan de diff nu naast de lijst staat; leeg als er geen diff naast staat. */
  readonly selected = input<string | null>(null);
  /** Staat er een diff naast de lijst? Dan wordt een bestandsnaam een knop die `openFile` afgeeft. */
  readonly openable = input(false);
  /** De gebruiker koos een bestand om zijn diff te zien. */
  readonly openFile = output<string>();

  protected readonly order = signal<ReadOrder | null>(null);
  /** Waarom de leesvolgorde niet laadde; wat een klik niet lukte (Ask why, afvinken), komt als toast. */
  protected readonly error = signal<string | null>(null);
  protected readonly onlyUnread = signal(false);
  /** De zin van Claude per bestand; een hulp naast de diff, nooit een oordeel. */
  protected readonly reasons = signal<ReadonlyMap<string, string>>(new Map());
  protected readonly asking = signal(false);
  /** De knop "alles gelezen" vraagt eerst een tweede klik: het vinkje is de enige controle die de gebruiker heeft. */
  protected readonly confirmingAll = signal(false);
  protected readonly canAsk = computed(() => this.assistant.hasKey() && (this.order()?.entries.length ?? 0) > 0);

  protected readonly sections = computed(() => readSections(this.order()?.entries ?? [], this.onlyUnread()));
  protected readonly summary = computed(() => {
    const order = this.order();

    return order === null ? '' : readSummary(order);
  });
  protected readonly stat = readStat;
  protected readonly badge = fileBadge;
  protected readonly split = splitPath;

  constructor() {

    effect(() => {
      const root = this.repositories.repository()?.root;
      const branch = this.branch();
      const source = this.source();

      untracked(() => void this.load(root, branch, source));
    });
  }

  private async load(root: string | undefined, branch: string, source: ReadSource): Promise<void> {

    if (root === undefined) {
      return;
    }

    try {
      this.order.set(
        source.kind === 'range'
          ? await this.backend.readOrderOfRange(root, branch, source.base, source.head)
          : await this.backend.readOrderOfTree(root, branch, source.from, source.to),
      );
      this.error.set(null);
    } catch (error) {
      this.error.set(describeCaught(error));
    }
  }

  /**
   * Vraagt Claude bij elk bestand waarom het erbij zit. Vraagt de repository om bevestiging, dan ziet de
   * gebruiker eerst de exacte tekst en kan hij bestanden doorstrepen (roadmap 72); anders gaat het direct.
   */
  protected async askWhy(): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined || this.asking()) {
      return;
    }

    const source = this.source();
    const [from, to, mergeBase] = source.kind === 'range' ? [source.base, source.head, true] : [source.from, source.to, false];

    this.asking.set(true);

    try {
      const preview = await this.backend.previewFileReasons(root, this.branch(), from, to, mergeBase);
      let excluded: string[] = [];

      if (preview.confirm) {
        const choice = await showSent(this.dialog, { preview, setConfirm: (confirm) => this.backend.setConfirmBeforeSending(root, confirm) });

        if (choice === null) {
          await this.backend.discardPreview(preview.prompt.id);

          return;
        }

        excluded = choice.excluded;
      }

      const answer = await this.backend.sendFileReasons(root, preview.prompt.id, excluded);

      this.reasons.set(new Map(answer.reasons.map((item) => [item.file, item.why])));
    } catch (error) {
      this.toasts.failure(error);
    } finally {
      this.asking.set(false);
    }
  }
  /** Markeert alle ongelezen bestanden als gelezen, na een tweede klik. */
  protected async markAllRead(): Promise<void> {

    const root = this.repositories.repository()?.root;
    const order = this.order();

    if (root === undefined || order === null) {
      return;
    }

    if (!this.confirmingAll()) {
      this.confirmingAll.set(true);

      return;
    }

    this.confirmingAll.set(false);

    try {
      for (const entry of order.entries.filter((item) => !item.read)) {
        await this.backend.setFileRead(root, this.branch(), entry.path, entry.blob, true);
        this.order.update((current) => (current === null ? current : this.withRead(current, entry.path, true)));
      }
    } catch (error) {
      this.toasts.failure(error);
    }
  }

  /** Zet het vinkje van een bestand om, voor de versie die nu in de lijst staat. */
  protected async toggle(entry: ReadEntry): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    const read = !entry.read;

    try {
      await this.backend.setFileRead(root, this.branch(), entry.path, entry.blob, read);
      this.order.update((order) => (order === null ? order : this.withRead(order, entry.path, read)));
    } catch (error) {
      this.toasts.failure(error);
    }
  }

  /** De lijst met één vinkje anders; `changed` is na een vinkje voorbij, en na het uitzetten weg. */
  private withRead(order: ReadOrder, path: string, read: boolean): ReadOrder {

    const entries = order.entries.map((entry) => (entry.path === path ? { ...entry, read, changed: false } : entry));

    return { entries, unread: entries.filter((entry) => !entry.read).length };
  }
}
