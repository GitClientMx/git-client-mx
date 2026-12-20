import { DecimalPipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, ElementRef, afterRenderEffect, computed, inject, signal, viewChild } from '@angular/core';
import { RouterLink } from '@angular/router';

import { AssistantStore } from '../../core/state/assistant-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { errorText } from '../../core/wails/error-messages';
import { DictateButton } from '../../shared/ui/dictate-button';
import { Icon } from '../../shared/ui/icon';
import { ConversationItem } from './conversation-item';
import { SavedConversations } from './saved-conversations';
import { InputText } from '../../shared/ui/field-events';

/** Vragen om mee te beginnen, als het gesprek nog leeg is. */
const SUGGESTIONS = ['What is the state of this repository?', 'Why does my merge or rebase not work?', 'Tidy up my local changes.'];

/** Binnen zoveel pixels van de onderkant blijft het gesprek meescrollen met nieuwe regels. */
const STICK_DISTANCE = 48;

/**
 * Het paneel rechts met het gesprek met Claude: vragen, wat Claude onderzoekt, het plan om goed
 * te keuren, en het herstelpunt om naar terug te gaan.
 */
@Component({
  selector: 'app-assistant-panel',
  imports: [RouterLink, DecimalPipe, ConversationItem, DictateButton, Icon, InputText, SavedConversations],
  templateUrl: './assistant-panel.html',
  styleUrl: './assistant-panel.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { role: 'complementary', 'aria-label': 'AI assistance' },
})
export class AssistantPanel {

  protected readonly store = inject(AssistantStore);
  protected readonly repository = inject(RepositoryStore);

  protected readonly suggestions = SUGGESTIONS;
  /** Of het paneel de bewaarde gesprekken toont in plaats van het lopende. */
  protected readonly showSaved = signal(false);

  private readonly log = viewChild<ElementRef<HTMLElement>>('log');
  private stick = true;

  protected readonly errorMessage = errorText(this.store.error);
  protected readonly canAsk = computed(() => this.store.heavyReady() && this.repository.isOpen());
  /** Bezig, en niet omdat Claude op de gebruiker wacht. */
  protected readonly working = computed(() => this.store.busy() && !this.store.waiting());

  constructor() {

    // Nieuwe regels in beeld houden, tenzij de gebruiker omhoog scrolde om iets terug te lezen.
    afterRenderEffect({
      write: () => {
        this.store.items();
        this.working();

        const log = this.log()?.nativeElement;

        if (log !== undefined && this.stick) {
          log.scrollTop = log.scrollHeight;
        }
      },
    });
  }

  protected onScroll(event: Event): void {

    const log = event.target as HTMLElement;

    this.stick = log.scrollHeight - log.scrollTop - log.clientHeight < STICK_DISTANCE;
  }

  protected onDraft(value: string): void {

    this.store.draft.set(value);
  }

  /** Enter verstuurt, Shift+Enter is een nieuwe regel. */
  protected onKeydown(event: KeyboardEvent): void {

    if (event.key === 'Enter' && !event.shiftKey && !event.isComposing) {
      event.preventDefault();
      this.send();
    }
  }

  protected toggleSaved(): void {

    this.showSaved.update((shown) => !shown);
    this.stick = true;
  }

  protected newConversation(): void {

    this.showSaved.set(false);
    this.store.reset();
  }

  protected send(text = this.store.draft()): void {

    this.stick = true;
    void this.store.ask(text);
  }
}
