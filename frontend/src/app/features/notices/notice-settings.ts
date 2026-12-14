import { ChangeDetectionStrategy, Component, OnInit, inject, signal } from '@angular/core';

import { AppError, toAppError } from '../../core/wails/app-error';
import { AttentionKind, AttentionSetting, Backend } from '../../core/wails/backend';
import { describeErrorDetailed } from '../../core/wails/error-messages';
import { ToastStore } from '../../core/state/toast-store';
import { inputChecked } from '../../shared/format';

/** Wat bij elke soort melding staat. */
const LABELS: Record<string, string> = {
  [AttentionKind.AttentionAsking]: 'An agent asks for permission or an answer',
  [AttentionKind.AttentionDone]: 'An agent reports that it is done',
  [AttentionKind.AttentionBlocked]: 'An agent is blocked and needs help',
  [AttentionKind.AttentionQueue]: 'A branch in the merge queue is ready, fails or conflicts',
  [AttentionKind.AttentionSemantic]: 'Two agent branches merge cleanly but cannot build together',
  [AttentionKind.AttentionScheduled]: 'A scheduled run could not start, or a schedule paused itself',
  [AttentionKind.AttentionStuck]: 'An agent seems stuck: it repeats the same step, or makes no progress',
};

/**
 * Bij Instellingen: welke meldingen van het besturingssysteem de app toont. Een melding komt alleen
 * als het venster niet vooraan staat; een klik erop opent de cockpit.
 */
@Component({
  selector: 'app-notice-settings',
  template: `
    @for (notice of notices(); track notice.kind) {
      <label class="notices__toggle">
        <input type="checkbox" [checked]="notice.enabled" (change)="onChange(notice, $event)" />
        {{ label(notice) }}
      </label>
    }
    <p class="notices__hint">
      You get a desktop notification, but only while the app is not the window in front. Clicking it opens the agent’s dossier, or the Worktrees view when there is none.
    </p>

    @if (error(); as problem) {
      <p class="notices__error" role="alert">{{ describe(problem) }}</p>
    }
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
    }

    .notices__toggle {
      display: flex;
      align-items: center;
      gap: var(--space-2);
    }

    .notices__hint {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    .notices__error {
      color: var(--color-danger);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class NoticeSettings implements OnInit {

  private readonly backend = inject(Backend);
  private readonly toasts = inject(ToastStore);

  protected readonly notices = signal<AttentionSetting[]>([]);
  /** Waarom de instellingen niet laadden; een vinkje dat niet lukt, komt als toast. */
  protected readonly error = signal<AppError | null>(null);

  ngOnInit(): void {

    void this.load();
  }

  protected label(notice: AttentionSetting): string {

    return LABELS[notice.kind] ?? notice.kind;
  }

  protected describe(error: AppError): string {

    return describeErrorDetailed(error);
  }

  protected async onChange(notice: AttentionSetting, event: Event): Promise<void> {

    const enabled = inputChecked(event);

    try {
      await this.backend.setNotice(notice.kind, enabled);
    } catch (error) {
      this.toasts.failure(error);
    }

    // De instellingen zijn de bron van de waarheid: ook na een fout laat het vinkje zien wat er staat.
    await this.load();
  }

  private async load(): Promise<void> {

    try {
      this.notices.set(await this.backend.notices());
      this.error.set(null);
    } catch (error) {
      this.error.set(toAppError(error));
    }
  }
}
