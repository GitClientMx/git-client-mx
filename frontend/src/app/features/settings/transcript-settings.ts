import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, OnInit, inject, signal } from '@angular/core';

import { ActionState } from '../../core/state/action-state';
import { ToastStore } from '../../core/state/toast-store';
import { Backend, TranscriptStatus } from '../../core/wails/backend';
import { confirm } from '../../shared/ui/confirm-dialog';

/** Bij Instellingen, tab Claude: of de app stukken uit de transcripten van Claude Code bij commits bewaart. */
@Component({
  selector: 'app-transcript-settings',
  template: `
    <section class="card" aria-labelledby="transcripts-title">
      <h2 id="transcripts-title" class="card__title">Claude Code conversations</h2>
      @if (status(); as current) {
        <label class="check">
          <input type="checkbox" [checked]="current.enabled" [disabled]="busy()" (change)="toggle()" />
          Keep the conversation that led to a commit
        </label>
        <p class="card__hint">
          Off by default. The app reads the transcripts of Claude Code for the open repository and copies the part before each commit, so History and
          Blame can still show it after Claude Code removes the transcript. The copy stays on this computer, outside the repository, with recognised
          passwords and tokens removed.
        </p>
        <div class="row">
          <span class="card__hint">{{ current.count }} kept</span>
          <button type="button" class="button button--small" [disabled]="busy() || current.count === 0" (click)="removeAll()">Delete all</button>
        </div>
      } @else {
        <p class="card__hint">Loading…</p>
      }
    </section>
  `,
  styleUrl: './settings-card.scss',
  styles: `
    .check,
    .row {
      display: flex;
      align-items: center;
      gap: var(--space-2);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class TranscriptSettings implements OnInit {

  private readonly backend = inject(Backend);
  private readonly toasts = inject(ToastStore);
  private readonly dialog = inject(Dialog);

  protected readonly status = signal<TranscriptStatus | null>(null);
  private readonly action = ActionState.toasting(this.toasts);
  protected readonly busy = this.action.busy;

  ngOnInit(): void {

    void this.apply(() => this.backend.transcriptStatus());
  }

  protected toggle(): void {

    const enabled = !this.status()?.enabled;

    void this.apply(() => this.backend.setTranscriptCopying(enabled));
  }

  protected async removeAll(): Promise<void> {

    const ok = await confirm(this.dialog, {
      title: 'Delete all kept conversations?',
      message: 'The copies are removed and not made again. The transcripts of Claude Code itself are not touched.',
      confirm: 'Delete all',
      danger: true,
    });

    if (ok) {
      await this.apply(() => this.backend.deleteTranscriptExcerpts());
    }
  }

  private async apply(action: () => Promise<TranscriptStatus>): Promise<void> {

    const result = await this.action.run(action);

    if (result.ok) {
      this.status.set(result.value);
    }
  }
}
