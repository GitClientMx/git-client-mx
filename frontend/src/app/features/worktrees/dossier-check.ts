import { ChangeDetectionStrategy, Component, DestroyRef, Injectable, Signal, computed, inject, input, signal } from '@angular/core';

/**
 * Hoe een controle in het merge-dossier ervoor staat (canvas D20): `bad` is een probleem, `warn` iets om naar te kijken,
 * `ok` gedaan en in orde, `todo` nog niet gedraaid (een hint die je kunt vragen, geen poort), `busy` loopt, `claude` een
 * oordeel van Claude.
 */
export type CheckTone = 'bad' | 'warn' | 'ok' | 'todo' | 'busy' | 'claude';

/** Het teken bij een toon: de kleur staat nooit alleen (docs/ONTWERPTAAL.md). */
const MARKS: Record<CheckTone, string> = { bad: '!', warn: '!', ok: '✓', todo: '·', busy: '…', claude: '✦' };

/**
 * De controles van één dossier: welke er zijn en hoe ze staan (voor de tellers in de kop), en welke open is. Er staat er
 * hoogstens één open; een probleem gaat vanzelf open, zolang de gebruiker zelf nog niets opende.
 */
@Injectable()
export class DossierChecks {

  private readonly tones = signal<ReadonlyMap<string, Signal<CheckTone>>>(new Map());
  private readonly chosen = signal<string | null | undefined>(undefined);

  /** Hoeveel controles per toon. */
  readonly counts = computed(() => {
    const counts: Record<CheckTone, number> = { bad: 0, warn: 0, ok: 0, todo: 0, busy: 0, claude: 0 };

    for (const tone of this.tones().values()) {
      counts[tone()]++;
    }

    return counts;
  });

  /** De open controle: wat de gebruiker koos, of anders het eerste probleem. */
  readonly open = computed(() => {
    const chosen = this.chosen();

    if (chosen !== undefined) {
      return chosen;
    }

    for (const [key, tone] of this.tones()) {
      if (tone() === 'bad') {
        return key;
      }
    }

    return null;
  });

  register(key: string, tone: Signal<CheckTone>): void {

    this.tones.update((tones) => new Map(tones).set(key, tone));
  }

  unregister(key: string): void {

    this.tones.update((tones) => {
      const next = new Map(tones);

      next.delete(key);

      return next;
    });
  }

  toggle(key: string): void {

    this.chosen.set(this.open() === key ? null : key);
  }
}

let next = 0;

/**
 * Eén controle als regel: het teken, de naam, de uitkomst in een paar woorden, en rechts de knop als hij nog gedraaid kan
 * worden (`[checkAction]`). Een klik op de regel klapt de details open (de rest van de inhoud). De details blijven in de
 * pagina als ze dicht zijn, zodat een uitslag niet verdwijnt. Een probleem staat bovenaan (`order`), een waarschuwing
 * daarna.
 */
@Component({
  selector: 'app-dossier-check',
  template: `
    <div class="check__row">
      <button type="button" class="check__toggle" [attr.aria-expanded]="isOpen()" [attr.aria-controls]="id + '-body'" (click)="toggle()">
        <span class="check__mark check__mark--{{ tone() }}" aria-hidden="true">{{ mark() }}</span>
        <span class="check__text">
          <span class="check__heading">{{ heading() }}</span>
          @if (result()) {
            <span class="check__result"> · {{ result() }}</span>
          }
        </span>
        <span class="check__chevron" aria-hidden="true">▾</span>
      </button>
      <span class="check__action"><ng-content select="[checkAction]" /></span>
    </div>
    <div class="check__body" [id]="id + '-body'" [hidden]="!isOpen()" role="region" [attr.aria-label]="heading()">
      <ng-content />
    </div>
  `,
  styleUrl: './dossier-check.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {
    class: 'check',
    '[class.check--open]': 'isOpen()',
    '[attr.data-tone]': 'tone()',
    '[style.order]': 'order()',
  },
})
export class DossierCheck {

  readonly heading = input.required<string>();
  readonly tone = input<CheckTone>('todo');
  readonly result = input('');

  private readonly checks = inject(DossierChecks, { optional: true });
  private readonly localOpen = signal(false);

  protected readonly id = `check-${next++}`;
  protected readonly mark = computed(() => MARKS[this.tone()]);
  protected readonly order = computed(() => ({ bad: -2, warn: -1 })[this.tone() as 'bad' | 'warn'] ?? 0);
  protected readonly isOpen = computed(() => (this.checks === null ? this.localOpen() : this.checks.open() === this.id));

  constructor() {

    const checks = this.checks;

    if (checks !== null) {
      // Het signaal zelf: de kop leest de toon pas als de inputs er zijn.
      checks.register(this.id, this.tone);
      inject(DestroyRef).onDestroy(() => checks.unregister(this.id));
    }
  }

  protected toggle(): void {

    if (this.checks === null) {
      this.localOpen.update((open) => !open);
    } else {
      this.checks.toggle(this.id);
    }
  }
}
