import { ChangeDetectionStrategy, Component, OnInit, inject, signal } from '@angular/core';

import { ActionState } from '../../core/state/action-state';
import { ToastStore } from '../../core/state/toast-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { AutostartStatus, Backend } from '../../core/wails/backend';
import { describeErrorDetailed } from '../../core/wails/error-messages';
import { inputChecked } from '../../shared/format';

/** Bij Instellingen: de app met Windows laten starten, in de tray. Standaard uit. */
@Component({
  selector: 'app-autostart-settings',
  template: `
    @if (status(); as current) {
      @if (current.supported) {
        <label class="autostart__toggle">
          <input type="checkbox" [checked]="current.enabled" [disabled]="busy()" (change)="onChange($event)" />
          Start when I sign in to Windows, in the tray
        </label>
        <p class="autostart__hint">
          Only the tray icon shows then; agents can already reach the app over MCP. Starting the app yourself always opens the window,
          and if it is already running, that brings its window forward.
        </p>
      } @else {
        <p class="autostart__hint">This build cannot start with Windows.</p>
      }
    } @else if (loadError(); as problem) {
      <!-- Buiten het blok van de status: zonder status was deze fout anders nooit te zien. -->
      <p class="autostart__error" role="alert">{{ describe(problem) }}</p>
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
  /** Een mislukt vinkje komt als toast; de checkbox toont daarna wat er echt in het register staat. */
  private readonly action = ActionState.toasting(inject(ToastStore));
  protected readonly loadError = signal<AppError | null>(null);

  protected readonly busy = this.action.busy;

  ngOnInit(): void {

    void this.load();
  }

  private async load(): Promise<void> {

    try {
      this.status.set(await this.backend.autostartStatus());
    } catch (error) {
      this.loadError.set(toAppError(error));
    }
  }

  protected describe(error: AppError): string {

    return describeErrorDetailed(error);
  }

  protected async onChange(event: Event): Promise<void> {

    const enabled = inputChecked(event);

    await this.action.run(async () => {
      try {
        await this.backend.setAutostart(enabled);
      } finally {
        // Het register is de bron van de waarheid: ook na een fout laat de checkbox zien wat er staat.

        try {
          this.status.set(await this.backend.autostartStatus());
        } catch {
          // Zonder status blijft de checkbox staan zoals hij was.
        }
      }
    });
  }
}
