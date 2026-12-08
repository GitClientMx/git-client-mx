import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, effect, inject, signal, untracked } from '@angular/core';

import { toAppError } from '../../core/wails/app-error';
import { Backend, MoveInput, MoveResult, PublishHost, PublishOwner } from '../../core/wails/backend';
import { describeErrorDetailed } from '../../core/wails/error-messages';
import { plural } from '../../shared/format';
import { ChangedChecked, ChangedText, InputText } from '../../shared/ui/field-events';
import { Icon } from '../../shared/ui/icon';
import { openDialog } from '../../shared/ui/open-dialog';
import { RemoteItem, forgeOf, freeName, hostLabel, parseAddress } from './remote-text';

/** Een remote die verhuist. */
export interface MoveItem extends RemoteItem {
  /** De map van de repository. */
  folder: string;
  /** De namen van alle remotes van die repository. */
  taken: readonly string[];
}

/** Waarmee Move opent: de remotes, en hoe er één verhuist (in de tab, of via Across). */
export interface MoveContext {
  items: readonly MoveItem[];
  run: (item: MoveItem, input: MoveInput) => Promise<MoveResult>;
}

/** Hoe het een regel verging: bezig, gelukt of gestopt. */
interface Outcome {
  tone: 'busy' | 'ok' | 'bad';
  text: string;
}

/** Het nieuwe adres van een remote op `host` onder `owner`, in hetzelfde protocol; `null` als dat niet te maken is. */
export function moveAddress(url: string, host: string, owner: string): string | null {

  const address = parseAddress(url);
  const name = address.project.split('/').pop() ?? '';
  const target = host.trim().toLowerCase();
  const who = owner.trim().replace(/^\/+|\/+$/g, '');

  if (name === '' || target === '' || who === '' || address.protocol === 'other') {
    return null;
  }

  return address.protocol === 'ssh' ? `git@${target}:${who}/${name}.git` : `https://${target}/${who}/${name}.git`;
}

/**
 * Per regel (op `key`) de naam voor de remote die het oude adres houdt: de host ("github"), met "-old" als de remote zelf zo
 * heet, en met een volgnummer als de repository die naam al heeft of een andere regel hem net kreeg.
 */
export function keepNames(items: readonly MoveItem[]): ReadonlyMap<string, string> {

  const takenIn = new Map<string, Set<string>>();

  return new Map(items.map((item) => {
    const taken = takenIn.get(item.folder) ?? new Set(item.taken);
    const label = hostLabel(item.url) || 'old';
    const name = freeName(label === item.remote ? `${label}-old` : label, taken);

    takenIn.set(item.folder, taken.add(name));

    return [item.key, name];
  }));
}

/** Wat een verhuizing deed, in een paar woorden. */
export function outcomeText(result: MoveResult): string {

  const parts = [
    ...(result.created ? ['created'] : result.existed ? ['was there'] : []),
    ...(result.branches + result.tags > 0 ? [`${plural(result.branches, 'branch', 'branches')}${result.tags > 0 ? `, ${plural(result.tags, 'tag')}` : ''}`] : []),
    ...(result.switched ? ['switched'] : []),
  ];

  return parts.join(' · ');
}

/**
 * Move to another host (canvas D36): het nieuwe adres van elke remote, en drie keuzes: de repository daar aanmaken, alles erheen
 * pushen, en het oude adres als tweede remote houden. Na Move staat per remote wat er gebeurde; er wordt nooit geforceerd.
 */
