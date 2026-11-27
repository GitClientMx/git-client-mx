import { Clipboard } from '@angular/cdk/clipboard';
import { Dialog } from '@angular/cdk/dialog';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { LessonStore } from '../../core/state/lesson-store';
import { LessonCandidate, LessonEvent } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { plural } from '../../shared/format';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { Icon } from '../../shared/ui/icon';
import { sentGate } from '../assistant/sent-dialog';
import { smellKindName } from './merge-queue-text';

/** Zoveel gebeurtenissen toont de lijst; de rest op verzoek. */
const SHOWN_EVENTS = 5;

/**
 * De leerlus onder de merge-wachtrij (docs/nice/leerlus.md, 62): de afwijzingen en herstelrondes die
 * de gebruiker noteerde, en de kandidaat-regels daaruit: gebeurtenissen met dezelfde smell of hetzelfde
 * bestand. Suggest rules vraagt Claude om regels voor CLAUDE.md uit wat zich minstens drie keer
 * herhaalt, en toont de diff. De app past hem nooit toe; de gebruiker neemt hem zelf over.
 */
@Component({
  selector: 'app-lessons',
  imports: [DatePipe, ErrorBanner, Icon],
  templateUrl: './lessons.html',
  styleUrl: './lessons.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class Lessons {

  protected readonly lessons = inject(LessonStore);
  private readonly clipboard = inject(Clipboard);
  private readonly dialog = inject(Dialog);

  protected readonly describe = describeError;
  protected readonly plural = plural;
  protected readonly smellKindName = smellKindName;
  protected readonly allEvents = signal(false);
  /** De kandidaat die de gebruiker aanklikte: de lijst toont dan alleen zijn gebeurtenissen. */
  protected readonly focus = signal<LessonCandidate | null>(null);
  protected readonly copied = signal(false);

  /** De gebeurtenissen die de lijst toont: die van de gekozen kandidaat, anders de nieuwste. */
  protected readonly events = computed<LessonEvent[]>(() => {
    const focus = this.focus();
    const events = this.lessons.events().filter((event) => focus === null || focus.eventIds.includes(event.id));

    return this.allEvents() ? events : events.slice(0, SHOWN_EVENTS);
  });
  protected readonly hiddenEvents = computed(() => {
    const focus = this.focus();
    const total = this.lessons.events().filter((event) => focus === null || focus.eventIds.includes(event.id)).length;

    return Math.max(0, total - this.events().length);
  });

  /** Wat een groep gemeen heeft, voor de gebruiker. */
  protected label(candidate: LessonCandidate): string {

    return candidate.kind === 'smell' ? `Same sign: ${smellKindName(candidate.label)}` : `Same file: ${candidate.label}`;
  }

  protected toggleFocus(candidate: LessonCandidate): void {

    this.focus.update((current) => (current?.key === candidate.key ? null : candidate));
    this.allEvents.set(false);
  }

  protected kindText(event: LessonEvent): string {

    switch (event.kind) {
      case 'rejected':
        return 'Rejected';
      case 'scope':
        return 'Outside the request';
      default:
        return 'Correction';
    }
  }

  protected async suggest(): Promise<void> {

    this.copied.set(false);
    await this.lessons.suggest(sentGate(this.dialog));
  }

  /** Zet de diff op het klembord, om hem zelf toe te passen op CLAUDE.md. */
  protected copyDiff(diff: string): void {

    this.copied.set(this.clipboard.copy(diff));
  }
}
