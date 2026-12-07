import { ChangeDetectionStrategy, Component, effect, inject, input, signal, untracked } from '@angular/core';

import { ToastStore } from '../core/state/toast-store';
import { Backend, TranscriptExcerpt } from '../core/wails/backend';

const ROLES: Record<string, string> = { you: 'You', claude: 'Claude', tool: 'Tool' };

/**
 * Het stuk gesprek met Claude Code waarin een commit ontstond, ingeklapt; niets als er geen bewaard is. De tekst komt
 * uit een transcript en is onbetrouwbaar: alleen als tekst tonen.
 */
@Component({
  selector: 'app-transcript-excerpt',
  template: `
    @if (excerpt(); as found) {
      <details class="excerpt">
        <summary class="excerpt__title">Conversation in which this was committed</summary>
        @if (found.shortened) {
          <p class="excerpt__note">The middle was left out to save space.</p>
        }
        @for (turn of found.turns; track $index) {
          <p class="turn turn--{{ turn.role }} selectable"><span class="turn__role">{{ roleName(turn.role) }}</span> {{ turn.text }}</p>
        }
        <p class="excerpt__note">Copied from the transcript of Claude Code; kept on this computer only.</p>
        <button type="button" class="button button--small" (click)="remove(found.commit)">Delete this copy</button>
      </details>
    }
  `,
  styles: `
    .excerpt {
      max-height: 24rem;
      overflow-y: auto;
    }

    .excerpt__title {
      cursor: pointer;
    }

    .excerpt__note {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    .turn {
      margin: var(--space-2) 0;
      overflow-wrap: anywhere;
      white-space: pre-wrap;
    }

    .turn--tool {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    .turn__role {
      font-weight: 600;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class TranscriptExcerptView {

  private readonly backend = inject(Backend);
  private readonly toasts = inject(ToastStore);

  readonly root = input.required<string | undefined>();
  readonly hash = input.required<string>();

  protected readonly excerpt = signal<TranscriptExcerpt | null>(null);

  constructor() {

    effect(() => {
      const root = this.root();
      const hash = this.hash();

      untracked(() => void this.load(root, hash));
    });
  }

  protected roleName(role: string): string {

    return ROLES[role] ?? role;
  }

  protected async remove(commit: string): Promise<void> {

    try {
      await this.backend.deleteTranscriptExcerpt(commit);
      this.excerpt.set(null);
    } catch (error) {
      this.toasts.failure(error);
    }
  }

  private async load(root: string | undefined, hash: string): Promise<void> {

    this.excerpt.set(null);

    if (root === undefined) {
      return;
    }

    try {
      const found = await this.backend.transcriptExcerpt(root, hash);

      // Intussen een andere commit gekozen: dit antwoord is niet meer van wat er staat.
      if (this.hash() === hash && this.root() === root) {
        this.excerpt.set(found);
      }
    } catch {
      // Het uittreksel is een extraatje: wat er verder over de commit staat, blijft gewoon werken.
    }
  }
}
