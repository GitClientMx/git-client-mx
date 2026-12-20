import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, Signal, computed, effect, inject, signal } from '@angular/core';

import { SentGate } from '../../core/state/prompt-gate';
import { PromptPart, PromptPreview } from '../../core/wails/backend';
import { providerName } from '../../shared/ai-providers';
import { splitRedacted } from '../../shared/redacted-text';
import { openDialog } from '../../shared/ui/open-dialog';
import { hasRemaining, isFenceLine, keptText, lineId, partLines } from './struck';
import { inputChecked } from '../../shared/format';
import { toggled } from '../../shared/toggled';

/** Wat de dialoog aan de aanroeper geeft: wat Claude niet mag lezen. */
export interface SentChoice {
  /** De id's van de doorgestreepte stukken. */
  excluded: string[];
}

/** Wat de dialoog nodig heeft. */
export interface SentData {
  preview: PromptPreview;
  /**
   * Bewaart de instelling "eerst bevestigen" voor de repository. Zonder (de backend wacht zelf op dit venster, voor
   * een route zonder eigen venster) is er geen vinkje.
   */
  setConfirm?: (confirm: boolean) => Promise<void>;
  /** Wordt waar als de backend niet meer wacht (afgebroken of verlopen): het venster sluit dan zonder antwoord. */
  gone?: Signal<boolean>;
}

/**
 * Show what is sent: de exacte tekst die naar Claude gaat, na redactie, met elke `<redacted>` gemarkeerd.
 * De gebruiker kan een bestand doorstrepen; dat stuk gaat dan niet mee. Send stuurt precies wat hier staat.
 * Een vinkje bewaart per repository dat dit venster altijd eerst komt.
 */
