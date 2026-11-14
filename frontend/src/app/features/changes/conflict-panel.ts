import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, effect, inject, signal, viewChild } from '@angular/core';

import { AssistantStore, describeProblem } from '../../core/state/assistant-store';
import { ConflictStore } from '../../core/state/conflict-store';
import { ConflictFile, ConflictKind, ConflictResolution } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { confirm } from '../../shared/ui/confirm-dialog';
import { MergeEditor } from './merge-editor';
import { AskClaude } from '../assistant/ask-claude';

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
  private readonly editor = viewChild(MergeEditor);

  /** De uitleg bij het laatste voorstel van Claude, per conflict. */
  protected readonly explanations = signal<string[] | null>(null);
  /** Het voorstel kwam, maar de tekst was intussen veranderd. */
  protected readonly outdated = signal(false);
  protected readonly suggestErrorMessage = computed(() => {
    const error = this.store.suggestError();

    if (error === null) {
      return this.outdated() ? 'Het resultaat is intussen veranderd. Vraag het voorstel opnieuw.' : null;
    }

    return error.code === 'assistant_problem' ? describeProblem(error.detail.split(':')[0]) : describeError(error);
  });

  protected readonly errorMessage = computed(() => {
    const error = this.store.error();

    return error === null ? null : describeError(error);
  });
  protected readonly actionErrorMessage = computed(() => {
    const error = this.store.actionError();

    return error === null ? null : describeError(error);
  });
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
      this.outdated.set(false);
    });
  }

  protected async suggest(text: string): Promise<void> {

    this.explanations.set(null);
    this.outdated.set(false);

    const blocks = await this.store.suggest(text);

    if (blocks === null) {
      return;
    }

    if (this.editor()?.applySuggestions(blocks.map((block) => block.text)) === true) {
      this.explanations.set(blocks.map((block) => block.explanation));
    } else {
      this.outdated.set(true);
    }
  }

  protected dismissSuggestion(): void {

    this.explanations.set(null);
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
      message: `Dit lost het conflict in ${file.path} op voor het hele bestand. Wat er nu in de werkmap staat, gaat eerst als kopie naar de prullenbak.`,
      confirm: choice.label,
      danger: choice.resolution === ConflictResolution.ResolveDelete,
    });

    if (ok) {
      await this.store.resolve(choice.resolution);
    }
  }

  /** Voor wie het in een eigen editor heeft opgelost. */
  protected async markResolved(): Promise<void> {

    if ((await this.store.markResolved(false)) !== 'markers') {
      return;
    }

    const ok = await confirm(this.dialog, {
      title: 'Er staan nog conflictmarkeringen in',
      message: 'Het bestand in de werkmap bevat nog <<<<<<<, ======= en >>>>>>>. Toch als opgelost markeren?',
      confirm: 'Toch markeren',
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
      return `${theirs} heeft dit bestand verwijderd, ${ours} heeft het aangepast.`;
    case ConflictKind.ConflictDeletedByUs:
      return `${ours} heeft dit bestand verwijderd, ${theirs} heeft het aangepast.`;
    case ConflictKind.ConflictAddedByUs:
      return `Alleen ${ours} heeft dit bestand; aan de kant van ${theirs} is het hernoemd of verwijderd.`;
    case ConflictKind.ConflictAddedByThem:
      return `Alleen ${theirs} heeft dit bestand; aan de kant van ${ours} is het hernoemd of verwijderd.`;
    case ConflictKind.ConflictBothDeleted:
      return 'Beide kanten hebben dit bestand verwijderd of hernoemd.';
    default:
      break;
  }

  if (file.binary) {
    return `${ours} en ${theirs} hebben dit binaire bestand allebei aangepast. Kies een van de twee versies.`;
  }

  if (file.tooLarge) {
    return `Dit bestand is te groot om hier samen te voegen. Kies een versie, of los het op in je eigen editor.`;
  }

  if (!file.editable) {
    return `Dit bestand is hier niet als tekst te bewerken (geen UTF-8, of een symbolische link). Kies een versie, of los het op in je eigen editor.`;
  }

  return file.conflicts === 1
    ? `${ours} en ${theirs} hebben dezelfde regels aangepast.`
    : `${ours} en ${theirs} hebben op ${file.conflicts} plekken dezelfde regels aangepast.`;
}

function wholeChoices(file: ConflictFile): WholeChoice[] {

  const choices: WholeChoice[] = [];

  if (file.ours.exists) {
    choices.push({ resolution: ConflictResolution.ResolveOurs, label: `Versie van ${file.oursLabel} houden`, primary: false });
  }

  if (file.theirs.exists) {
    choices.push({ resolution: ConflictResolution.ResolveTheirs, label: `Versie van ${file.theirsLabel} houden`, primary: false });
  }

  if (!file.ours.exists || !file.theirs.exists) {
    choices.push({ resolution: ConflictResolution.ResolveDelete, label: 'Bestand verwijderen', primary: false });
  }

  return choices;
}
