import { Clipboard } from '@angular/cdk/clipboard';
import { Dialog } from '@angular/cdk/dialog';
import { Injectable, inject } from '@angular/core';

import { ChangesStore } from '../../core/state/changes-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { toAppError } from '../../core/wails/app-error';
import { Backend, PatchKind, PatchSource } from '../../core/wails/backend';
import { describeError, describeErrorDetailed } from '../../core/wails/error-messages';
import { confirm } from '../../shared/ui/confirm-dialog';
import { askApplyPatch } from './apply-patch-dialog';

/** Een commit als patch, met auteur en bericht, voor `git am`. */
export function commitPatch(hash: string): PatchSource {

  return { kind: PatchKind.PatchCommit, from: hash, to: '' };
}

/** De verschillen tussen twee commits als één diff, voor `git apply`. */
export function diffPatch(from: string, to: string): PatchSource {

  return { kind: PatchKind.PatchDiff, from, to };
}

/** De gestagede wijzigingen als diff. */
export function stagedPatch(): PatchSource {

  return { kind: PatchKind.PatchStaged, from: '', to: '' };
}

/**
 * Een wijziging als tekst of als bestand delen (ROADMAP 49): kopiëren naar het klembord, of opslaan met de
 * opslaan-dialoog van het systeem. Opslaan schrijft de bytes zoals git ze gaf; kopiëren kan een byte veranderen als
 * een bestand geen UTF-8 is, en zegt dat dan. Iets bijzonders (leeg, te groot, een fout) staat in een dialoog; een
 * gelukte kopie is stil, zoals Copy hash.
 */
@Injectable({ providedIn: 'root' })
export class PatchActions {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly clipboard = inject(Clipboard);
  private readonly dialog = inject(Dialog);
  private readonly changes = inject(ChangesStore);

  /** Kopieert de patch van `source` naar het klembord. */
  async copy(source: PatchSource): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    try {
      const patch = await this.backend.getPatch(root, source);

      if (patch.empty) {
        await this.say('Nothing to copy', 'The patch is empty: there are no changes to share.');

        return;
      }

      if (patch.lossy) {
        await this.say(
          'Save it as a file instead',
          'The patch contains text that is not UTF-8 (a file in another encoding). Copying it would change those bytes, and the patch would not apply. Use Save as patch… to keep it exact.',
        );

        return;
      }

      if (!this.clipboard.copy(patch.text)) {
        await this.say('Could not copy', 'The patch could not be put on the clipboard. Use Save as patch… instead.');
      }
    } catch (error) {
      await this.say('Could not make the patch', describeError(toAppError(error)));
    }
  }

  /** Slaat de patch van `source` op in een bestand dat de gebruiker kiest. */
  async save(source: PatchSource): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    try {
      const patch = await this.backend.getPatch(root, source);

      if (patch.empty) {
        await this.say('Nothing to save', 'The patch is empty: there are no changes to share.');

        return;
      }

      const file = await this.backend.chooseSaveFile('Save patch', patch.name);

      if (file !== null) {
        await this.backend.savePatch(root, source, file);
      }
    } catch (error) {
      await this.say('Could not save the patch', describeError(toAppError(error)));
    }
  }

  /**
   * Apply patch…: vraagt welke patch (bestand of tekst) en hoe, past hem toe en ververst Changes. Een patch met
   * conflicten (na een driewegsamenvoeging) zegt waar ze staan; een mislukte toepassing zegt wat git meldde.
   */
  async apply(): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    const choice = await askApplyPatch(this.dialog);

    if (choice === null) {
      return;
    }

    try {
      const result = await this.backend.applyPatch(root, choice.input, choice.options);

      await this.changes.refresh();

      if (result.conflicts.length > 0) {
        await this.say(
          'Applied with conflicts',
          `The patch did not fit everywhere. Resolve the conflicts in Changes:\n\n${result.conflicts.join('\n')}`,
        );
      }
    } catch (error) {
      await this.say('Could not apply the patch', describeErrorDetailed(toAppError(error)));
    }
  }

  private async say(title: string, message: string): Promise<void> {

    await confirm(this.dialog, { title, message, confirm: 'OK' });
  }
}
