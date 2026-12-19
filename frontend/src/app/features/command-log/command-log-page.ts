import { DatePipe, NgTemplateOutlet, formatDate } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { Poller } from '../../core/state/poller';
import { CommandLogStore, CommandShow } from '../../core/state/command-log-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { CommandEntry } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { plural } from '../../shared/format';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { Icon } from '../../shared/ui/icon';
import { CopyText } from '../../shared/ui/copy-text';
import { CommandMoment, commandTitle, duration, groupMoments, isModel, kindText, subcommand, toneOf } from './command-moments';
import { isCloudProvider, providerName } from '../../shared/ai-providers';
import { InputText } from '../../shared/ui/field-events';
import { toggled } from '../../shared/toggled';

/** Hoe vaak het log ververst terwijl de weergave open is. */
const REFRESH_MS = 2000;

/** Het gekozen commando, met het moment waar het bij hoort. */
interface Selection {
  entry: CommandEntry;
  moment: CommandMoment;
}

/**
 * De weergave Command log (canvas D13): elke aanroep van git en van een model door de app, in
 * momenten, de nieuwste bovenaan. Wat iets veranderde staat voluit, reads zijn ingeklapt. Rechts het
 * gekozen commando als klein dossier: het commando, waar het draaide, en bij een fout wat git zei.
 */
