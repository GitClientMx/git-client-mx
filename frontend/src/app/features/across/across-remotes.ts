import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Router } from '@angular/router';

import { AcrossRow } from '../../core/state/across-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { toAppError } from '../../core/wails/app-error';
import { Backend, Remote } from '../../core/wails/backend';
import { listText, plural } from '../../shared/format';
import { ChangedChecked } from '../../shared/ui/field-events';
import { Icon } from '../../shared/ui/icon';
import { moveRemotes } from '../remotes/move-remote-dialog';
import { RemoteItem, forgeOf, parseAddress } from '../remotes/remote-text';
import { AddressUpdate, changeAddresses } from './address-change-dialog';

/** Eén remote van één repository in de tabel. */
export interface RemoteRow {
  /** Map en remote samen: uniek over de tabel. */
  key: string;
  path: string;
  repository: string;
  remote: Remote;
  host: string;
  protocol: 'https' | 'ssh' | 'other';
}

/** Wat er met een regel gebeurt of gebeurde: ophalen, een nieuw adres, of waarom het niet lukte. */
interface RowState {
  text: string;
  tone: 'busy' | 'ok' | 'bad';
}

/**
 * Across repositories → Remotes (canvas D35): de remotes van alle repositories van de groep (of de open tabs) in één tabel, te
 * filteren op host. Geselecteerde regels kun je ophalen, naar een andere host verhuizen of op SSH zetten; die laatste twee laten
 * eerst elk nieuw adres zien. Op een forge wordt niets aangemaakt.
 */
