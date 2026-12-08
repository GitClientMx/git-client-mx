import { ChangeDetectionStrategy, Component, computed, effect, inject, signal, untracked } from '@angular/core';

import { Remote } from '../../core/wails/backend';
import { listText, plural, timeAgo } from '../../shared/format';
import { readStored, writeStored } from '../../shared/storage';
import { ChangedChecked, InputText } from '../../shared/ui/field-events';
import { Icon } from '../../shared/ui/icon';
import { RemotesModel } from './remotes-model';
import { RemoteFacts, forgeOf, httpsAddress, parseAddress, shortList, sshAddress, trackText, webAddress } from './remote-text';

/** Een hint onder de kaarten: een remote die nooit opgehaald is, of de vraag of dit een fork is. */
type Tip = { kind: 'fetch'; remote: string; text: string } | { kind: 'upstream'; text: string };

const UPSTREAM_TIP_KEY = 'remotes-upstream-tip';

/**
 * De weergave Remotes in de tab Repository (canvas D35): per remote een kaart met zijn forge, adres en wat er hier van afhangt,
 * en rechts de gekozen remote om te wijzigen: naam, adressen, HTTPS of SSH, de branches die hem volgen, en verwijderen.
 */
@Component({
  selector: 'app-remotes-view',
  imports: [ChangedChecked, Icon, InputText],
  templateUrl: './remotes-view.html',
  styleUrls: ['./remote-badge.scss', './remotes-view.scss'],
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RemotesView {

  protected readonly model = inject(RemotesModel);

  protected readonly parse = parseAddress;
  protected readonly forgeOf = forgeOf;
  protected readonly webAddress = webAddress;
  protected readonly trackText = trackText;
  protected readonly timeAgo = timeAgo;
  protected readonly shortList = shortList;
  protected readonly listText = listText;
  protected readonly plural = plural;
  protected readonly protocols = ['https', 'ssh'] as const;

  private readonly chosenName = signal<string | null>(null);
  private readonly tipHidden = signal(readStored(UPSTREAM_TIP_KEY) === 'hidden');

  /** De gekozen remote, of anders de eerste. Een herladen lijst met dezelfde remote telt niet als een andere keuze. */
  protected readonly chosen = computed<Remote | null>(
    () => this.model.remotes().find((remote) => remote.name === this.chosenName()) ?? this.model.remotes().at(0) ?? null,
    { equal: (a, b) => a?.name === b?.name && a?.url === b?.url && a?.pushUrl === b?.pushUrl && a?.default === b?.default },
  );

  protected readonly draftName = signal('');
  protected readonly draftUrl = signal('');
  protected readonly draftPush = signal('');

  protected readonly changed = computed(() => {
    const remote = this.chosen();

    return remote !== null && (this.draftName().trim() !== remote.name || this.draftUrl().trim() !== remote.url || this.draftPush().trim() !== remote.pushUrl);
  });

  protected readonly protocol = computed(() => parseAddress(this.draftUrl()).protocol);
  /** Het adres in het andere protocol; `null` als dat er niet is. */
  protected readonly otherAddress = computed(() => (this.protocol() === 'ssh' ? httpsAddress(this.draftUrl()) : sshAddress(this.draftUrl())));

  protected readonly tip = computed<Tip | null>(() => {
    const remotes = this.model.remotes();

    if (!this.model.branchesLoaded()) {
      return null;
    }

    const unfetched = remotes.find((remote) => this.model.factsOf(remote.name).branches === 0);

    if (unfetched !== undefined) {
      return { kind: 'fetch', remote: unfetched.name, text: `${unfetched.name} has never been fetched: its branches are not here yet.` };
    }

    if (remotes.length === 1 && !this.tipHidden()) {
      return { kind: 'upstream', text: 'Forked this from another project? Add the original as upstream to pull in its changes.' };
    }

    return null;
  });

  constructor() {

    this.model.activate();

    effect(() => {
      const remote = this.chosen();

      untracked(() => {
        this.draftName.set(remote?.name ?? '');
        this.draftUrl.set(remote?.url ?? '');
        this.draftPush.set(remote?.pushUrl ?? '');
      });
    });
  }

  protected choose(remote: Remote): void {

    this.chosenName.set(remote.name);
  }

  /** "main, ontwerp/vak" of "main, x and 3 more". */
  protected trackedNames(facts: RemoteFacts): string {

    return listText(shortList(facts.trackedBy.map((branch) => branch.name)));
  }

  protected isChosen(remote: Remote): boolean {

    return this.chosen()?.name === remote.name;
  }

  /** De chip van een remote voor pushen: een token voor de forge, SSH, of geen token. */
  protected accessOf(remote: Remote): { text: string; tone: 'ok' | 'muted'; title: string } | null {

    const address = parseAddress(remote.url);

    if (address.protocol === 'ssh') {
      return { text: 'SSH', tone: 'muted', title: 'Fetching and pushing use your SSH key' };
    }

    if (address.protocol !== 'https') {
      return null;
    }

    return this.model.hasToken(remote)
      ? { text: '✓ token', tone: 'ok', title: 'The app has a token for this host: it can open pull requests and issues here' }
      : { text: 'no token', tone: 'muted', title: 'The app has no token for this host; pushing asks for a login' };
  }

  protected useProtocol(protocol: 'https' | 'ssh'): void {

    if (protocol === this.protocol()) {
      return;
    }

    const convert = protocol === 'ssh' ? sshAddress : httpsAddress;
    const url = convert(this.draftUrl());

    if (url !== null) {
      this.draftUrl.set(url);
      this.draftPush.update((push) => (push.trim() === '' ? '' : (convert(push) ?? push)));
    }
  }

  protected reset(): void {

    const remote = this.chosen();

    this.draftName.set(remote?.name ?? '');
    this.draftUrl.set(remote?.url ?? '');
    this.draftPush.set(remote?.pushUrl ?? '');
  }

  protected async save(remote: Remote): Promise<void> {

    const name = this.draftName().trim();

    if (await this.model.save(remote, { name, url: this.draftUrl().trim(), pushUrl: this.draftPush().trim() })) {
      this.chosenName.set(name);
    }
  }

  protected async remove(remote: Remote): Promise<void> {

    if (await this.model.remove(remote)) {
      this.chosenName.set(null);
    }
  }

  protected async addUpstream(): Promise<void> {

    const added = await this.model.add('upstream');

    if (added !== null) {
      this.chosenName.set(added);
    }
  }

  protected hideTip(): void {

    this.tipHidden.set(true);
    writeStored(UPSTREAM_TIP_KEY, 'hidden');
  }
}