@Component({
  selector: 'app-command-log-page',
  imports: [DatePipe, ErrorBanner, Icon, NgTemplateOutlet, InputText],
  templateUrl: './command-log-page.html',
  styleUrl: './command-log-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CommandLogPage {

  protected readonly store = inject(CommandLogStore);
  private readonly repositories = inject(RepositoryStore);
  private readonly copier = inject(CopyText);

  protected readonly errorMessage = errorText(this.store.error);
  protected readonly toneOf = toneOf;
  protected readonly duration = duration;

  protected readonly shows: readonly { value: CommandShow; label: string }[] = [
    { value: 'all', label: 'Everything' },
    { value: 'changes', label: 'Changes' },
    { value: 'failed', label: 'Failed' },
  ];

  protected readonly repositoryName = computed(() => this.repositories.repository()?.name ?? '');
  protected readonly moments = computed(() => groupMoments(this.store.entries()));

  /** De momenten waarvan de reads open staan, op ID. */
  protected readonly expanded = signal<ReadonlySet<number>>(new Set());
  /** Het gekozen commando, op ID; null kiest het eerste dat opvalt. */
  private readonly selectedId = signal<number | null>(null);

  protected readonly selection = computed<Selection | null>(() => {
    const moments = this.moments();
    const id = this.selectedId();

    for (const moment of moments) {
      const entry = [...moment.shown, ...moment.reads].find((item) => item.id === id);

      if (entry !== undefined) {
        return { entry, moment };
      }
    }

    const first = moments[0];

    return first === undefined ? null : { entry: first.shown[0] ?? first.reads[0], moment: first };
  });

  /** De kop in één zin: hoeveel, waar, sinds wanneer, en wat er misging. */
  protected readonly sentence = computed(() => {
    const scoped = this.store.scoped();

    if (scoped.length === 0) {
      return 'Nothing ran yet';
    }

    const folders = new Set(scoped.filter((entry) => entry.dir !== '').map((entry) => entry.dir.toLowerCase()));
    const where =
      this.store.onlyThisRepository() && this.store.hasRepository() ? 'in this repository' : `in ${plural(Math.max(folders.size, 1), 'repository', 'repositories')}`;
    const since = formatDate(scoped[scoped.length - 1].start, 'HH:mm', 'en-US');
    const claude = scoped.filter((entry) => entry.kind === 'claude').length;

    return [
      `${count(scoped.length, 'command')} ${where} since ${since}`,
      this.store.failedCount() > 0 ? `${this.store.failedCount()} failed` : '',
      claude > 0 ? plural(claude, 'call to Claude', 'calls to Claude') : '',
    ]
      .filter((part) => part !== '')
      .join(' · ');
  });

  protected readonly countText = computed(() => `${this.store.entries().length.toLocaleString('en-US')} of ${this.store.total().toLocaleString('en-US')}`);

  constructor() {

    void this.store.load();
    new Poller().every(REFRESH_MS, () => this.store.load());
  }

  protected onQuery(value: string): void {

    this.store.query.set(value);
  }

  protected select(entry: CommandEntry): void {

    this.selectedId.set(entry.id);
  }

  protected isExpanded(moment: CommandMoment): boolean {

    return this.expanded().has(moment.id);
  }

  protected toggleReads(moment: CommandMoment): void {

    this.expanded.update((current) => toggled(current, moment.id));
  }

  protected copy(text: string, what: string): void {

    this.copier.copy(text, what);
  }

  /** De regel in de lijst zonder "git" ervoor: dat woord staat er grijs voor. */
  protected rest(entry: CommandEntry): string {

    return isModel(entry) ? entry.command.replace(/^(claude|local)\s+/, '') : entry.command.replace(/^git\s+/, '');
  }

  protected tool(entry: CommandEntry): string {

    return isModel(entry) ? (entry.kind ?? '') : 'git';
  }

  protected meta(entry: CommandEntry): string {

    return entry.exitCode !== 0 ? `${duration(entry)} · exit ${entry.exitCode}` : duration(entry);
  }

  protected title(entry: CommandEntry): string {

    return commandTitle(entry);
  }

  protected kind(entry: CommandEntry): string {

    return kindText(entry);
  }

  /** De regel onder de titel rechts: wat het was, wanneer, hoe lang, en de exitcode. */
  protected subline(entry: CommandEntry): string {

    const at = formatDate(entry.start, 'HH:mm:ss', 'en-US');

    if (entry.exitCode !== 0) {
      return `Exit ${entry.exitCode} after ${duration(entry)} · ${at}`;
    }

    const what = isModel(entry) ? 'Answered' : entry.readOnly ? 'Only read' : 'Changed something';

    return `${what} · ${at} · ${duration(entry)}${isModel(entry) ? '' : ' · exit 0'}`;
  }

  /** Bij welk moment het hoort, in woorden: "Commit at 21:58:16, with 1 more change and 14 reads". */
  protected partOf(selection: Selection): string {

    const { entry, moment } = selection;
    const others = moment.shown.filter((item) => item.id !== entry.id).length;
    const reads = moment.reads.filter((item) => item.id !== entry.id).length;
    const extra = [others > 0 ? `${others} more` : '', reads > 0 ? plural(reads, 'read') : ''].filter((part) => part !== '');

    return `${moment.title} at ${formatDate(moment.start, 'HH:mm:ss', 'en-US')}${extra.length > 0 ? `, with ${extra.join(' and ')}` : ''}`;
  }

  /** Wat er verder in hetzelfde moment draaide: "notes, then 14 reads". */
  protected sameMoment(selection: Selection): string {

    const { entry, moment } = selection;
    const others = [...moment.shown]
      .reverse()
      .filter((item) => item.id !== entry.id)
      .map((item) => (isModel(item) ? commandTitle(item) : subcommand(item.command)));
    const reads = moment.reads.filter((item) => item.id !== entry.id).length;

    return [others.join(', '), reads > 0 ? plural(reads, 'read') : ''].filter((part) => part !== '').join(', then ');
  }

  protected outputTitle(entry: CommandEntry): string {

    return isModel(entry) ? 'What went wrong' : 'What git said';
  }

  protected sentTitle(entry: CommandEntry): string {

    if (entry.kind === 'local') {
      return 'Sent to the local model';
    }

    return isCloudProvider(entry.kind) ? `Sent to ${providerName(entry.kind)}` : 'Sent to Anthropic';
  }

  protected showEverything(): void {

    this.store.show.set('all');
    this.store.query.set('');
  }
}

function count(n: number, word: string): string {

  return `${n.toLocaleString('en-US')} ${n === 1 ? word : `${word}s`}`;
}