@Component({
  selector: 'app-across-remotes',
  imports: [ChangedChecked, Icon],
  templateUrl: './across-remotes.html',
  styleUrl: './across-remotes.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AcrossRemotes {

  private readonly backend = inject(Backend);
  private readonly dialog = inject(Dialog);
  private readonly repositories = inject(RepositoryStore);
  private readonly router = inject(Router);

  /** De groep; leeg voor de open tabs. */
  readonly group = input.required<string>();
  /** De repositories van de groep, van de pagina. */
  readonly repositoriesOf = input.required<readonly AcrossRow[]>();

  protected readonly rows = signal<RemoteRow[]>([]);
  protected readonly loading = signal(false);
  protected readonly host = signal('');
  protected readonly selected = signal<ReadonlySet<string>>(new Set());
  protected readonly states = signal<ReadonlyMap<string, RowState>>(new Map());
  protected readonly busy = signal(false);

  /** Alleen de mappen tellen: de pagina werkt zijn regels bij terwijl de forges antwoorden. */
  private readonly paths = computed(() => this.repositoriesOf().map((row) => row.path), { equal: (a, b) => a.join('\n') === b.join('\n') });
  private generation = 0;

  /** De hosts met hun aantal remotes, de meeste eerst. */
  protected readonly hosts = computed(() => {
    const counts = new Map<string, number>();

    for (const row of this.rows()) {
      counts.set(row.host, (counts.get(row.host) ?? 0) + 1);
    }

    return [...counts].map(([host, count]) => ({ host, count })).sort((a, b) => b.count - a.count || a.host.localeCompare(b.host));
  });

  protected readonly shown = computed(() => (this.host() === '' ? this.rows() : this.rows().filter((row) => row.host === this.host())));
  protected readonly chosen = computed(() => this.shown().filter((row) => this.selected().has(row.key)));
  protected readonly allChosen = computed(() => this.shown().length > 0 && this.chosen().length === this.shown().length);

  /** "6 repositories · 9 remotes · 4 on Codeberg, 4 on GitHub and 1 on git.schimmel.dev" */
  protected readonly summary = computed(() => {
    const repositories = new Set(this.rows().map((row) => row.path)).size;
    const parts = this.hosts().map(({ host, count }) => `${count} on ${host === '' ? 'this computer' : forgeOf(host).name}`);

    return `${plural(repositories, 'repository', 'repositories')} · ${plural(this.rows().length, 'remote')}${parts.length > 0 ? ` · ${listText(parts)}` : ''}`;
  });

  constructor() {

    effect(() => {
      const group = this.group();
      const paths = this.paths();

      untracked(() => {
        void this.load(group, paths);
      });
    });
  }

  /** Vraagt alle remotes opnieuw, voor Refresh op de pagina. */
  refresh(): void {

    void this.load(this.group(), this.paths());
  }

  protected hostLabel(host: string): string {

    return host === '' ? 'this computer' : host;
  }

  protected stateOf(row: RemoteRow): RowState | null {

    return this.states().get(row.key) ?? null;
  }

  protected toggle(row: RemoteRow, on: boolean): void {

    this.selected.update((set) => {
      const next = new Set(set);

      if (on) {
        next.add(row.key);
      } else {
        next.delete(row.key);
      }

      return next;
    });
  }

  protected toggleAll(on: boolean): void {

    this.selected.set(on ? new Set(this.shown().map((row) => row.key)) : new Set());
  }

  protected chooseHost(host: string): void {

    this.host.set(host);
  }

  protected async fetch(): Promise<void> {

    await this.each(this.chosen(), 'Fetching…', (row) => this.backend.acrossFetchRemote(this.group(), row.path, row.remote.name), 'Fetched');
  }

  /** Of Make default kan: één remote per repository, want een repository heeft er maar één. */
  protected readonly canMakeDefault = computed(() => {
    const chosen = this.chosen();

    return chosen.length > 0 && new Set(chosen.map((row) => row.path)).size === chosen.length;
  });

  /** Verhuist de gekozen remotes naar een andere host: aanmaken, pushen en omzetten, per remote met de uitkomst. */
  protected async move(): Promise<void> {

    const rows = this.chosen();
    const moved = await moveRemotes(this.dialog, {
      items: rows.map((row) => ({
        ...itemOf(row),
        folder: row.path,
        taken: this.rows().filter((other) => other.path === row.path).map((other) => other.remote.name),
      })),
      run: (item, input) => this.backend.acrossMoveRemote(this.group(), item.folder, input),
    });

    if (moved) {
      await this.reload(rows);
    }
  }

  protected async makeDefault(): Promise<void> {

    const rows = this.chosen();

    await this.each(rows, 'Setting…', (row) => this.backend.acrossSetDefaultRemote(this.group(), row.path, row.remote.name), 'Default now');
    await this.reload(rows);
  }

  protected async switchToSsh(): Promise<void> {

    await this.change();
  }

  /** Opent de repository in een tab, op Remotes. */
  protected async open(row: RemoteRow): Promise<void> {

    if (await this.repositories.open(row.path)) {
      await this.router.navigate(['/repository'], { queryParams: { view: 'remotes' } });
    }
  }

  private async change(): Promise<void> {

    const rows = this.chosen();
    const updates = await changeAddresses(this.dialog, {
      items: rows.map(itemOf),
    });

    if (updates === null || updates.length === 0) {
      return;
    }

    const byKey = new Map(updates.map((update: AddressUpdate) => [update.key, update.url]));
    const changing = rows.filter((row) => byKey.has(row.key));

    await this.each(changing, 'Changing…', (row) => this.backend.acrossSetRemoteUrl(this.group(), row.path, row.remote.name, byKey.get(row.key) ?? ''), 'Changed');
    await this.reload(changing);
  }

  /** Doet `work` voor elke regel tegelijk (de backend laat er een paar tegelijk lopen) en zet per regel wat er gebeurde. */
  private async each(rows: readonly RemoteRow[], busyText: string, work: (row: RemoteRow) => Promise<void>, doneText: string): Promise<void> {

    this.busy.set(true);

    for (const row of rows) {
      this.setState(row.key, { text: busyText, tone: 'busy' });
    }

    await Promise.all(rows.map(async (row) => {
      try {
        await work(row);
        this.setState(row.key, { text: doneText, tone: 'ok' });
      } catch (error) {
        const appError = toAppError(error);

        this.setState(row.key, { text: `Failed: ${appError.detail || appError.code}`, tone: 'bad' });
      }
    }));

    this.busy.set(false);
  }

  private setState(key: string, state: RowState): void {

    this.states.update((map) => new Map(map).set(key, state));
  }

  /** Vraagt de remotes van de mappen van `rows` opnieuw, voor hun nieuwe adressen. */
  private async reload(rows: readonly RemoteRow[]): Promise<void> {

    const paths = [...new Set(rows.map((row) => row.path))];
    const fresh = await Promise.all(paths.map((path) => this.remotesOf(this.group(), path)));
    const byPath = new Map(paths.map((path, index) => [path, fresh[index]]));

    this.rows.update((all) => {
      const kept = all.filter((row) => !byPath.has(row.path));

      return order([...kept, ...[...byPath.values()].flat()], this.paths());
    });
  }

  private async load(group: string, paths: readonly string[]): Promise<void> {

    const generation = ++this.generation;

    this.loading.set(true);

    const lists = await Promise.all(paths.map((path) => this.remotesOf(group, path)));

    if (generation === this.generation) {
      this.rows.set(lists.flat());
      this.selected.set(new Set());
      this.states.set(new Map());
      this.loading.set(false);
    }
  }

  private async remotesOf(group: string, path: string): Promise<RemoteRow[]> {

    const repository = this.repositoriesOf().find((row) => row.path === path)?.name ?? path;

    try {
      const remotes = await this.backend.acrossRemotes(group, path);

      return remotes.map((remote) => {
        const address = parseAddress(remote.url);

        return { key: `${path}\n${remote.name}`, path, repository, remote, host: address.host, protocol: address.protocol };
      });
    } catch {
      // Een map die niet te lezen is, staat op het overzicht met de reden; hier heeft hij gewoon geen remotes.
      return [];
    }
  }
}

function itemOf(row: RemoteRow): RemoteItem {

  return { key: row.key, repository: row.repository, remote: row.remote.name, url: row.remote.url };
}

/** In de volgorde van de groep, en per repository op naam van de remote. */
function order(rows: RemoteRow[], paths: readonly string[]): RemoteRow[] {

  return rows.sort((a, b) => paths.indexOf(a.path) - paths.indexOf(b.path) || a.remote.name.localeCompare(b.remote.name));
}
