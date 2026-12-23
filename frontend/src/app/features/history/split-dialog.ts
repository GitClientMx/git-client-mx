import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, LineKind, SplitPlan, SplitRequest, SplitSuggestion } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { DiffExcerpt, ExcerptRow } from '../../shared/diff/diff-excerpt';
import { plural } from '../../shared/format';
import { openDialog } from '../../shared/ui/open-dialog';
import { previewedRun } from '../assistant/previewed-run';

import {
  Assignment,
  UnitFile,
  MAX_SPLIT_COMMITS,
  fromProposal,
  initialAssignment,
  perFile,
  removeCommit,
  splitProblems,
  toSplitRequest,
  unitFiles,
} from './split-units';
import { ChangedChecked, ChangedText, InputText } from '../../shared/ui/field-events';
import { Icon } from '../../shared/ui/icon';
import { ShortHashPipe } from '../../shared/ui/short-hash-pipe';
import { AssistantStore } from '../../core/state/assistant-store';


/** De kleuren van de nieuwe commits: die van de graph, in een volgorde die naast elkaar goed te onderscheiden is. */
const COLOURS = [
  'var(--graph-0, #2f6fde)',
  'var(--graph-4, #8250df)',
  'var(--graph-2, #1a7f37)',
  'var(--graph-7, #bc4c00)',
  'var(--graph-6, #0e7c86)',
  'var(--graph-1, #bf3989)',
  'var(--graph-5, #9a6700)',
  'var(--graph-3, #57606a)',
];

/** De regels van een voorproefje als stuk diff: het teken vooraan zegt de soort, de rest is de regel. */
function previewLines(preview: string): ExcerptRow[] {

  return preview
    .split('\n')
    .filter((line, index, lines) => line !== '' || index < lines.length - 1)
    .map((text) => ({
      type: 'line',
      kind: text.startsWith('+') ? LineKind.LineAdded : text.startsWith('-') ? LineKind.LineDeleted : LineKind.LineContext,
      oldNumber: 0,
      newNumber: 0,
      content: text.slice(1),
    }));
}

/**
 * Verdeelt de commits van een commit tot HEAD opnieuw over nieuwe commits (ROADMAP 40): per hunk, of
 * per bestand voor wat niet te delen is (nieuw, verwijderd, hernoemd, binair). Alles begint in de
 * eerste commit; de gebruiker wijst hunks aan andere commits toe en geeft elke commit een bericht.
 *
 * In twee kolommen (canvas D42): links de nieuwe commits, elk met een eigen kleur en nummer; rechts de
 * wijzigingen, elk in de kleur van zijn commit. Je kiest links een commit en klikt rechts wijzigingen
 * erheen, of gebruikt de nummers op een wijziging (ook met de toetsen 1 tot 9).
 *
 * De app bouwt de commits zonder de werkmap aan te raken en controleert dat de boom van de laatste
 * gelijk is aan die van de oude kop. Staan er gepushte commits tussen, dan moet de gebruiker
 * bevestigen dat hij daarna geforceerd pusht.
 *
 * Staat geen van de commits op een remote, dan kan Claude een verdeling voorstellen (ROADMAP 105). Dat vult
 * alleen deze dialoog; splitsen doet de gebruiker zelf, en Undo suggestion zet de eigen verdeling terug.
 */