@Component({
  selector: 'app-move-remote-dialog',
  imports: [ChangedChecked, ChangedText, Icon, InputText],
  templateUrl: './move-remote-dialog.html',
  styleUrl: './remote-dialogs.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class MoveRemoteDialog {

  private readonly backend = inject(Backend);

  protected readonly context = inject<MoveContext>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<boolean>>(DialogRef);

  protected readonly host = signal('');
  protected readonly owner = signal('');
  protected readonly isPrivate = signal(true);
  protected readonly create = signal(true);
  protected readonly push = signal(true);
  protected readonly keep = signal(true);
  protected readonly phase = signal<'form' | 'running' | 'done'>('form');
  protected readonly outcomes = signal<ReadonlyMap<string, Outcome>>(new Map());

  /** De hosts met een token, van Publish to…: alleen daar kan de app aanmaken. */
  protected readonly hosts = signal<PublishHost[]>([]);
  protected readonly owners = signal<PublishOwner[]>([]);

  protected readonly keepNames = keepNames(this.context.items);
  /** De eigenaar van het eerste oude adres, als voorbeeld in het veld. */
  protected readonly oldOwner = ownerOf(this.context.items.at(0)?.url ?? '');

  /** De host waar de app een token voor heeft en een repository kan aanmaken; `null` als het die niet is. */
  protected readonly tokenHost = computed(() => this.hosts().find((host) => host.host === this.host().trim().toLowerCase() && host.supported) ?? null);
  protected readonly canCreate = computed(() => this.tokenHost() !== null);
  protected readonly forge = computed(() => forgeOf(this.host().trim().toLowerCase()));
  /** Waar de remotes nu staan, voor de ondertitel: "From GitHub". */
  protected readonly from = computed(() => [...new Set(this.context.items.map((item) => forgeOf(parseAddress(item.url).host).name))].join(', '));

  protected readonly preview = computed(() =>
    this.context.items.map((item) => ({ ...item, to: moveAddress(item.url, this.host(), this.owner() || ownerOf(item.url)) })),
  );
  protected readonly ready = computed(() => this.preview().every((line) => line.to !== null && line.to !== line.url));
  /** Wat er per remote gebeurt, als chip: create · push · switch. */
  protected readonly steps = computed(() => [...(this.create() && this.canCreate() ? ['create'] : []), ...(this.push() ? ['push'] : []), 'switch'].join(' · '));

  protected readonly title = computed(() => {
    const count = this.context.items.length;
    const where = this.host().trim() === '' ? 'another host' : this.forge().name;

    return count === 1 ? `Move ${this.context.items[0].remote} to ${where}` : `Move ${count} remotes to ${where}`;
  });

  constructor() {

    void this.loadHosts();

    effect(() => {
      const host = this.tokenHost()?.host ?? null;

      untracked(() => {
        void this.loadOwners(host);
      });
    });
  }

  protected outcomeOf(key: string): Outcome | null {

    return this.outcomes().get(key) ?? null;
  }

  protected async move(): Promise<void> {

    if (!this.ready() || this.phase() !== 'form') {
      return;
    }

    this.phase.set('running');

    const base = {
      host: this.host().trim().toLowerCase(),
      private: this.isPrivate(),
      create: this.create() && this.canCreate(),
      push: this.push(),
    };

    await Promise.all(this.context.items.map(async (item) => {
      this.setOutcome(item.key, { tone: 'busy', text: 'Moving…' });

      try {
        const result = await this.context.run(item, { ...base, remote: item.remote, owner: this.owner() || ownerOf(item.url), keep: this.keep() ? (this.keepNames.get(item.key) ?? '') : '' });

        this.setOutcome(item.key, result.problem === '' ? { tone: 'ok', text: outcomeText(result) } : { tone: 'bad', text: result.problem });
      } catch (error) {
        this.setOutcome(item.key, { tone: 'bad', text: describeErrorDetailed(toAppError(error)) });
      }
    }));

    this.phase.set('done');
  }

  /** Hoeveel er gelukt zijn, voor de titel na afloop. */
  protected doneTitle(): string {

    const done = [...this.outcomes().values()].filter((outcome) => outcome.tone === 'ok').length;

    return done === this.context.items.length ? `Moved ${plural(done, 'remote')}` : `Moved ${done} of ${this.context.items.length}`;
  }

  private setOutcome(key: string, outcome: Outcome): void {

    this.outcomes.update((map) => new Map(map).set(key, outcome));
  }

  private async loadHosts(): Promise<void> {

    try {
      const hosts = await this.backend.publishHosts();
      const from = new Set(this.context.items.map((item) => parseAddress(item.url).host));

      this.hosts.set(hosts);

      if (this.host() === '') {
        this.host.set(hosts.find((host) => host.supported && !from.has(host.host))?.host ?? '');
      }
    } catch {
      // Zonder lijst typt de gebruiker de host zelf; aanmaken kan dan niet.
    }
  }

  private async loadOwners(host: string | null): Promise<void> {

    this.owners.set([]);

    if (host === null) {
      return;
    }

    try {
      const owners = await this.backend.publishOwners(host);

      if (this.tokenHost()?.host === host) {
        this.owners.set(owners);
        this.owner.update((owner) => (owners.some((choice) => choice.path === owner) ? owner : (owners.at(0)?.path ?? owner)));
      }
    } catch {
      // Zonder lijst blijft de eigenaar van het oude adres staan.
    }
  }
}

/** De eigenaar in het oude adres: "me" uit https://github.com/me/app.git. */
function ownerOf(url: string): string {

  const project = parseAddress(url).project;

  return project.includes('/') ? project.slice(0, project.lastIndexOf('/')) : '';
}

/** Opent Move; `true` als er iets verhuisd kan zijn (dan is de lijst opnieuw te vragen). */
export async function moveRemotes(dialog: Dialog, context: MoveContext): Promise<boolean> {

  return (await openDialog<boolean, MoveContext>(dialog, MoveRemoteDialog, {
    data: context,
    ariaLabelledBy: 'move-remote-title',
    ariaDescribedBy: 'move-remote-message',
    autoFocus: 'first-tabbable',
  })) === true;
}
