import { Dialog } from '@angular/cdk/dialog';
import { CdkMenu, CdkMenuItem, CdkMenuItemCheckbox, CdkMenuTrigger } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, computed, inject, signal, viewChild } from '@angular/core';
import { AssistantStore } from '../../core/state/assistant-store';
import { ConflictStore } from '../../core/state/conflict-store';
import { DiffToolPreference } from '../../core/state/diff-tool-preference';
import { ToastStore } from '../../core/state/toast-store';
import { ConflictFile, ConflictIntent, ConflictKind, ConflictResolution, SideIntents } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { splitPath } from '../../shared/paths';
import { confirm } from '../../shared/ui/confirm-dialog';
import { Icon, IconName } from '../../shared/ui/icon';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { MergeEditor } from './merge-editor';
import { AskClaude } from '../assistant/ask-claude';
import { sentGate } from '../assistant/sent-dialog';

/** Een keuze voor het hele bestand: in het menu ⋯, en als kaart bij een bestand zonder regels om samen te voegen. */
interface WholeChoice {
  resolution: ConflictResolution;
  label: string;
  /** Wat de keuze doet, onder het label. */
  hint: string;
  /** De knop op de kaart. */
  action: string;
  /** Van welke kant de keuze komt, voor de kleur op de kaart. */
  side: 'ours' | 'theirs';
  icon: IconName;
}

/** Eén kant boven het resultaat: de naam, wat hij is, en wat hem bracht. */
interface SideSummary {
  label: string;
  role: string;
  entries: readonly ConflictIntent[];
  more: number;
}

/**
 * Rechts bij Wijzigingen, voor een bestand met een conflict (canvas D41): bovenaan het pad, een zin wat er aan de hand is,
 * de teller en Mark resolved, met alles voor het hele bestand in het menu ⋯; daaronder wie wat deed, en de merge-editor met
 * een kaart per conflict. Een bestand zonder regels om samen te voegen (verwijderd, binair, te groot) krijgt keuzekaarten.
 */
@Component({
  selector: 'app-conflict-panel',
  imports: [MergeEditor, AskClaude, ErrorBanner, Icon, CdkMenu, CdkMenuItem, CdkMenuItemCheckbox, CdkMenuTrigger],
  templateUrl: './conflict-panel.html',
  styleUrl: './conflict-panel.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ConflictPanel {

  protected readonly store = inject(ConflictStore);
  protected readonly assistant = inject(AssistantStore);
  private readonly dialog = inject(Dialog);
  private readonly preference = inject(DiffToolPreference);
  private readonly toasts = inject(ToastStore);
  /** Een korte melding bij "Open in merge tool": geen tool gekozen, of de tool veranderde niets. */
  protected readonly mergeNotice = signal<string | null>(null);
  private readonly editor = viewChild(MergeEditor);

  /** Hoeveel conflicten er nog in het resultaat staan; `null` zonder editor. */
  protected readonly remaining = computed(() => this.editor()?.remaining() ?? null);
  /** Hoeveel conflicten een voorstel van Claude hebben dat nog niet is overgenomen. */
  protected readonly suggested = computed(() => this.editor()?.suggested() ?? 0);

  protected readonly errorMessage = errorText(this.store.error);
  protected readonly actionErrorMessage = errorText(this.store.actionError);
  /** De map en de naam van het bestand, apart: de map staat gedempt. */
  protected readonly path = computed(() => {
    const { dir, name } = splitPath(this.store.file()?.path ?? '');

    return { folder: dir === '' ? '' : `${dir}/`, name };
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
  /** De twee kanten boven het resultaat, met wat elke kant wilde als dat bekend is. */
  protected readonly sides = computed<{ ours: SideSummary; theirs: SideSummary } | null>(() => {
    const file = this.store.file();
    const intents = this.store.intents();

    if (file === null) {
      return null;
    }

    return {
      ours: summary(file.oursLabel, 'current', intents?.ours ?? null),
      theirs: summary(file.theirsLabel, 'incoming', intents?.theirs ?? null),
    };
  });

  /** De regel bij een intentie: de vraag, de opdracht of het commitbericht, met de commit erbij. */
  protected intentLabel(entry: ConflictIntent): string {

    switch (entry.source) {
      case 'note':
        return `Request ${entry.commit}`;
      case 'task':
        return 'Agent task';
      default:
        return entry.commit;
    }
  }

  protected intentTitle(side: SideSummary): string {

    const lines = side.entries.map((entry) => `${this.intentLabel(entry)} ${entry.text}${entry.approach ? ` - ${entry.approach}` : ''}`);

    return side.more > 0 ? [...lines, `and ${side.more} more`].join('\n') : lines.join('\n');
  }

  protected async suggest(): Promise<void> {

    const editor = this.editor();

    if (editor === undefined) {
      return;
    }

    const blocks = await this.store.suggest(editor.currentText(), sentGate(this.dialog));

    if (blocks === null) {
      return;
    }

    if (!editor.offerSuggestions(blocks)) {
      // Het voorstel kwam, maar de tekst was intussen veranderd.
      this.toasts.error('The result has changed in the meantime. Ask for a new suggestion.');
    }
  }

  protected acceptAll(): void {

    this.editor()?.acceptAll();
  }

  /** Mark resolved: het resultaat van de editor opslaan; met conflicten erin vraagt de editor het eerst. */
  protected async finish(): Promise<void> {

    await this.editor()?.requestSave();
  }

  protected async startOver(): Promise<void> {

    await this.editor()?.requestRestart();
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

function summary(label: string, role: string, side: SideIntents | null): SideSummary {

  return { label, role, entries: side?.entries ?? [], more: side?.more ?? 0 };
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

  const { oursLabel: ours, theirsLabel: theirs } = file;
  const choices: WholeChoice[] = [];

  if (file.ours.exists) {
    choices.push({
      resolution: ConflictResolution.ResolveOurs,
      label: `Keep the version from ${ours}`,
      hint: file.theirs.exists ? `Drop what ${theirs} changed in this file` : `Keep the file as ${ours} has it`,
      action: 'Keep it',
      side: 'ours',
      icon: 'file',
    });
  }

  if (file.theirs.exists) {
    choices.push({
      resolution: ConflictResolution.ResolveTheirs,
      label: `Keep the version from ${theirs}`,
      hint: file.ours.exists ? `Drop what ${ours} changed in this file` : `Keep the file as ${theirs} has it`,
      action: 'Keep it',
      side: 'theirs',
      icon: 'file',
    });
  }

  if (!file.ours.exists || !file.theirs.exists) {
    choices.push({
      resolution: ConflictResolution.ResolveDelete,
      label: 'Delete the file',
      hint: file.ours.exists ? `As ${theirs} did` : file.theirs.exists ? `As ${ours} did` : 'Neither side kept it',
      action: 'Delete it',
      side: file.ours.exists ? 'theirs' : 'ours',
      icon: 'trash',
    });
  }

  return choices;
}
