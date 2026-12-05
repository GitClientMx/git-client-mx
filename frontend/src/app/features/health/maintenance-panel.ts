import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, DestroyRef, OnInit, computed, inject, input, signal } from '@angular/core';

import { UndoStore } from '../../core/state/undo-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, MaintenanceStatus, Operation } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { formatSize, plural } from '../../shared/format';
import { confirm } from '../../shared/ui/confirm-dialog';

/** Vanaf zoveel losse objecten raadt git zelf aan op te ruimen (gc.auto). */
const MANY_LOOSE = 6700;

/** Wat Optimise doet, per taak van git, in gewone taal. */
const OPTIMISE_STEPS: Record<string, string> = {
  'commit-graph': 'writes the commit graph, so the log and the graph open faster',
  'loose-objects': 'puts loose objects together in one pack file',
  'incremental-repack': 'merges small pack files into bigger ones',
};

/**
 * Het onderhoud van een grote repository, onder Repository health: wat de objecten kosten
 * (`count-objects -vH`), de caches voor een snelle `status`, `git maintenance` op de achtergrond en
 * de knop Optimise, en de sparse checkout. Elke instelling die de app verandert, kan terug via
 * Ongedaan maken; Optimise verandert geen bestanden en geen history, dus daar is niets terug te zetten.
 */
