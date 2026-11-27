import { Injectable, computed, effect, signal } from '@angular/core';

const KEY = 'diff-tool';

/** Een voorinstelling: de commandoregels van een bekende tool, met de plaatshouders {base}, {local}, {remote} en {merged}. */
export interface DiffToolPreset {
  id: string;
  name: string;
  /** Voor "Open in diff tool": {local} is de oude kant, {remote} de nieuwe. */
  diff: string;
  /** Voor "Open in merge tool": {merged} is het bestand voor het resultaat. */
  merge: string;
}

/** De bekende tools. Het programma moet op het PATH staan, of je zet er in de eigen variant het hele pad voor. */
export const DIFF_TOOL_PRESETS: readonly DiffToolPreset[] = [
  { id: 'beyond-compare', name: 'Beyond Compare', diff: 'bcomp {local} {remote}', merge: 'bcomp {local} {remote} {base} {merged}' },
  { id: 'kdiff3', name: 'KDiff3', diff: 'kdiff3 {local} {remote}', merge: 'kdiff3 {base} {local} {remote} -o {merged}' },
  { id: 'meld', name: 'Meld', diff: 'meld {local} {remote}', merge: 'meld --auto-merge {local} {base} {remote} --output {merged}' },
  { id: 'winmerge', name: 'WinMerge', diff: 'WinMergeU /u {local} {remote}', merge: 'WinMergeU /u /e {local} {base} {remote} /o {merged}' },
  { id: 'vscode', name: 'VS Code', diff: 'code --wait --diff {local} {remote}', merge: 'code --wait --merge {remote} {local} {base} {merged}' },
];

/** De keuze voor een eigen programma, naast de voorinstellingen. */
export const CUSTOM_DIFF_TOOL = 'custom';

/** Wat er onthouden wordt. */
interface Stored {
  tool: string;
  diff: string;
  merge: string;
}

/**
 * De diff- en merge-tool die de gebruiker koos, onthouden per gebruiker op deze machine. Leeg is: geen tool. Het programma
 * komt altijd uit deze instelling en nooit uit de config van de repository.
 */
@Injectable({ providedIn: 'root' })
export class DiffToolPreference {

  /** Het id van een voorinstelling, `custom` of leeg. */
  readonly tool = signal(read().tool);
  /** De commandoregels voor `custom`. */
  readonly customDiff = signal(read().diff);
  readonly customMerge = signal(read().merge);

  /** De commandoregel voor een diff, of leeg als er geen tool is gekozen. */
  readonly diffCommand = computed(() => this.pick((preset) => preset.diff, this.customDiff()));
  /** De commandoregel voor een merge, of leeg als er geen tool is gekozen. */
  readonly mergeCommand = computed(() => this.pick((preset) => preset.merge, this.customMerge()));

  constructor() {

    effect(() => write({ tool: this.tool(), diff: this.customDiff(), merge: this.customMerge() }));
  }

  private pick(from: (preset: DiffToolPreset) => string, custom: string): string {

    const tool = this.tool();

    if (tool === CUSTOM_DIFF_TOOL) {
      return custom.trim();
    }

    const preset = DIFF_TOOL_PRESETS.find((candidate) => candidate.id === tool);

    return preset === undefined ? '' : from(preset);
  }
}

function read(): Stored {

  try {
    const stored = JSON.parse(localStorage.getItem(KEY) ?? '{}') as Partial<Stored>;

    return { tool: stored.tool ?? '', diff: stored.diff ?? '', merge: stored.merge ?? '' };
  } catch {
    return { tool: '', diff: '', merge: '' };
  }
}

function write(value: Stored): void {

  try {
    localStorage.setItem(KEY, JSON.stringify(value));
  } catch {
    // Zonder opslag geldt de keuze alleen deze sessie.
  }
}
