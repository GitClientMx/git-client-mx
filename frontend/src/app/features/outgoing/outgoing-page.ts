import { Dialog } from '@angular/cdk/dialog';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { Router } from '@angular/router';

import { FileNavigation } from '../../core/state/file-navigation';
import { RepositoryStore } from '../../core/state/repository-store';
import { SyncStore } from '../../core/state/sync-store';
import { OutgoingCommit } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { plural, timeAgo } from '../../shared/format';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { Icon } from '../../shared/ui/icon';
import { showStory } from '../history/story-dialog';
import { forcePushWithPreview } from '../sync/force-push-dialog';
import { Area, isMerge } from './outgoing-summary';
import { OutgoingStore } from './outgoing-store';
import { ChangedText } from '../../shared/ui/field-events';
import { ShortHashPipe } from '../../shared/ui/short-hash-pipe';
import { AssistantStore } from '../../core/state/assistant-store';

/** Zoveel mappen staan er eerst; de rest achter "Show all". */
const AREAS_SHOWN = 12;

/**
 * Outgoing (canvas D16): alles wat er met een push meegaat, voor je pusht. Links de commits per dag, met Claude die op
 * verzoek vertelt wat erin zit; in het midden de mappen waar het landt; rechts de controles en pushen tot een commit.
 */
@Component({
  selector: 'app-outgoing-page',
  imports: [DatePipe, ErrorBanner, Icon, ChangedText, ShortHashPipe],
  templateUrl: './outgoing-page.html',
  styleUrl: './outgoing-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class OutgoingPage {

  /** Wie het zware werk doet, voor de naam op knoppen en in uitleg. */
  protected readonly ai = inject(AssistantStore);
  protected readonly store = inject(OutgoingStore);
  protected readonly sync = inject(SyncStore);
  private readonly router = inject(Router);
  private readonly repositories = inject(RepositoryStore);
  private readonly dialog = inject(Dialog);
  protected readonly navigation = inject(FileNavigation);

  protected readonly describe = describeError;
  protected readonly plural = plural;
  protected readonly timeAgo = timeAgo;
  protected readonly isMerge = isMerge;

  /** De map waarvan de bestanden open staan; leeg is geen. */
  protected readonly openArea = signal('');
  protected readonly allAreas = signal(false);
  /** De commit tot waar Push up to gaat; null is nog niets gekozen. */
  protected readonly stop = signal<string | null>(null);

  protected readonly commits = computed(() => this.store.outgoing()?.commits ?? []);
  protected readonly shownAreas = computed(() => (this.allAreas() ? this.store.areas() : this.store.areas().slice(0, AREAS_SHOWN)));
  protected readonly hiddenAreas = computed(() => this.store.areas().length - this.shownAreas().length);
  /** De grootste map, voor de breedte van de staven. */
  private readonly largest = computed(() => Math.max(1, ...this.store.areas().map((area) => area.added + area.deleted)));

  /** "9 commits · 72 files · +6,125 −1,017 · by 1 author, 1 by an agent · the oldest from 4 h ago". */
  protected readonly summary = computed(() => {
    const out = this.store.outgoing();
    const commits = this.commits();

    if (out === null || commits.length === 0) {
      return '';
    }

    const authors = new Set(commits.map((commit) => commit.authorName)).size;
    const agents = commits.filter((commit) => commit.agent).length;
    const oldest = commits[commits.length - 1].when;

    return [
      plural(commits.length, 'commit'),
      plural(out.files.length, 'file'),
      `+${out.added.toLocaleString('en-US')} −${out.deleted.toLocaleString('en-US')}`,
      `by ${plural(authors, 'author')}${agents > 0 ? `, ${agents} by an agent` : ''}`,
      `the oldest from ${timeAgo(new Date(oldest))}`,
    ].join(' · ');
  });

  /** Hoeveel commits er bij Push up to meegaan: de gekozen en alles ervoor. */
  protected readonly partCount = computed(() => {
    const stop = this.stop();
    const index = this.commits().findIndex((commit) => commit.hash === stop);

    return index < 0 ? 0 : this.commits().length - index;
  });

  /** De branch op de remote, zoals "main" uit "origin/main", voor het commando. */
  protected readonly remoteBranch = computed(() => {
    const out = this.store.outgoing();

    return out === null ? '' : out.upstream.slice(out.remote.length + 1);
  });

  constructor() {

    void this.store.load();
  }

  /** Of een commit meegaat met Push up to: de gekozen en alles ervoor. */
  protected goesNow(commit: OutgoingCommit): boolean {

    const index = this.commits().findIndex((item) => item.hash === this.stop());

    return index >= 0 && this.commits().indexOf(commit) >= index;
  }

  protected choose(commit: OutgoingCommit): void {

    this.stop.set(commit.hash);
  }

  protected onStop(value: string): void {

    this.stop.set(value === '' ? null : value);
  }

  protected toggleArea(area: Area): void {

    this.openArea.update((open) => (open === area.path ? '' : area.path));
  }

  protected width(lines: number): string {

    return `${(100 * lines) / this.largest()}%`;
  }

  /** Laat Claude vertellen wat er in de commits zit; elke zin wijst naar zijn commits (het verhaal van een branch). */
  protected tell(): void {

    const out = this.store.outgoing();
    const newest = this.commits()[0];

    if (out !== null && newest !== undefined && out.base !== '') {
      void showStory(this.dialog, { title: `${plural(this.commits().length, 'commit')} to ${out.upstream}`, path: '', rev: newest.hash, base: out.base });
    }
  }

  protected async compare(): Promise<void> {

    const out = this.store.outgoing();

    if (out !== null) {
      await this.router.navigate(['/compare'], { queryParams: { a: out.upstream, b: out.branch } });
    }
  }

  /** De wijzigingen van één bestand: Compare van de upstream tot de branch, met dat bestand gekozen. */
  protected async openFile(path: string): Promise<void> {

    const out = this.store.outgoing();

    if (out !== null) {
      await this.router.navigate(['/compare'], { queryParams: { a: out.upstream, b: out.branch, file: path } });
    }
  }

  protected async pushAll(): Promise<void> {

    if (await this.sync.push()) {
      this.stop.set(null);
    }

    await this.store.load();
  }

  protected async pushPart(): Promise<void> {

    const stop = this.stop();

    if (stop !== null && (await this.sync.pushUpTo(stop))) {
      this.stop.set(null);
    }

    await this.store.load();
  }

  protected async forcePush(): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root !== undefined && (await forcePushWithPreview(this.dialog, this.sync, root))) {
      this.stop.set(null);
    }

    await this.store.load();
  }

  protected async publish(): Promise<void> {

    await this.sync.push();
    await this.store.load();
  }
}
