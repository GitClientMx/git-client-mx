import { Clipboard } from '@angular/cdk/clipboard';
import { Dialog } from '@angular/cdk/dialog';
import { DatePipe, NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { LessonStore, RULES_COMMIT_MESSAGE } from '../../core/state/lesson-store';
import { LessonCandidate, LessonEvent } from '../../core/wails/backend';
import { plural } from '../../shared/format';
import { Icon } from '../../shared/ui/icon';
import { confirm } from '../../shared/ui/confirm-dialog';
import { sentGate } from '../assistant/sent-dialog';
import { eventDetail, eventKind, habitOf, lessonSentence, READY_AT, ruleCounts, ruleHint, ruleSubject, ruleVerdict, silentText, stillNeeded } from './lessons-text';
import { smellKindName } from './merge-queue-text';

/** Zoveel notities toont de lijst; de rest op verzoek. */
const SHOWN_EVENTS = 5;
/** Zoveel bestanden toont de lijst van patronen; de rest op verzoek. */
const SHOWN_FILES = 5;

/**
 * De leerlus als bord in Worktrees (docs/ONTWIKKELEN.md, 62; canvas D31). Bovenaan één zin en in drie stappen hoe het werkt:
 * de gebruiker stuurt werk terug, de app ziet wat terugkomt (dezelfde smell of hetzelfde bestand), en Claude stelt regels voor
 * CLAUDE.md voor uit wat minstens drie keer terugkwam. Links de patronen (smells als gewoontes in gewone woorden, dan de
 * bestanden) met hoe dicht ze bij een regel zijn, rechts de notities erachter als kaarten, of het voorstel van Claude als diff.
 * De app past die nooit toe; de gebruiker neemt hem zelf over.
 */
@Component({
  selector: 'app-lessons',
  imports: [DatePipe, Icon, NgTemplateOutlet],
  templateUrl: './lessons.html',
  styleUrl: './lessons.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class Lessons {

  protected readonly lessons = inject(LessonStore);
  private readonly clipboard = inject(Clipboard);
  private readonly dialog = inject(Dialog);

  protected readonly plural = plural;
  protected readonly smellKindName = smellKindName;
  protected readonly habitOf = habitOf;
  protected readonly eventKind = eventKind;
  protected readonly eventDetail = eventDetail;
  protected readonly silentText = silentText;
  protected readonly stillNeeded = stillNeeded;
  protected readonly ruleVerdict = ruleVerdict;
  protected readonly ruleSubject = ruleSubject;
  protected readonly ruleCounts = ruleCounts;
  protected readonly ruleHint = ruleHint;
  protected readonly readyAt = READY_AT;
  protected readonly allEvents = signal(false);
  protected readonly allFiles = signal(false);
  /** De kandidaat die de gebruiker aanklikte: de lijst toont dan alleen zijn gebeurtenissen. */
  protected readonly focus = signal<LessonCandidate | null>(null);
  protected readonly copied = signal(false);

  /** De patronen uit de wachtrij: dezelfde smell in meer notities. */
  protected readonly habits = computed(() => this.lessons.candidates().filter((candidate) => candidate.kind === 'smell'));
  /** De bestanden die in meer notities terugkomen. */
  protected readonly files = computed(() => this.lessons.candidates().filter((candidate) => candidate.kind !== 'smell'));
  protected readonly shownFiles = computed(() => (this.allFiles() ? this.files() : this.files().slice(0, SHOWN_FILES)));
  /** Hoeveel patronen klaar zijn voor een regel: daaruit vraagt Suggest rules. */
  protected readonly ready = computed(() => this.lessons.candidates().filter((candidate) => candidate.enough).length);
  protected readonly sentence = computed(() => lessonSentence(this.lessons.events().length, this.ready()));
  /** Hoeveel notities de rechterkolom toont van hoeveel. */
  protected readonly total = computed(() => {
    const focus = this.focus();

    return this.lessons.events().filter((event) => focus === null || focus.eventIds.includes(event.id)).length;
  });

  /** De gebeurtenissen die de lijst toont: die van de gekozen kandidaat, anders de nieuwste. */
  protected readonly events = computed<LessonEvent[]>(() => {
    const focus = this.focus();
    const events = this.lessons.events().filter((event) => focus === null || focus.eventIds.includes(event.id));

    return this.allEvents() ? events : events.slice(0, SHOWN_EVENTS);
  });
  protected readonly hiddenEvents = computed(() => Math.max(0, this.total() - this.events().length));

  /** Wat een patroon gemeen heeft, voor de gebruiker: de gewoonte, of het bestand. */
  protected label(candidate: LessonCandidate): string {

    return candidate.kind === 'smell' ? habitOf(candidate.label) : candidate.label;
  }

  /** De stipjes voor een patroon dat nog niet klaar is: gevuld wat er is, leeg wat nog nodig is. */
  protected dots(candidate: LessonCandidate): boolean[] {

    return Array.from({ length: READY_AT }, (_, index) => index < candidate.count);
  }

  protected toggleFocus(candidate: LessonCandidate): void {

    this.focus.update((current) => (current?.key === candidate.key ? null : candidate));
    this.allEvents.set(false);
  }

  protected async suggest(): Promise<void> {

    this.copied.set(false);
    await this.lessons.suggest(sentGate(this.dialog));
  }

  /**
   * Zet de regels in CLAUDE.md, na een bevestiging die zegt wat er gebeurt. Met `commit` komt er een commit van alleen dat bestand;
   * staat er al iets anders gestaged, dan zou dat meegaan, en dan voegt de app de regels alleen toe.
   */
  protected async addRules(commit: boolean): Promise<void> {

    const suggestion = this.lessons.suggestion();
    const target = commit ? await this.lessons.rulesTarget() : null;

    if (suggestion === null || (commit && target === null)) {
      return;
    }

    const file = suggestion.file;
    const rules = plural(suggestion.rules.length, 'rule');
    const others = target?.others ?? [];
    const together = commit && others.length === 0;
    const place = `They go at the end of ${file}, under "Rules from rejected agent work", with a restore point first.`;
    let message = `${place} Nothing is committed: review the change in Changes.`;

    if (together) {
      message = `${place} Then the app commits only ${file}${target?.branch ? ` on ${target.branch}` : ''}: "${RULES_COMMIT_MESSAGE}". Undo takes it back.`;
    } else if (commit) {
      const staged = `${plural(others.length, 'other file')} ${others.length === 1 ? 'is' : 'are'} staged and would go into the same commit`;

      message = `${staged}, so the app only adds the rules. ${place} Commit them yourself in Changes.`;
    }

    const ok = await confirm(this.dialog, {
      title: together ? `Add ${rules} to ${file} and commit?` : `Add ${rules} to ${file}?`,
      message,
      confirm: together ? 'Add and commit' : `Add to ${file}`,
    });

    if (ok) {
      await this.lessons.applySuggestion(together);
    }
  }

  /** Zet de diff op het klembord, om hem zelf toe te passen op CLAUDE.md. */
  protected copyDiff(diff: string): void {

    this.copied.set(this.clipboard.copy(diff));
  }
}
