import { Injectable, inject } from '@angular/core';

import { Shortcuts } from './shortcuts';

/** Wat voor commando het is: de kleur van zijn tegeltje in de palette (canvas D21). */
export type CommandKind = 'view' | 'sync' | 'agent' | 'repository' | 'branch' | 'plain';

/** Een commando in de command palette, eventueel met een sneltoets. */
export interface Command {
  id: string;
  label: string;
  /** Waar het bij hoort, zoals "Sync"; ook om op te zoeken. */
  group: string;
  /** De sneltoets zoals de gebruiker hem ziet, zoals "Ctrl+Shift+F". */
  shortcut?: string;
  disabled?: boolean;
  /** Eén zin: wat het doet, of hoe het ervoor staat ("Sends 2 commits from main to origin/main"). */
  detail?: string;
  /** Waarom het nu niet kan, als `disabled`; de palette zegt dat in plaats van de regel alleen grijs te maken. */
  reason?: string;
  kind?: CommandKind;
  run: () => unknown;
}

/** Waar een commando in de palette staat als je typt: bij de commando's, de branches of de repositories. */
export type CommandSection = 'commands' | 'branches' | 'repositories';

/**
 *
 */
export function sectionOf(command: Command): CommandSection {

  if (command.id.startsWith('branch.switch.')) {
    return 'branches';
  }

  return command.id.startsWith('repository.recent.') || command.id.startsWith('repository.tab.') ? 'repositories' : 'commands';
}

/** De weergaven die de palette leeg als een rij knoppen toont (Go to). */
export const VIEW_IDS = ['view.dossiers', 'view.changes', 'view.history', 'view.branches', 'view.stashes', 'view.worktrees', 'view.lostFound', 'view.search'];

/** Wat een weergave laat zien: de regel onder zijn naam in de palette. */
const VIEW_DETAILS: Record<string, string> = {
  'view.dossiers': 'What asks for you, and what the agents are doing',
  'view.changes': 'Every changed file, staged line by line',
  'view.history': 'Commits, and who changed what',
  'view.branches': 'Local and remote branches, and tags',
  'view.stashes': 'Work you put aside',
  'view.worktrees': 'Every agent and worktree, with the merge queue',
  'view.lostFound': 'The whole reflog, and rewinding a worktree',
  'view.search': 'Text in all files',
};

const KIND_OF_GROUP: Record<string, CommandKind> = {
  View: 'view',
  Sync: 'sync',
  Worktrees: 'agent',
  'AI assistance': 'agent',
  Repository: 'repository',
  Recent: 'repository',
  Branches: 'branch',
};

/** Maakt een commando met zijn sneltoets, kleur en uitleg; voor elke lijst van de palette dezelfde. */
@Injectable({ providedIn: 'root' })
export class CommandFactory {

  private readonly shortcuts = inject(Shortcuts);

  command(id: string, label: string, group: string, run: () => unknown): Command {

    return { id, label, group, shortcut: this.shortcuts.of(id)?.label, kind: KIND_OF_GROUP[group] ?? 'plain', detail: VIEW_DETAILS[id], run };
  }
}
