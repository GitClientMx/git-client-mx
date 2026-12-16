import { Dialog } from '@angular/cdk/dialog';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { LessonStore } from '../../core/state/lesson-store';
import { LessonEvent, Rule } from '../../core/wails/backend';
import { Icon } from '../../shared/ui/icon';
import { eventDetail, eventKind, noteText, rulesSentence } from './lessons-text';
import { makeRule } from './rule-dialog';

/** Zoveel notities toont de lijst; de rest op verzoek. */
const SHOWN_EVENTS = 8;

/**
 * Het bord Rules in Worktrees: links de regels die in CLAUDE.md staan, rechts de notities over het werk van agents waar nog
 * geen regel van gemaakt is, elk met Make a rule. Add a rule in de kop maakt er een zonder notitie.
 */
@Component({
  selector: 'app-lessons',
  imports: [DatePipe, Icon],
  templateUrl: './lessons.html',
  styleUrl: './lessons.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class Lessons {

  protected readonly lessons = inject(LessonStore);
  private readonly dialog = inject(Dialog);

  protected readonly eventKind = eventKind;
  protected readonly eventDetail = eventDetail;
  protected readonly noteText = noteText;
  protected readonly allEvents = signal(false);

  protected readonly sentence = computed(() => rulesSentence(this.lessons.rules().length, this.lessons.events().length));
  protected readonly events = computed(() => (this.allEvents() ? this.lessons.events() : this.lessons.events().slice(0, SHOWN_EVENTS)));
  protected readonly hiddenEvents = computed(() => this.lessons.events().length - this.events().length);

  /** Een regel die de app niet toevoegde (of die daarna veranderde) heeft geen datum. */
  protected added(rule: Rule): Date | null {

    const date = new Date(rule.added);

    // Go's nultijd is het jaar 1.
    return date.getFullYear() > 1 ? date : null;
  }

  protected async addRule(): Promise<void> {

    await makeRule(this.dialog, this.lessons, '');
  }

  protected async make(event: LessonEvent): Promise<void> {

    await makeRule(this.dialog, this.lessons, noteText(event), event.id);
  }
}