@Component({
  selector: 'app-maintenance-panel',
  templateUrl: './maintenance-panel.html',
  styleUrl: './maintenance-panel.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class MaintenancePanel implements OnInit {

  private readonly backend = inject(Backend);
  private readonly undo = inject(UndoStore);
  private readonly dialog = inject(Dialog);

  /** De repository waarvan dit het onderhoud is. */
  readonly root = input.required<string>();
  /** De naam van de repository, voor in het dialoog van de sparse checkout. */
  readonly name = input.required<string>();

  protected readonly plural = plural;
  protected readonly manyLoose = MANY_LOOSE;
  protected readonly status = signal<MaintenanceStatus | null>(null);
  protected readonly busy = signal(false);
  protected readonly optimising = signal(false);
  protected readonly error = signal<AppError | null>(null);
  protected readonly loadError = signal<AppError | null>(null);
  protected readonly notice = signal<string | null>(null);
  protected readonly problem = computed(() => {
    const error = this.error() ?? this.loadError();

    return error === null ? null : describeError(error);
  });

  private running: Operation<void> | null = null;

  constructor() {

    inject(DestroyRef).onDestroy(() => this.running?.cancel());
  }

  /** Pas hier zijn de inputs er: in de constructor is `root` nog niet gezet. */
  ngOnInit(): void {

    void this.refresh();
  }

  protected size(bytes: number): string {

    return formatSize(bytes);
  }

  /** Hoeveel procent van de objecten (in bytes) los ligt, voor de balk. */
  protected loosePercent(status: MaintenanceStatus): number {

    const total = status.objects.looseBytes + status.objects.packBytes;

    return total === 0 ? 0 : Math.max(status.objects.looseBytes > 0 ? 2 : 0, Math.round((status.objects.looseBytes / total) * 100));
  }

  protected totalSize(status: MaintenanceStatus): string {

    return formatSize(status.objects.looseBytes + status.objects.packBytes);
  }

  /**
   * Een schakelaar: zet hem eerst terug zoals hij stond, en laat de status hem omzetten als het gelukt is. Zo blijft hij niet
   * aan staan na Cancel of een fout.
   */
  protected async flip(event: Event, kind: 'fsmonitor' | 'untrackedCache' | 'background', status: MaintenanceStatus): Promise<void> {

    const box = event.target as HTMLInputElement;
    const on = box.checked;

    box.checked = !on;

    switch (kind) {
      case 'fsmonitor':
        await this.setFSMonitor(on);
        break;
      case 'untrackedCache':
        await this.setUntrackedCache(on);
        break;
      case 'background':
        await (on ? this.startMaintenance(status) : this.stopMaintenance());
        break;
    }
  }

  protected objectsText(): string {

    const objects = this.status()?.objects;

    if (objects === undefined) {
      return '';
    }

    return (
      `${plural(objects.loose, 'loose object')} (${formatSize(objects.looseBytes)}), ` +
      `${plural(objects.packed, 'object')} in ${plural(objects.packs, 'pack file')} (${formatSize(objects.packBytes)}).`
    );
  }

  protected switchText(enabled: boolean, custom: string): string {

    if (custom !== '') {
      return `Set to "${custom}", a program of your own. The app leaves it alone.`;
    }

    return enabled ? 'On for this repository.' : 'Off for this repository.';
  }

  protected optimiseText(status: MaintenanceStatus): string {

    const steps = status.optimiseTasks.map((task) => OPTIMISE_STEPS[task] ?? task);

    return `${steps.join(', ')}.`.replace(/, ([^,]*)\.$/, ' and $1.');
  }

  protected async setFSMonitor(on: boolean): Promise<void> {

    await this.change(() => this.backend.setFSMonitor(this.root(), on), `Turned ${on ? 'on' : 'off'} the file system monitor for this repository.`);
  }

  protected async setUntrackedCache(on: boolean): Promise<void> {

    await this.change(() => this.backend.setUntrackedCache(this.root(), on), `Turned ${on ? 'on' : 'off'} the untracked cache for this repository.`);
  }

  /** Vraagt eerst om bevestiging: het zet een planning op de computer, voor meer dan deze repository. */
  protected async startMaintenance(status: MaintenanceStatus): Promise<void> {

    const ok = await confirm(this.dialog, {
      title: 'Start maintenance in the background',
      message:
        'This runs "git maintenance start". Git sets up ' +
        `${status.background.scheduler} that does upkeep every hour, day and week, for every repository that has maintenance. ` +
        'On Windows that is a scheduled task in Task Scheduler: it keeps running when this app is closed.\n\n' +
        'You can stop it here, or undo it under Undo.',
      confirm: 'Start',
    });

    if (!ok) {
      return;
    }

    await this.change(() => this.backend.startMaintenance(this.root()), 'Started maintenance in the background.');
  }

  protected async stopMaintenance(): Promise<void> {

    await this.change(() => this.backend.stopMaintenance(this.root()), 'Stopped maintenance in the background for this repository.');
  }

  protected async optimise(): Promise<void> {

    this.optimising.set(true);
    this.busy.set(true);
    this.notice.set(null);
    this.error.set(null);
    this.running = this.backend.optimise(this.root());

    try {
      await this.running.result;
      this.notice.set('Optimised the repository.');
    } catch (error) {
      this.error.set(toAppError(error));
    } finally {
      this.running = null;
      this.optimising.set(false);
      this.busy.set(false);
    }

    await this.refresh();
  }

  protected stopOptimise(): void {

    this.running?.cancel();
  }

  /** Opent het dialoog van de sparse checkout, en leest daarna de status opnieuw. */
  protected async chooseFolders(): Promise<void> {

    this.notice.set(null);

    const { chooseSparseFolders } = await import('./sparse-dialog');
    const changed = await chooseSparseFolders(this.dialog, { root: this.root(), name: this.name() });

    if (changed) {
      this.notice.set('Updated the sparse checkout.');
      void this.undo.load();
    }

    await this.refresh();
  }

  private async change(action: () => Promise<void>, done: string): Promise<void> {

    this.busy.set(true);
    this.notice.set(null);
    this.error.set(null);

    try {
      await action();
      this.notice.set(done);
      // Een instelling in .git/config geeft niet altijd een melding van de watcher; Ongedaan maken moet de actie wel tonen.
      void this.undo.load();
    } catch (error) {
      this.error.set(toAppError(error));
    } finally {
      this.busy.set(false);
    }

    await this.refresh();
  }

  private async refresh(): Promise<void> {

    this.loadError.set(null);

    try {
      this.status.set(await this.backend.maintenanceStatus(this.root()));
    } catch (error) {
      this.loadError.set(toAppError(error));
    }
  }
}
