import { Clipboard } from '@angular/cdk/clipboard';
import { Dialog } from '@angular/cdk/dialog';
import { Injectable, inject } from '@angular/core';

import { ChangesStore } from '../../core/state/changes-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { ToastStore } from '../../core/state/toast-store';
import { Backend, PatchKind, PatchSource } from '../../core/wails/backend';
import { folderName } from '../../shared/paths';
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

/** `<map van de repository>-<label>.<ext>`, zonder tekens die niet in een bestandsnaam mogen. */
export function exportName(root: string, label: string, extension: string): string {

  const folder = folderName(root) || 'repository';

  return `${label === '' ? folder : `${folder}-${label}`}.${extension}`.replace(/[\\/:*?"<>|]+/g, '-');
}

/**
 * Een wijziging als tekst of als bestand delen (ROADMAP 49): kopiëren naar het klembord, of opslaan met de
 * opslaan-dialoog van het systeem. Opslaan schrijft de bytes zoals git ze gaf; kopiëren kan een byte veranderen als
 * een bestand geen UTF-8 is, en zegt dat dan. Wat er gebeurde, ook een gelukte kopie, komt als toast (zie CopyText).
 */
@Injectable({ providedIn: 'root' })
export class PatchActions {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly clipboard = inject(Clipboard);
  private readonly dialog = inject(Dialog);
  private readonly changes = inject(ChangesStore);
  private readonly toasts = inject(ToastStore);

  /** Kopieert de patch van `source` naar het klembord. */
  async copy(source: PatchSource): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    try {
      const patch = await this.backend.getPatch(root, source);

      if (patch.empty) {
        this.toasts.error('The patch is empty: there are no changes to share.', { title: 'Nothing to copy' });

        return;
      }

      if (patch.lossy) {
        this.toasts.error(
          'The patch contains text that is not UTF-8 (a file in another encoding). Copying it would change those bytes, and the patch would not apply. Use Save as patch… to keep it exact.',
          { title: 'Save it as a file instead' },
        );

        return;
      }

      if (this.clipboard.copy(patch.text)) {
        this.toasts.success('Copied the patch.');
      } else {
        this.toasts.error('The patch could not be put on the clipboard. Use Save as patch… instead.', { title: 'Could not copy' });
      }
    } catch (error) {
      this.toasts.failure(error, 'Could not make the patch');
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
        this.toasts.error('The patch is empty: there are no changes to share.', { title: 'Nothing to save' });

        return;
      }

      const file = await this.backend.chooseSaveFile('Save patch', patch.name);

      if (file !== null) {
        await this.backend.savePatch(root, source, file);
      }
    } catch (error) {
      this.toasts.failure(error, 'Could not save the patch');
    }
  }

  /** De bestanden van `rev` als archief (git archive); `label` komt in de voorgestelde naam. */
  archive(rev: string, label: string): Promise<void> {

    return this.export('Export as archive', label, 'zip', (root, file) => this.backend.saveArchive(root, rev, file));
  }

  /** Geschiedenis als één bestand (git bundle); een lege `ref` is alle branches en tags. */
  bundle(ref: string, label: string): Promise<void> {

    return this.export('Save as bundle', label, 'bundle', (root, file) => this.backend.saveBundle(root, ref, file));
  }

  private async export(title: string, label: string, extension: string, save: (root: string, file: string) => Promise<void>): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    try {
      const file = await this.backend.chooseSaveFile(title, exportName(root, label, extension));

      if (file !== null) {
        await save(root, file);
        this.toasts.success(`Saved ${file}.`);
      }
    } catch (error) {
      this.toasts.failure(error, 'Could not save the file');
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
        this.toasts.error('The patch did not fit everywhere. Resolve the conflicts in Changes.', {
          title: 'Applied with conflicts',
          detail: result.conflicts.join('\n'),
        });
      }
    } catch (error) {
      this.toasts.failure(error, 'Could not apply the patch');
    }
  }
}
