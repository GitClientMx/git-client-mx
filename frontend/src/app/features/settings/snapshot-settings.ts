import { ChangeDetectionStrategy, Component, OnInit, computed, inject, signal } from '@angular/core';

import { ActionState } from '../../core/state/action-state';
import { ToastStore } from '../../core/state/toast-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { InputText } from '../../shared/ui/field-events';

/** De grenzen van de backend (settings.Snapshots). */
export const MAX_INTERVAL_MINUTES = 120;
export const MAX_KEEP_DAYS = 90;

/** Bij Instellingen: hoe vaak de app een snapshot van ongecommit werk maakt en hoe lang hij hem bewaart. */
@Component({
  selector: 'app-snapshot-settings',
  imports: [InputText],
  template: `
    <div class="snapshots__row">
      <label class="snapshots__field">
        Take a snapshot every
        <input type="number" min="1" [max]="maxInterval" [value]="interval()" (appInput)="interval.set($event)" />
        minutes
      </label>
      <label class="snapshots__field">
        Keep snapshots for
        <input type="number" min="1" [max]="maxDays" [value]="days()" (appInput)="days.set($event)" />
        days
      </label>
      <button type="button" class="button button--small" [disabled]="!valid() || !dirty() || busy()" (click)="save()">Save</button>
    </div>

    <p class="snapshots__hint">
      The app saves your uncommitted work, also in the other worktrees of an open repository, as a hidden snapshot you can restore from
      Lost &amp; found. Between 1 and {{ maxInterval }} minutes, and 1 and {{ maxDays }} days. The default is every 10 minutes, for 7 days.
    </p>

    @if (errorMessage(); as message) {
      <p class="snapshots__error" role="alert">{{ message }}</p>
    }
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
    }

    .snapshots__row {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--space-3);
    }

    .snapshots__field {
      display: flex;
      align-items: center;
      gap: var(--space-2);

      input {
        width: 5rem;
      }
    }

    .snapshots__hint {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    .snapshots__error {
      color: var(--color-danger);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SnapshotSettings implements OnInit {

  private readonly backend = inject(Backend);
  private readonly toasts = inject(ToastStore);

  protected readonly maxInterval = MAX_INTERVAL_MINUTES;
  protected readonly maxDays = MAX_KEEP_DAYS;

  protected readonly interval = signal('10');
  protected readonly days = signal('7');
  private readonly action = new ActionState();
  /** Waarom lezen niet lukte; los van de fout van opslaan, want lezen loopt buiten een actie. */
  private readonly loadError = signal<AppError | null>(null);

  protected readonly busy = this.action.busy;
  protected readonly error = computed(() => this.action.error() ?? this.loadError());

  private readonly stored = signal<{ intervalMinutes: number; keepDays: number } | null>(null);

  protected readonly valid = computed(() => inRange(this.interval(), MAX_INTERVAL_MINUTES) && inRange(this.days(), MAX_KEEP_DAYS));
  protected readonly dirty = computed(() => {
    const stored = this.stored();

    return stored === null || String(stored.intervalMinutes) !== this.interval() || String(stored.keepDays) !== this.days();
  });
  protected readonly errorMessage = computed(() => {
    const error = this.error();

    return error === null ? null : describeError(error);
  });

  ngOnInit(): void {

    void this.load();
  }

  protected async save(): Promise<void> {

    const intervalMinutes = Number(this.interval());
    const keepDays = Number(this.days());

    this.loadError.set(null);

    await this.action.run(async () => {
      await this.backend.setSnapshotSettings(intervalMinutes, keepDays);
      this.stored.set({ intervalMinutes, keepDays });
      this.toasts.success('Saved the snapshot settings.');
    });
  }

  private async load(): Promise<void> {

    try {
      const current = await this.backend.snapshotSettings();

      this.stored.set(current);
      this.interval.set(String(current.intervalMinutes));
      this.days.set(String(current.keepDays));
    } catch (error) {
      this.loadError.set(toAppError(error));
    }
  }
}

function inRange(value: string, max: number): boolean {

  return /^\d+$/.test(value) && Number(value) >= 1 && Number(value) <= max;
}
