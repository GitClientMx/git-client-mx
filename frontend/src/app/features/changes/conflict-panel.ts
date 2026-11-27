import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, effect, inject, signal, viewChild } from '@angular/core';

import { AssistantStore, describeProblem } from '../../core/state/assistant-store';
import { ConflictStore } from '../../core/state/conflict-store';
import { DiffToolPreference } from '../../core/state/diff-tool-preference';
import { ConflictFile, ConflictKind, ConflictResolution } from '../../core/wails/backend';
import { describeError, errorText } from '../../core/wails/error-messages';
import { confirm } from '../../shared/ui/confirm-dialog';
import { MergeEditor } from './merge-editor';
import { AskClaude } from '../assistant/ask-claude';
import { sentGate } from '../assistant/sent-dialog';

/** Een knop om het hele bestand op te lossen. */
interface WholeChoice {
  resolution: ConflictResolution;
  label: string;
  primary: boolean;
}

/**
 * Rechts bij Wijzigingen, voor een bestand met een conflict: de merge-editor voor tekst, en
 * anders een keuze voor het hele bestand (een kant houden of verwijderen).
 */
@Component({
  selector: 'app-conflict-panel',
  imports: [MergeEditor, AskClaude],
  templateUrl: './conflict-panel.html',
  styleUrl: './conflict-panel.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ConflictPanel {

  protected readonly store = inject(ConflictStore);
  protected readonly assistant = inject(AssistantStore);
  private readonly dialog = inject(Dialog);
  private readonly preference = inject(DiffToolPreference);
  /** Een korte melding bij "Open in merge tool": geen tool gekozen, of de tool veranderde niets. */
  protected readonly mergeNotice = signal<string | null>(null);
  private readonly editor = viewChild(MergeEditor);

  /** De uitleg bij het laatste voorstel van Claude, per conflict. */
  protected readonly explanations = signal<string[] | null>(null);
  /** Per conflict: Claude zegt dat de intenties van beide kanten elkaar uitsluiten en koos er een. */
  protected readonly exclusions = signal<boolean[]>([]);
  /** De nummers (vanaf 1) van de conflicten waar de intenties elkaar uitsluiten, voor de waarschuwing. */
  protected readonly excludingBlocks = computed(() => this.exclusions().flatMap((excluding, index) => (excluding ? [index + 1] : [])));
  /** Het voorstel kwam, maar de tekst was intussen veranderd. */
  protected readonly outdated = signal(false);
  protected readonly suggestErrorMessage = computed(() => {
    const error = this.store.suggestError();

    if (error === null) {
      return this.outdated() ? 'The result has changed in the meantime. Ask for a new suggestion.' : null;
    }

    return error.code === 'assistant_problem' ? describeProblem(error.detail.split(':')[0]) : describeError(error);
  });

  protected readonly errorMessage = errorText(this.store.error);
  protected readonly actionErrorMessage = errorText(this.store.actionError);
  /** Wat er aan de hand is, in een zin. */
  protected readonly explanation = computed(() => {
    const file = this.store.file();

    return file === null ? '' : explain(file);
  });
  protected readonly wholeChoices = computed(() => {
    const file = this.store.file();

    return file === null ? [] : wholeChoices(file);
  });

  constructor() {

    // Bij een ander bestand hoort de uitleg niet meer.
    effect(() => {
      this.store.file();
      this.explanations.set(null);
      this.exclusions.set([]);
      this.outdated.set(false);
    });
  }

  protected async suggest(text: string): Promise<void> {

    this.explanations.set(null);

    this.exclusions.set([]);
    this.outdated.set(false);

    const blocks = await this.store.suggest(text, sentGate(this.dialog));

    if (blocks === null) {
      return;
    }

    if (this.editor()?.applySuggestions(blocks.map((block) => block.text)) === true) {
      this.explanations.set(blocks.map((block) => block.explanation));
      this.exclusions.set(blocks.map((block) => block.intentsExclude));
    } else {
      this.outdated.set(true);
    }
  }

  protected dismissSuggestion(): void {

    this.explanations.set(null);

    this.exclusions.set([]);
    this.outdated.set(false);
    this.store.dismissSuggestError();
  }

  protected save(text: string): void {

    void this.store.save(text);
  }

  protected restart(): void {

    void this.store.reload();
  }

  protected async resolve(choice: WholeChoice): Promise<void> {

    const file = this.store.file();

    if (file === null) {
      return;
    }

    const ok = await confirm(this.dialog, {
      title: `${choice.label}?`,
      message: `This resolves the conflict in ${file.path} for the whole file. What is in the working tree now is first copied to the trash.`,
      confirm: choice.label,
      danger: choice.resolution === ConflictResolution.ResolveDelete,
    });

    if (ok) {
      await this.store.resolve(choice.resolution);
    }
  }

  /** Opent het conflict in de merge-tool uit de instellingen; daarna beslist de gebruiker of het resultaat het bestand wordt. */
  protected async openMergeTool(): Promise<void> {

    const command = this.preference.mergeCommand();

    this.mergeNotice.set(null);

    if (command === '') {
      this.mergeNotice.set('Choose a merge tool under Settings first.');

      return;
    }

    this.mergeNotice.set('Waiting for the merge tool to close…');

    const result = await this.store.runMergeTool(command);

    this.mergeNotice.set(null);

    if (result === null) {
      return;
    }

    if (!result.changed) {
      this.mergeNotice.set('The merge tool made no changes, so the file stays as it was.');

      return;
    }

    const ok = await confirm(this.dialog, {
      title: 'Use the result?',
      message: result.markersLeft
        ? 'The result still contains conflict markers. Use it anyway? The file in the working tree is copied to the trash first, and the result is staged.'
        : 'The file in the working tree is replaced by the result of the merge tool, after a copy goes to the trash. The result is staged.',
      confirm: 'Use the result',
      danger: result.markersLeft,
    });

    if (ok) {
      await this.store.save(result.text);
    }
  }

  /** Voor wie het in een eigen editor heeft opgelost. */
  protected async markResolved(): Promise<void> {

    if ((await this.store.markResolved(false)) !== 'markers') {
      return;
    }

    const ok = await confirm(this.dialog, {
      title: 'The file still contains conflict markers',
      message: 'The file in the working tree still contains <<<<<<<, ======= and >>>>>>>. Mark it as resolved anyway?',
      confirm: 'Mark anyway',
      danger: true,
    });

    if (ok) {
      await this.store.markResolved(true);
    }
  }
}

function explain(file: ConflictFile): string {

  const { oursLabel: ours, theirsLabel: theirs } = file;

  switch (file.kind) {
    case ConflictKind.ConflictDeletedByThem:
      return `${theirs} deleted this file, ${ours} modified it.`;
    case ConflictKind.ConflictDeletedByUs:
      return `${ours} deleted this file, ${theirs} modified it.`;
    case ConflictKind.ConflictAddedByUs:
      return `Only ${ours} has this file; on the ${theirs} side it was renamed or deleted.`;
    case ConflictKind.ConflictAddedByThem:
      return `Only ${theirs} has this file; on the ${ours} side it was renamed or deleted.`;
    case ConflictKind.ConflictBothDeleted:
      return 'Both sides deleted or renamed this file.';
    default:
      break;
  }

  if (file.binary) {
    return `${ours} and ${theirs} both modified this binary file. Choose one of the two versions.`;
  }

  if (file.tooLarge) {
    return `This file is too large to merge here. Choose a version, or resolve it in your own editor.`;
  }

  if (!file.editable) {
    return `This file cannot be edited as text here (not UTF-8, or a symbolic link). Choose a version, or resolve it in your own editor.`;
  }

  return file.conflicts === 1
    ? `${ours} and ${theirs} changed the same lines.`
    : `${ours} and ${theirs} changed the same lines in ${file.conflicts} places.`;
}

function wholeChoices(file: ConflictFile): WholeChoice[] {

  const choices: WholeChoice[] = [];

  if (file.ours.exists) {
    choices.push({ resolution: ConflictResolution.ResolveOurs, label: `Keep version from ${file.oursLabel}`, primary: false });
  }

  if (file.theirs.exists) {
    choices.push({ resolution: ConflictResolution.ResolveTheirs, label: `Keep version from ${file.theirsLabel}`, primary: false });
  }

  if (!file.ours.exists || !file.theirs.exists) {
    choices.push({ resolution: ConflictResolution.ResolveDelete, label: 'Delete file', primary: false });
  }

  return choices;
}
