import { Dialog } from '@angular/cdk/dialog';
import { Injectable, inject } from '@angular/core';

import { BranchStore } from '../../core/state/branch-store';
import { ToastStore } from '../../core/state/toast-store';
import { TagInfo } from '../../core/wails/backend';
import { shortHash } from '../../shared/format';
import { confirm } from '../../shared/ui/confirm-dialog';
import { prompt } from '../../shared/ui/prompt-dialog';
import { askCreateTag } from '../history/create-tag-dialog';
import { showTagDetails } from './tag-details-dialog';

/**
 * Wat je met een tag doet, met de vraag of bevestiging die erbij hoort: maken, de details bekijken, ondertekenen, pushen en
 * verwijderen (hier of op een remote). Voor Branches en het menu van een commit in Historie.
 */
@Injectable({ providedIn: 'root' })
export class TagActions {

  private readonly store = inject(BranchStore);
  private readonly dialog = inject(Dialog);
  private readonly toasts = inject(ToastStore);

  /** Een tag op een commit, na de dialoog met naam, bericht en ondertekenen. */
  async create(hash: string): Promise<void> {

    if (hash === '') {
      return;
    }

    const answer = await askCreateTag(this.dialog, { commit: shortHash(hash) });

    if (answer !== null) {
      await this.store.createTag({ name: answer.name, hash, message: answer.message, sign: answer.sign });
    }
  }

  /** De details van een tag: bericht, tagger en handtekening. */
  async details(tag: TagInfo): Promise<void> {

    await showTagDetails(this.dialog, tag.name);
  }

  /**
   * Ondertekent een tag die dat nog niet is. Een tag is niet te veranderen: de naam gaat naar een nieuw tag-object op
   * dezelfde commit, met een bericht. Een geannoteerde tag houdt zijn bericht als voorstel; een lichte tag krijgt zijn naam.
   */
  async sign(tag: TagInfo): Promise<void> {

    const result = await prompt(this.dialog, {
      title: `Sign tag ${tag.name}`,
      label: 'Message',
      value: tag.annotated ? tag.subject : tag.name,
      confirm: 'Sign',
      hint: 'The tag is replaced by a signed one on the same commit, with your signing key from Settings. '
        + 'A copy that is already on a remote stays as it was: delete it there and push this one. Undo puts the old tag back.',
    });

    if (result !== null) {
      await this.store.signTag(tag.name, result.value);
    }
  }

  push(tag: TagInfo, remote: string): void {

    void this.store.pushTag(remote, tag.name);
  }

  async delete(tag: TagInfo): Promise<void> {

    const ok = await confirm(this.dialog, {
      title: `Delete tag ${tag.name} here?`,
      message: 'A copy on a remote stays, and the next fetch can bring it back: delete it there first if it should be gone. Undo puts the tag back.',
      confirm: 'Delete',
      danger: true,
    });

    if (ok) {
      await this.store.deleteTag(tag.name);
    }
  }

  /** Kijkt eerst waar de tag op de remote staat, en vraagt dan om bevestiging met wat daar echt staat. */
  async deleteOnRemote(tag: TagInfo, remote: string): Promise<void> {

    const there = await this.store.remoteTag(remote, tag.name);

    if (there === null) {
      return;
    }

    if (there.object === '') {
      this.toasts.error(`${remote} has no tag ${tag.name}.`);

      return;
    }

    const ok = await confirm(this.dialog, {
      title: `Delete tag ${tag.name} on ${remote}?`,
      message:
        (there.same ? '' : `The tag on ${remote} differs from yours: it points to ${shortHash(there.commit)}. You can't get it back from here.\n`)
        + 'Others who already fetched it keep their copy.',
      confirm: 'Delete on remote',
      danger: true,
    });

    if (ok) {
      await this.store.deleteRemoteTag(remote, tag.name, there.object);
    }
  }
}
