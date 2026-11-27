import { Dialog } from '@angular/cdk/dialog';
import { Injectable, inject } from '@angular/core';

import { DiffToolPreference } from '../../core/state/diff-tool-preference';
import { RepositoryStore } from '../../core/state/repository-store';
import { toAppError } from '../../core/wails/app-error';
import { Backend, DiffSide } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { confirm } from '../ui/confirm-dialog';
import { DiffMenuAction } from './diff-panel';

/**
 * Beide kanten van het bestand in een diff, voor de diff-tool: `rev` is een revisie, `:` is de index en leeg is de werkmap.
 * Een kant zonder `path` heeft het bestand niet (nieuw of verwijderd).
 */
export interface DiffToolSides {
  old: DiffSide;
  new: DiffSide;
}

/** Een kant van een diff, voor `DiffToolSides`. */
export function diffSide(rev: string, path: string): DiffSide {

  return { rev, path };
}

/** "Open in diff tool" in het menu van een bestand in de diff. */
@Injectable({ providedIn: 'root' })
export class DiffToolActions {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly preference = inject(DiffToolPreference);
  private readonly dialog = inject(Dialog);

  /** De menu-actie voor een bestand met deze kanten; `null` zonder gekozen bestand. */
  action(sides: DiffToolSides | null): DiffMenuAction[] {

    if (sides === null) {
      return [];
    }

    return [{ label: 'Open in diff tool', icon: 'compare', hint: 'Both sides as read-only copies, in the tool from Settings', run: () => void this.open(sides) }];
  }

  private async open(sides: DiffToolSides): Promise<void> {

    const root = this.repositories.repository()?.root;
    const tool = this.preference.diffCommand();

    if (root === undefined) {
      return;
    }

    if (tool === '') {
      await this.tell('Choose a diff tool under Settings first.');

      return;
    }

    try {
      await this.backend.openDiffTool(root, tool, sides.old, sides.new);
    } catch (error) {
      await this.tell(describeError(toAppError(error)));
    }
  }

  private async tell(message: string): Promise<void> {

    await confirm(this.dialog, { title: 'Diff tool', message, confirm: 'OK' });
  }
}
