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
  template: `
    <section class="maintenance" aria-labelledby="maintenance-title">
      <h3 id="maintenance-title" class="maintenance__title">Speed and upkeep</h3>

      @if (status(); as status) {
        <ul class="maintenance__list">
          <li class="item" data-item="objects">
            <h4 class="item__title">Objects</h4>
            <p class="item__summary">{{ objectsText() }}</p>
            @if (status.objects.garbage > 0) {
              <p class="item__explanation">
                {{ plural(status.objects.garbage, 'file') }} ({{ size(status.objects.garbageBytes) }}) in the object folder {{ status.objects.garbage === 1 ? 'is' : 'are' }} not git
                objects. They are usually leftovers of an interrupted command.
              </p>
            }
            @if (status.objects.loose >= manyLoose) {
              <p class="item__explanation">Many loose objects slow git down. Optimise puts them together.</p>
            }
          </li>

          <li class="item" data-item="fsmonitor">
            <h4 class="item__title">File system monitor <span class="mono">core.fsmonitor</span></h4>
            <p class="item__summary">{{ switchText(status.fsmonitor.enabled, status.fsmonitor.custom) }}</p>
            <p class="item__explanation">
              Git keeps a background process that watches your working folder, so "git status" does not have to walk every folder. It helps most in
              big repositories. It only changes this repository. The app itself always runs git with the monitor off, for safety; your terminal and
              other tools do use it.
            </p>
            @if (!status.fsmonitor.supported) {
              <p class="item__explanation">Git only has its own file system monitor on Windows and macOS.</p>
            } @else if (status.fsmonitor.custom === '') {
              <div class="button-row">
                <button type="button" class="button button--small" [disabled]="busy()" (click)="setFSMonitor(!status.fsmonitor.enabled)">
                  {{ status.fsmonitor.enabled ? 'Turn off' : 'Turn on' }}
                </button>
              </div>
            }
          </li>

          <li class="item" data-item="untrackedCache">
            <h4 class="item__title">Untracked cache <span class="mono">core.untrackedCache</span></h4>
            <p class="item__summary">{{ switchText(status.untrackedCache.enabled, status.untrackedCache.custom) }}</p>
            <p class="item__explanation">
              Git remembers which files each folder had that it does not track, so "git status" can skip folders that did not change. It only
              changes this repository.
            </p>
            @if (status.untrackedCache.custom === '') {
              <div class="button-row">
                <button type="button" class="button button--small" [disabled]="busy()" (click)="setUntrackedCache(!status.untrackedCache.enabled)">
                  {{ status.untrackedCache.enabled ? 'Turn off' : 'Turn on' }}
                </button>
              </div>
            }
          </li>

          <li class="item" data-item="background">
            <h4 class="item__title">Maintenance in the background <span class="mono">git maintenance</span></h4>
            <p class="item__summary">{{ status.background.registered ? 'On for this repository.' : 'Off for this repository.' }}</p>
            <p class="item__explanation">
              Git does the same upkeep as Optimise on a schedule: every hour, day and week. To do that it sets up {{ status.background.scheduler }}, for
              every repository that has maintenance, not just this one. On Windows that is a scheduled task: it shows in Task Scheduler and keeps
              running when this app is closed. Stopping removes this repository from it, and the scheduled task as well when no other repository is left.
            </p>
            <div class="button-row">
              @if (status.background.registered) {
                <button type="button" class="button button--small" [disabled]="busy()" (click)="stopMaintenance()">Stop maintenance</button>
              } @else {
                <button type="button" class="button button--small" [disabled]="busy()" (click)="startMaintenance(status)">Start maintenance…</button>
              }
            </div>
          </li>

          <li class="item" data-item="optimise">
            <h4 class="item__title">Optimise</h4>
            <p class="item__summary">Runs the upkeep once, now.</p>
            <p class="item__explanation">
              {{ optimiseText(status) }} Nothing is deleted and nothing goes over the network: your files, branches and history stay as they are, so
              there is nothing to undo. On a big repository it can take minutes; you can stop it.
            </p>
            <div class="button-row">
              @if (optimising()) {
                <button type="button" class="button button--small" (click)="stopOptimise()">Stop</button>
              } @else {
                <button type="button" class="button button--small" [disabled]="busy()" (click)="optimise()">Optimise</button>
              }
            </div>
          </li>

          <li class="item" data-item="sparse">
            <h4 class="item__title">Sparse checkout</h4>
            <p class="item__summary">Only have the folders you work in on your disk.</p>
            @if (status.partial) {
              <p class="item__explanation">
                This is a partial clone: git fetches files from the remote when it needs them, also for a blame or a diff. That is waiting, not an error.
              </p>
            }
            <div class="button-row">
              <button type="button" class="button button--small" [disabled]="busy()" (click)="chooseFolders()">Choose folders…</button>
            </div>
          </li>
        </ul>
      } @else if (loadError() === null) {
        <p class="dialog__message" role="status">Reading the repository…</p>
      }

      @if (optimising()) {
        <p class="dialog__message" role="status">Optimising. This can take a while for a big repository.</p>
      }
      @if (notice(); as text) {
        <p class="maintenance__notice" role="status">{{ text }}</p>
      }
      @if (problem(); as text) {
        <div role="alert">
          <p class="dialog__error">{{ text }}</p>
          @if (error()?.detail; as detail) {
            <p class="maintenance__detail mono selectable">{{ detail }}</p>
          }
        </div>
      }
    </section>
  `,
  styles: `
    .maintenance {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);

      &__title {
        font-size: var(--font-size-md);
        font-weight: 600;
      }

      &__list {
        display: flex;
        flex-direction: column;
        gap: var(--space-3);
        margin: 0;
        padding: 0;
        list-style: none;
      }

      &__notice {
        color: var(--color-success);
      }

      &__detail {
        max-height: 120px;
        overflow: auto;
        color: var(--color-text-muted);
        font-size: var(--font-size-sm);
        white-space: pre-wrap;
      }
    }

    .item {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
      padding-bottom: var(--space-3);
      border-bottom: 1px solid var(--color-border);

      &__title {
        font-weight: 600;
      }

      &__explanation {
        color: var(--color-text-muted);
      }
    }
  `,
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

    return enabled ? 'On for this repository.' : 'Off.';
  }

  protected optimiseText(status: MaintenanceStatus): string {

    const steps = status.optimiseTasks.map((task) => OPTIMISE_STEPS[task] ?? task);

    return `It ${steps.join(', ')}.`.replace(/, ([^,]*)\.$/, ' and $1.');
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
