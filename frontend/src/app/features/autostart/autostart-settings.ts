import { ChangeDetectionStrategy, Component, OnInit, inject, signal } from '@angular/core';

import { AppError, toAppError } from '../../core/wails/app-error';
import { AutostartStatus, Backend } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';

/** Bij Instellingen: de app met Windows laten starten, geminimaliseerd. Standaard uit. */
@Component({
  selector: 'app-autostart-settings',
  template: `
    @if (status(); as current) {
      @if (current.supported) {
        <label class="autostart__toggle">
          <input type="checkbox" [checked]="current.enabled" [disabled]="busy()" (change)="onChange($event)" />
          Start when I sign in to Windows, minimized
        </label>
        <p class="autostart__hint">
          The window then waits in the taskbar. Starting the app yourself always opens the window, and if it is already running, that
          brings its window forward.
        </p>
      } @else {
        <p class="autostart__hint">This build cannot start with Windows.</p>
      }

      @if (error(); as problem) {
        <p class="autostart__error" role="alert">{{ describe(problem) }}</p>
      }
    }
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
    }

    .autostart__toggle {
      display: flex;
      align-items: center;
      gap: var(--space-2);
    }

    .autostart__hint {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    .autostart__error {
      color: var(--color-danger);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AutostartSettings implements OnInit {

  private readonly backend = inject(Backend);

  protected readonly status = signal<AutostartStatus | null>(null);
  protected readonly busy = signal(false);
  protected readonly error = signal<AppError | null>(null);

  ngOnInit(): void {

    void this.load();
  }

  private async load(): Promise<void> {

    try {
      this.status.set(await this.backend.autostartStatus());
    } catch (error) {
      this.error.set(toAppError(error));
    }
  }

  protected describe(error: AppError): string {

    return `${describeError(error)}${error.detail ? ` (${error.detail})` : ''}`;
  }

  protected async onChange(event: Event): Promise<void> {

    const enabled = (event.target as HTMLInputElement).checked;

    this.busy.set(true);
    this.error.set(null);

    try {
      await this.backend.setAutostart(enabled);
    } catch (error) {
      this.error.set(toAppError(error));
    } finally {
      // Het register is de bron van de waarheid: ook na een fout laat de checkbox zien wat er staat.

      try {
        this.status.set(await this.backend.autostartStatus());
      } catch {
        // Zonder status blijft de checkbox staan zoals hij was.
      }

      this.busy.set(false);
    }
  }
}