@Component({
  selector: 'app-sent-dialog',
  template: `
    <div class="dialog dialog--wide sent">
      <h2 id="sent-title" class="dialog__title">What is sent to {{ recipient }}</h2>
      <p id="sent-message" class="dialog__message">
        This is the exact text, as it goes to <span class="mono">{{ destination }}</span>{{ local ? (preview.prompt.remote ? ' (another machine)' : ' (this computer)') : '' }}.
        Passwords and tokens the app recognised are already replaced by
        <span class="sent__redacted">&lt;redacted&gt;</span>. Strike a file to leave it out, or open "Strike single lines" to leave out single lines.
      </p>
      @if (preview.prompt.remote) {
        <p class="sent__remote" role="alert">This is not your computer. The text leaves it for {{ destination }}.</p>
      }

      <details class="sent__system">
        <summary>Instructions to {{ recipient }} ({{ preview.prompt.model }})</summary>
        <pre class="sent__text selectable" tabindex="0">{{ preview.prompt.system }}</pre>
      </details>

      <ul class="sent__parts">
        @for (part of preview.prompt.parts; track part.id) {
          <li class="sent__part" [class.sent__part--struck]="isStruck(part)">
            @if (part.optional) {
              <label class="sent__label">
                <input type="checkbox" [checked]="!isStruck(part)" (change)="toggle(part)" />
                <span class="sent__name mono">{{ part.label }}</span>
                @if (part.redactions > 0) {
                  <span class="sent__count">{{ part.redactions }} hidden</span>
                }
              </label>
            }
            <pre class="sent__text selectable" tabindex="0">@for (segment of segments(part); track $index) {<span [class.sent__redacted]="segment.redacted">{{ segment.text }}</span>}</pre>
            @if (part.optional && !isStruck(part) && lines(part).length > 1) {
              <details class="sent__lines" (toggle)="onToggleLines(part, $event)">
                <summary>Strike single lines{{ struckLines(part) > 0 ? ' (' + struckLines(part) + ' struck)' : '' }}</summary>
                @if (isExpanded(part)) {
                  <ul class="sent__linelist">
                    @for (line of lines(part); track $index) {
                      <li class="sent__line" [class.sent__line--struck]="isLineStruck(part, $index)">
                        <label>
                          <input
                            type="checkbox" [checked]="!isLineStruck(part, $index)" [disabled]="fenced(part, $index)"
                            [attr.aria-label]="'Send line ' + ($index + 1)" (change)="toggleLine(part, $index)"
                          />
                          <code class="sent__code">@for (segment of segmentsOf(line); track $index) {<span [class.sent__redacted]="segment.redacted">{{ segment.text }}</span>}</code>
                        </label>
                      </li>
                    }
                  </ul>
                }
              </details>
            }
          </li>
        }
      </ul>

      <p class="dialog__hint">{{ summary() }}</p>
      @if (data.setConfirm) {
        <label class="dialog__option">
          <input type="checkbox" [checked]="confirm()" (change)="onConfirm($event)" />
          Always show this before sending anything to an AI provider or a local model from this repository
        </label>
      } @else {
        <p class="dialog__hint">This repository is set to show this first. Nothing is sent until you choose Send.</p>
      }

      <div class="dialog__actions">
        <button type="button" class="button" (click)="ref.close(null)">Cancel</button>
        <button type="button" class="button button--primary" cdkFocusInitial [disabled]="!canSend()" (click)="send()">Send to {{ recipient }}</button>
      </div>
    </div>
  `,
  styles: `
    .sent__parts {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
      max-height: 22rem;
      margin: 0;
      padding: 0;
      overflow-y: auto;
      list-style: none;
    }

    .sent__label {
      display: flex;
      align-items: center;
      gap: var(--space-1);
    }

    .sent__count {
      color: var(--color-warning);
      font-size: var(--font-size-sm);
    }

    .sent__text {
      margin: var(--space-1) 0 0;
      padding: var(--space-1) var(--space-2);
      border-radius: var(--radius-sm);
      background: var(--color-bg-sunken);
      font-size: var(--font-size-sm);
      white-space: pre-wrap;
      overflow-wrap: anywhere;
    }

    .sent__linelist {
      max-height: 12rem;
      margin: var(--space-1) 0 0;
      padding: 0;
      overflow-y: auto;
      list-style: none;
    }

    .sent__line--struck .sent__code {
      opacity: 0.5;
      text-decoration: line-through;
    }

    .sent__code {
      font-family: var(--font-mono);
      font-size: var(--font-size-sm);
      white-space: pre-wrap;
      overflow-wrap: anywhere;
    }

    .sent__part--struck .sent__text {
      opacity: 0.5;
      text-decoration: line-through;
    }

    .sent__redacted {
      background: var(--color-warning);
      color: var(--color-bg);
      border-radius: var(--radius-sm);
    }

    .sent__system {
      margin-bottom: var(--space-2);
    }

    .sent__remote {
      color: var(--color-warning);
      font-weight: bold;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SentDialog {

  protected readonly data = inject<SentData>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<SentChoice | null>>(DialogRef);

  protected readonly preview = this.data.preview;
  /** Of de tekst naar een lokaal model gaat (roadmap 74); leeg is Claude. */
  protected readonly local = this.data.preview.prompt.provider === 'local';
  protected readonly recipient = this.local ? 'the local model' : providerName(this.data.preview.prompt.provider);
  protected readonly destination = this.data.preview.prompt.destination || 'api.anthropic.com';
  protected readonly confirm = signal(this.data.preview.confirm);
  /** De doorgestreepte onderdelen: het id van een stuk, of van een regel ervan (`stuk#regel`). */
  private readonly struck = signal<ReadonlySet<string>>(new Set());
  /** De stukken waarvan de regels uitgeklapt zijn: een grote diff telt duizenden regels, die niet allemaal getoond hoeven. */
  private readonly expanded = signal<ReadonlySet<string>>(new Set());

  /** Er moet iets overblijven om te lezen: een stuk met een regel die niet is doorgestreept. Zonder optionele stukken gaat de tekst als geheel. */
  protected readonly canSend = computed(() => hasRemaining(this.preview.prompt.parts, this.struck()));
  protected readonly summary = computed(() => {
    const kept = this.preview.prompt.parts.map((part) => ({ part, text: keptText(part, this.struck()) })).filter((entry) => entry.text !== null);
    const characters = kept.reduce((total, entry) => total + (entry.text?.length ?? 0), 0);
    const redactions = kept.reduce((total, entry) => total + (entry.text?.split('<redacted>').length ?? 1) - 1, 0);

    return `${characters.toLocaleString('en')} characters, ${redactions} replaced by <redacted>. What is sent is kept in the command log.`;
  });

  constructor() {

    // De backend wacht niet meer (afgebroken of verlopen): zonder antwoord sluiten.
    effect(() => {
      if (this.data.gone?.() === true) {
        this.ref.close(null);
      }
    });
  }

  protected isStruck(part: PromptPart): boolean {

    return this.struck().has(part.id);
  }

  protected segments(part: PromptPart): ReturnType<typeof splitRedacted> {

    return splitRedacted(part.text);
  }

  protected segmentsOf(text: string): ReturnType<typeof splitRedacted> {

    return splitRedacted(text);
  }

  protected lines(part: PromptPart): string[] {

    return partLines(part);
  }

  protected isLineStruck(part: PromptPart, index: number): boolean {

    return this.struck().has(lineId(part, index)) && !isFenceLine(part, index);
  }

  /** De afbakening van tekst van anderen gaat altijd mee; hij is niet door te strepen. */
  protected fenced(part: PromptPart, index: number): boolean {

    return isFenceLine(part, index);
  }

  /** Hoeveel regels van het stuk zijn doorgestreept. */
  protected struckLines(part: PromptPart): number {

    return partLines(part).filter((_line, index) => this.struck().has(lineId(part, index))).length;
  }

  protected isExpanded(part: PromptPart): boolean {

    return this.expanded().has(part.id);
  }

  protected onToggleLines(part: PromptPart, event: Event): void {

    const open = (event.target as HTMLDetailsElement).open;

    this.expanded.update((current) => toggled(current, part.id, open));
  }

  protected toggle(part: PromptPart): void {

    this.flip(part.id);
  }

  protected toggleLine(part: PromptPart, index: number): void {

    this.flip(lineId(part, index));
  }

  protected async onConfirm(event: Event): Promise<void> {

    const checked = inputChecked(event);

    this.confirm.set(checked);
    await this.data.setConfirm?.(checked);
  }

  protected send(): void {

    this.ref.close({ excluded: [...this.struck()] });
  }

  private flip(id: string): void {

    this.struck.update((current) => toggled(current, id));
  }
}

/** De poort die een store gebruikt om de preview te laten zien (`sendGated`): het venster Show what is sent. */
export function sentGate(dialog: Dialog): SentGate {

  return async (preview, setConfirm) => (await showSent(dialog, { preview, setConfirm }))?.excluded ?? null;
}

/**
 * Toont wat er naar Claude gaat.
 *
 * @returns de doorgestreepte stukken als de gebruiker verstuurt, `null` bij annuleren.
 */
export async function showSent(dialog: Dialog, data: SentData): Promise<SentChoice | null> {

  return (await openDialog<SentChoice | null, SentData>(dialog, SentDialog, { data, ariaLabelledBy: 'sent-title' })) ?? null;
}