@Component({
  selector: 'app-split-dialog',
  imports: [InputText, ChangedText, ChangedChecked, DiffExcerpt, Icon, ShortHashPipe],
  templateUrl: './split-dialog.html',
  styleUrl: './split-dialog.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SplitDialog {

  protected readonly plan = inject<SplitPlan>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<SplitRequest | null>>(DialogRef);

  protected readonly files = unitFiles(this.plan);
  protected readonly max = MAX_SPLIT_COMMITS;
  protected readonly plural = plural;

  protected readonly messages = signal<string[]>(['', '']);
  protected readonly assignment = signal<Assignment>(initialAssignment(this.files));
  protected readonly allowPushed = signal(false);
  /** De commit waar een klik op een wijziging hem heen zet. */
  protected readonly active = signal(0);
  /** Alle wijzigingen, of alleen die van één commit. */
  protected readonly view = signal<'all' | number>('all');
  /** De wijzigingen per bestand die in beeld zijn: alle, of die van de commit in het filter. Elk keuzemenu tekent de dialoog opnieuw. */
  protected readonly visible = computed(() => {
    const view = this.view();
    const assignment = this.assignment();

    return new Map(this.files.map((file) => [file.path, view === 'all' ? file.units : file.units.filter((unit) => assignment[unit.key] === view)]));
  });
  /** De regels van elk voorproefje, elk met zijn soort voor de kleur; het plan verandert niet, dus eenmaal geknipt. */
  protected readonly previews = new Map(this.files.flatMap((file) => file.units).map((unit) => [unit.key, previewLines(unit.preview)]));
  /** De bestanden die dichtgeklapt zijn, op pad. */
  protected readonly collapsed = signal<ReadonlySet<string>>(new Set());
  /** De verdeling van vóór het voorstel van Claude, voor Undo suggestion; `null` zonder voorstel. */
  private readonly beforeSuggestion = signal<{ messages: string[]; assignment: Assignment } | null>(null);
  protected readonly suggested = computed(() => this.beforeSuggestion() !== null);
  protected readonly unitCount = this.files.reduce((sum, file) => sum + file.units.length, 0);
  protected readonly pushedCount = this.plan.commits.filter((commit) => commit.pushed).length;
  /** Per nieuwe commit: hoeveel wijzigingen en bestanden hij krijgt. */
  protected readonly stats = computed(() => {
    const assignment = this.assignment();

    return this.messages().map((_message, index) => {
      const files = this.files.filter((file) => file.units.some((unit) => assignment[unit.key] === index)).length;
      const changes = Object.values(assignment).filter((value) => value === index).length;

      return { changes, files, share: this.unitCount === 0 ? 0 : Math.round((100 * changes) / this.unitCount) };
    });
  });
  /** Of een van de commits die vervangen worden al op een remote staat. */
  protected readonly rewritesPushed = this.plan.commits.some((commit) => commit.pushed);

  protected readonly problems = computed(() => splitProblems(this.messages(), this.assignment()));
  /** De problemen pas tonen als de gebruiker iets deed: bij het openen mist alles nog. */
  private readonly touched = signal(false);
  protected readonly visibleProblems = computed(() => (this.touched() ? this.problems() : []));
  protected readonly canSplit = computed(() => this.problems().length === 0 && (!this.rewritesPushed || this.allowPushed()));

  /** Wie het zware werk doet, voor de naam op knoppen en in uitleg. */
  protected readonly ai = inject(AssistantStore);
  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly dialog = inject(Dialog);

  private readonly sending = previewedRun();
  protected readonly suggesting = this.sending.running;
  protected readonly error = signal<AppError | null>(null);
  protected readonly describe = describeError;

  /** Na sluiten of Stop gaat er niets meer naar Claude, ook niet als de preview nog onderweg was. */

  /**
   * Vraagt Claude om een verdeling en zet die in de dialoog. Vraagt de repository om bevestiging, of is `show` gezet, dan
   * komt eerst het venster met de exacte tekst; sluiten daarvan is niet versturen.
   */
  protected async suggest(show: boolean): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined || this.suggesting()) {
      return;
    }

    this.error.set(null);

    try {
      const suggestion = await this.sending.run({
        root,
        show,
        preview: () => this.backend.previewSplit(root, this.plan.commits[0].hash, this.plan.head),
        send: (id, excluded) => this.backend.sendSplit(root, id, excluded),
      });

      if (suggestion !== null) {
        this.apply(suggestion);
      }
    } catch (error) {
      this.error.set(toAppError(error));
    }
  }

  protected stop(): void {

    this.sending.stop();
  }

  private apply(suggestion: SplitSuggestion): void {

    const proposal = fromProposal(suggestion.commits);

    if (this.beforeSuggestion() === null) {
      this.beforeSuggestion.set({ messages: this.messages(), assignment: this.assignment() });
    }

    this.active.set(0);
    this.view.set('all');
    this.touched.set(true);
    this.messages.set(proposal.messages);
    this.assignment.set(proposal.assignment);
  }

  /** Zet je eigen verdeling van vóór het voorstel terug. */
  protected undoSuggestion(): void {

    const before = this.beforeSuggestion();

    if (before !== null) {
      this.messages.set(before.messages);
      this.assignment.set(before.assignment);
      this.beforeSuggestion.set(null);
      this.active.set(0);
      this.view.set('all');
    }
  }

  /** De kleur van een nieuwe commit; na acht begint het rijtje opnieuw. */
  protected colour(index: number): string {

    return COLOURS[index % COLOURS.length];
  }

  /** De commit waar het bericht leeg is, zodra de gebruiker iets deed. */
  protected missingMessage(index: number): boolean {

    return this.touched() && this.messages()[index].trim() === '';
  }

  protected empty(index: number): boolean {

    return this.touched() && this.stats()[index]?.changes === 0;
  }

  protected choose(index: number): void {

    this.active.set(index);
  }

  protected toggle(path: string): void {

    this.collapsed.update((current) => {
      const next = new Set(current);

      if (next.has(path)) {
        next.delete(path);
      } else {
        next.add(path);
      }

      return next;
    });
  }

  /** Alles dicht, of alles open als alles al dicht is. */
  protected toggleAll(): void {

    this.collapsed.set(this.collapsed().size === this.files.length ? new Set() : new Set(this.files.map((file) => file.path)));
  }

  /** Zet een wijziging in commit `index`. */
  protected assignTo(key: string, index: number): void {

    if (index < 0 || index >= this.messages().length) {
      return;
    }

    this.touched.set(true);
    this.assignment.update((assignment) => ({ ...assignment, [key]: index }));
  }

  /** Alle wijzigingen van een bestand naar de gekozen commit. */
  protected allTo(file: UnitFile): void {

    this.touched.set(true);
    this.assignment.update((assignment) => ({ ...assignment, ...Object.fromEntries(file.units.map((unit) => [unit.key, this.active()])) }));
  }

  /** Op een wijziging: 1 tot 9 zet hem in die commit, Enter of spatie in de gekozen commit. */
  protected onUnitKey(key: string, event: KeyboardEvent): void {

    if (/^[1-9]$/.test(event.key)) {
      event.preventDefault();
      this.assignTo(key, Number(event.key) - 1);
    } else if (event.key === 'Enter' || event.key === ' ') {
      event.preventDefault();
      this.assignTo(key, this.active());
    }
  }

  protected setView(value: 'all' | number): void {

    this.view.set(value);
  }

  protected setMessage(index: number, value: string): void {

    this.touched.set(true);
    this.messages.update((messages) => messages.map((message, i) => (i === index ? value : message)));
  }

  /** De keuzelijst bij veel commits. */
  protected assign(key: string, value: string): void {

    this.assignTo(key, Number(value));
  }

  protected add(): void {

    this.messages.update((messages) => [...messages, '']);
    this.active.set(this.messages().length - 1);
  }

  protected remove(index: number): void {

    this.touched.set(true);
    this.messages.update((messages) => messages.filter((_message, i) => i !== index));
    this.assignment.update((assignment) => removeCommit(assignment, index));
    this.active.update((active) => Math.min(active > index ? active - 1 : active, this.messages().length - 1));
    this.view.set('all');
  }

  /** Elk bestand zijn eigen commit, met de bestandsnaam als begin van het bericht. */
  protected splitPerFile(): void {

    this.touched.set(true);
    const count = Math.min(this.files.length, MAX_SPLIT_COMMITS);

    this.messages.update((messages) => Array.from({ length: Math.max(count, 2) }, (_unused, i) => messages[i] ?? ''));
    this.assignment.set(perFile(this.files));
  }

  protected split(): void {

    this.ref.close(toSplitRequest(this.plan, this.files, this.messages(), this.assignment(), this.allowPushed()));
  }
}

/**
 * Vraagt hoe de commits van het plan verdeeld worden.
 *
 * @returns het verzoek, of `null` bij annuleren.
 */
export async function askSplit(dialog: Dialog, plan: SplitPlan): Promise<SplitRequest | null> {

  return (await openDialog<SplitRequest | null, SplitPlan>(dialog, SplitDialog, {
    data: plan,
    role: 'dialog',
    ariaLabelledBy: 'split-title',
    ariaDescribedBy: 'split-message',
  })) ?? null;
}
