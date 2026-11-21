import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { toAppError } from '../../core/wails/app-error';
import { Backend, ReadEntry, ReadOrder } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { fileBadge } from '../../shared/file-badge';
import { readSections, readStat, readSummary } from './read-order-text';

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
  templateUrl: './read-order.html',
  styleUrl: './read-order.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ReadOrderList {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  /** De branch waar de vinkjes bij horen. */
  readonly branch = input.required<string>();
  readonly source = input.required<ReadSource>();

  protected readonly order = signal<ReadOrder | null>(null);
  protected readonly error = signal<string | null>(null);
  protected readonly onlyUnread = signal(false);

  protected readonly sections = computed(() => readSections(this.order()?.entries ?? [], this.onlyUnread()));
  protected readonly summary = computed(() => {
    const order = this.order();

    return order === null ? '' : readSummary(order);
  });
  protected readonly stat = readStat;
  protected readonly badge = fileBadge;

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
      this.error.set(describeError(toAppError(error)));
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
      this.error.set(null);
    } catch (error) {
      this.error.set(describeError(toAppError(error)));
    }
  }

  /** De lijst met één vinkje anders; `changed` is na een vinkje voorbij, en na het uitzetten weg. */
  private withRead(order: ReadOrder, path: string, read: boolean): ReadOrder {

    const entries = order.entries.map((entry) => (entry.path === path ? { ...entry, read, changed: false } : entry));

    return { entries, unread: entries.filter((entry) => !entry.read).length };
  }
}
