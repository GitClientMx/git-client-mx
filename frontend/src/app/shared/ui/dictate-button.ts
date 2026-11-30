import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, input, output } from '@angular/core';

import { DictationStore } from '../../core/state/dictation-store';
import { confirm } from './confirm-dialog';
import { Icon } from './icon';
import { insertText } from './insert-text';

/**
 * Een microfoonknop om in te spreken: klik om te beginnen, klik nog eens om te stoppen. De
 * opname wordt op deze computer omgezet in tekst (whisper); de audio gaat nergens heen. De
 * tekst gaat naar `dictated`, en komt op de cursor in `target` als dat is opgegeven.
 *
 * De eerste keer moet de spraakherkenning (ongeveer 200 MB) opgehaald worden; daar vraagt de
 * knop eerst om. Waar dicteren niet kan (de servermodus, een ander besturingssysteem) is er
 * geen knop.
 */
@Component({
  selector: 'app-dictate-button',
  imports: [Icon],
  template: `
    @if (store.supported()) {
      <button
        type="button"
        class="dictate"
        [class.dictate--recording]="recording()"
        [attr.aria-pressed]="recording()"
        [attr.aria-busy]="working()"
        [attr.aria-label]="label()"
        [title]="label()"
        [disabled]="disabled() || locked()"
        (pointerenter)="warmUp()"
        (focus)="warmUp()"
        (click)="click()"
      >
        @if (store.state() === 'installing') {
          <span class="dictate__text">{{ store.percent() }}%</span>
        } @else if (transcribing()) {
          <span class="dictate__text">…</span>
        } @else {
          <app-icon [name]="recording() ? 'stop' : 'mic'" [size]="14" />
        }
      </button>
      <button
        type="button"
        class="dictate__language"
        [attr.aria-label]="languageLabel()"
        [title]="languageLabel()"
        [disabled]="locked()"
        (click)="store.nextLanguage()"
      >
        {{ store.language() }}
      </button>
      <button
        type="button"
        class="dictate__language"
        [attr.aria-label]="qualityLabel()"
        [title]="qualityLabel()"
        [disabled]="locked()"
        (click)="store.nextQuality()"
      >
        {{ store.quality() === 'accurate' ? 'best' : 'fast' }}
      </button>
      @if (store.error(); as message) {
        @if (mine) {
          <span class="dictate__error" role="alert">{{ message }}</span>
        }
      }
    }
  `,
  styles: `
    :host {
      display: inline-flex;
      align-items: center;
      gap: var(--space-2);
    }

    .dictate {
      display: inline-flex;
      flex: none;
      align-items: center;
      justify-content: center;
      min-width: 28px;
      height: 28px;
      padding: 0 var(--space-1);
      border: 1px solid transparent;
      border-radius: var(--radius-sm);
      background: none;
      color: var(--color-text-muted);
      cursor: pointer;

      &:hover:not(:disabled) {
        background: var(--color-bg-hover);
        color: var(--color-text);
      }

      &:disabled {
        opacity: 0.5;
        cursor: default;
      }

      &--recording {
        border-color: var(--color-danger);
        color: var(--color-danger);
        animation: dictate-pulse 1.2s ease-in-out infinite;
      }

      &__text {
        font-size: var(--font-size-sm);
        font-variant-numeric: tabular-nums;
      }

      &__language {
        flex: none;
        height: 20px;
        padding: 0 var(--space-1);
        border: 0;
        border-radius: var(--radius-sm);
        background: none;
        color: var(--color-text-muted);
        font-size: var(--font-size-sm);
        text-transform: uppercase;
        cursor: pointer;

        &:hover:not(:disabled) {
          background: var(--color-bg-hover);
          color: var(--color-text);
        }

        &:disabled {
          opacity: 0.5;
          cursor: default;
        }
      }

      &__error {
        color: var(--color-danger);
        font-size: var(--font-size-sm);
      }
    }

    @keyframes dictate-pulse {
      50% {
        opacity: 0.55;
      }
    }

    @media (prefers-reduced-motion: reduce) {
      .dictate--recording {
        animation: none;
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DictateButton {

  /** Het veld waar de tekst op de cursor in komt; zonder gebeurt er alleen `dictated`. */
  readonly target = input<HTMLInputElement | HTMLTextAreaElement | null>(null);
  readonly disabled = input(false);
  /** De tekst van een opname, als die iets bevat. */
  readonly dictated = output<string>();

  protected readonly store = inject(DictationStore);
  private readonly dialog = inject(Dialog);

  /** Of de laatste klik van deze knop kwam: alleen dan laat hij de melding zien. */
  protected mine = false;

  protected readonly recording = computed(() => this.store.state() === 'recording' && this.store.owner() === this);
  protected readonly transcribing = computed(() => this.store.state() === 'transcribing' && this.store.owner() === this);
  protected readonly working = computed(() => this.store.state() === 'installing' || this.transcribing());
  /** Een andere knop neemt op, of er wordt geïnstalleerd: dan kan deze niet. */
  protected readonly locked = computed(() => {
    const state = this.store.state();

    return state === 'installing' || state === 'transcribing' || (state === 'recording' && this.store.owner() !== this);
  });
  protected readonly label = computed(() => {
    if (!this.store.ready()) {
      return this.store.quality() === 'accurate'
        ? 'Dictate: download the accurate speech model first'
        : 'Dictate: download speech recognition first';
    }

    return this.recording() ? 'Stop and write what you said' : 'Dictate (speak instead of typing)';
  });

  protected readonly languageLabel = computed(() => {
    const names = { nl: 'Dutch', en: 'English', auto: 'detected automatically' };

    return `Dictation language: ${names[this.store.language()]} (click to change)`;
  });

  protected readonly qualityLabel = computed(() => {

    return this.store.quality() === 'accurate'
      ? 'Dictation model: accurate, about four times slower (click to change)'
      : 'Dictation model: fast (click to change)';
  });

  constructor() {

    if (this.store.status() === null) {
      void this.store.load();
    }
  }

  /** Opent de microfoon alvast, zodat het begin van wat je zegt niet wegvalt; niet als dit de knop is die uit staat. */
  protected warmUp(): void {

    if (!this.disabled()) {
      this.store.warmUp();
    }
  }

  protected async click(): Promise<void> {

    this.mine = true;

    if (!this.store.ready()) {
      const ok = await confirm(this.dialog, {
        title: 'Download speech recognition?',
        message: this.downloadMessage(),
        confirm: 'Download',
      });

      if (ok) {
        await this.store.install();
      }

      return;
    }

    await this.store.toggle(this, (text) => this.deliver(text));
  }

  /** Wat er opgehaald wordt: het programma (als het er nog niet is) en het model van de gekozen kwaliteit. */
  private downloadMessage(): string {

    const program = this.store.status()?.installed === true ? '' : 'whisper (a speech recognition program, 9 MB) and ';
    const model = this.store.quality() === 'accurate'
      ? 'a more accurate model (574 MB). It recognises Dutch much better, but takes about four times as long per dictation'
      : 'a model (190 MB)';

    return `To turn your voice into text, the app downloads ${program}${model}. `
      + 'Every download is checked against a fixed checksum.\n'
      + 'Your voice is recognised on this computer and is never sent anywhere.';
  }

  private deliver(text: string): void {

    const field = this.target();

    if (field !== null) {
      insertText(field, text);
    }

    this.dictated.emit(text);
  }
}
