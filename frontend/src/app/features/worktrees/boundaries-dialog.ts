import { Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, ElementRef, afterNextRender, computed, inject, Injector, signal } from '@angular/core';

import { BoundaryStore } from '../../core/state/boundary-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { Backend, TreeItem } from '../../core/wails/backend';
import { describeRefusal } from '../../core/wails/error-messages';
import { plural } from '../../shared/format';
import { InputText } from '../../shared/ui/field-events';
import { Icon } from '../../shared/ui/icon';
import { openDialog } from '../../shared/ui/open-dialog';

/** Een regel in de dialoog. `id` houdt de velden op hun plek als er een regel weggaat. */
interface Row {
  id: number;
  pattern: string;
  reason: string;
}

/** De lijst onder het padveld: mappen en bestanden op die plek in de repository. */
interface Completion {
  rowId: number;
  /** Wat er getypt was toen de lijst kwam: dat deel staat vet. */
  typed: string;
  items: TreeItem[];
  active: number;
}

/** Grenzen die vaak voorkomen; een klik zet er een kaart voor neer. */
export const BOUNDARY_SUGGESTIONS = ['LICENSE', '.github/**', '*.lock', '.env*', 'database/migrations'];

/** Hoeveel regels de lijst onder het padveld hoogstens toont. */
const MAX_COMPLETIONS = 8;

/**
 * Bewerkt de grenzen voor agents van de repository (canvas D44): een kaart per grens, met het pad bovenaan en de reden
 * eronder. Het padveld vult aan met de mappen en bestanden in HEAD, een map tegelijk (BrowseService). Wat aan een grens
 * mist (een reden zonder pad, hetzelfde pad twee keer) staat bij de kaart; opslaan blijft in de dialoog als de backend
 * een patroon weigert, zodat de invoer niet verloren gaat.
 */
@Component({
  selector: 'app-boundaries-dialog',
  imports: [Icon, InputText],
  templateUrl: './boundaries-dialog.html',
  styleUrl: './boundaries-dialog.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class BoundariesDialog {

  protected readonly store = inject(BoundaryStore);
  protected readonly ref = inject<DialogRef<boolean>>(DialogRef);
  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly injector = inject(Injector);
  protected readonly plural = plural;

  private nextId = 0;
  /** Zonder grenzen meteen een lege regel: daar komt de eerste. */
  protected readonly rows = signal<Row[]>(this.initialRows());
  protected readonly error = signal<string | null>(null);
  /** Pas na een poging tot bewaren staan alle meldingen bij de kaarten; hetzelfde pad twee keer meteen. */
  private readonly tried = signal(false);
  protected readonly syntaxOpen = signal(false);
  protected readonly completion = signal<Completion | null>(null);
  /** De mappen die al opgehaald zijn, per map; een map vraagt het maar één keer. */
  private readonly listings = new Map<string, Promise<TreeItem[]>>();

  /** De commit waar de aanvulling uit komt, en hoe hij heet. */
  private readonly head = computed(() => this.repositories.repository()?.head ?? null);
  protected readonly headLabel = computed(() => {
    const head = this.head();

    return head === null ? '' : head.branch ? `${head.branch} (HEAD)` : `${head.commit.slice(0, 7)} (HEAD)`;
  });

  /** Wat er per grens mist, op id. */
  protected readonly problems = computed(() => {
    const problems = new Map<number, string>();
    const rows = this.rows();
    const tried = this.tried();

    rows.forEach((row, index) => {
      const pattern = normalized(row.pattern);

      if (pattern === '') {
        if (tried && row.reason.trim() !== '') {
          problems.set(row.id, 'Give a path, or remove this boundary.');
        }

        return;
      }

      const first = rows.findIndex((other) => normalized(other.pattern) === pattern);

      if (first < index) {
        problems.set(row.id, `Same path as boundary ${first + 1} (paths are not case-sensitive).`);
      }
    });

    return problems;
  });
  /** Hoeveel grenzen er bewaard worden: een kaart zonder pad en reden telt niet. */
  protected readonly count = computed(() => this.rows().filter((row) => row.pattern.trim() !== '' || row.reason.trim() !== '').length);
  /** De suggesties die nog geen grens zijn. */
  protected readonly suggestions = computed(() => {
    const taken = new Set(this.rows().map((row) => normalized(row.pattern)));

    return BOUNDARY_SUGGESTIONS.filter((suggestion) => !taken.has(normalized(suggestion)));
  });

  protected add(pattern = ''): void {

    const row = this.row(pattern, '');

    // Een lege kaart onderaan wordt hergebruikt voor een suggestie.
    const rows = this.rows();
    const last = rows.at(-1);

    if (pattern !== '' && last !== undefined && last.pattern.trim() === '' && last.reason.trim() === '') {
      this.rows.set([...rows.slice(0, -1), { ...last, pattern }]);
      this.focus(`boundary-reason-${last.id}`);

      return;
    }

    this.rows.update((current) => [...current, row]);
    this.focus(pattern === '' ? `boundary-path-${row.id}` : `boundary-reason-${row.id}`);
  }

  protected remove(row: Row): void {

    this.rows.update((rows) => rows.filter((other) => other.id !== row.id));

    if (this.completion()?.rowId === row.id) {
      this.completion.set(null);
    }
  }

  protected edit(row: Row, field: 'pattern' | 'reason', value: string): void {

    this.rows.update((rows) => rows.map((other) => (other.id === row.id ? { ...other, [field]: value } : other)));

    if (field === 'pattern') {
      void this.complete(row.id, value);
    }
  }

  /** De pijltjes, Enter, Tab en Esc in een padveld met de lijst open. */
  protected onPathKey(row: Row, event: KeyboardEvent): void {

    const completion = this.completion();

    if (completion === null || completion.rowId !== row.id) {
      return;
    }

    const item = completion.items[completion.active];

    switch (event.key) {
      case 'ArrowDown':
      case 'ArrowUp': {
        event.preventDefault();

        const step = event.key === 'ArrowDown' ? 1 : -1;
        const active = (completion.active + step + completion.items.length) % completion.items.length;

        this.completion.set({ ...completion, active });
        break;
      }
      case 'Enter':
        event.preventDefault();
        this.take(row, item, false);
        break;
      case 'Tab':
        if (item.kind === 'directory') {
          event.preventDefault();
          this.take(row, item, true);
        }

        break;
      case 'Escape':
        // Alleen de lijst dicht, niet de dialoog.
        event.preventDefault();
        event.stopPropagation();
        this.completion.set(null);
        break;
    }
  }

  /** Neemt een regel uit de lijst over; met `into` gaat het een map in en blijft de lijst open. */
  protected take(row: Row, item: TreeItem, into: boolean): void {

    const pattern = into ? `${item.path}/` : item.path;

    this.rows.update((rows) => rows.map((other) => (other.id === row.id ? { ...other, pattern } : other)));
    this.completion.set(null);

    if (into) {
      void this.complete(row.id, pattern);
    }
  }

  protected closeCompletion(row: Row): void {

    if (this.completion()?.rowId === row.id) {
      this.completion.set(null);
    }
  }

  /** De regel in de lijst, met wat er getypt was apart, voor de vette letters. */
  protected split(completion: Completion, item: TreeItem): { typed: string; rest: string } {

    const length = Math.min(completion.typed.length, item.path.length);

    return { typed: item.path.slice(0, length), rest: item.path.slice(length) + (item.kind === 'directory' ? '/' : '') };
  }

  /** Bewaart de regels in deze volgorde; lege regels laat de backend weg. */
  protected async save(event: Event): Promise<void> {

    event.preventDefault();
    this.completion.set(null);
    // De melding van een vorige poging klopt niet meer zodra de gebruiker opnieuw bewaart.
    this.error.set(null);
    this.tried.set(true);

    const problems = this.problems().size;

    if (problems > 0) {
      this.error.set(`Not saved: ${problems === 1 ? '1 boundary needs' : `${problems} boundaries need`} a look.`);

      return;
    }

    const error = await this.store.save(this.rows().map(({ pattern, reason }) => ({ pattern, reason })));

    if (error === null) {
      this.ref.close(true);
    } else {
      this.error.set(describeRefusal(error, 'Not saved'));
    }
  }

  /**
   * Vult het padveld aan: de mappen en bestanden in de map voor de laatste /, die beginnen met wat erna staat (hoofdletters
   * tellen niet). Een patroon met * ? [ of ! krijgt geen lijst: daar valt niets aan te vullen.
   */
  private async complete(rowId: number, value: string): Promise<void> {

    const head = this.head();
    const root = this.repositories.repository()?.root;

    if (head === null || head.unborn || root === undefined || value.trim() === '' || /[*?[\]!\\]/.test(value)) {
      this.completion.set(null);

      return;
    }

    const slash = value.lastIndexOf('/');
    const dir = slash < 0 ? '' : value.slice(0, slash);
    const prefix = value.slice(slash + 1).toLowerCase();
    const entries = await this.listing(root, head.commit, dir);
    const current = this.rows().find((row) => row.id === rowId);

    // Intussen verder getypt: dat antwoord geldt niet meer.
    if (current === undefined || current.pattern !== value) {
      return;
    }

    // Intussen het veld verlaten: een lijst onder een veld zonder focus reageert op geen toets en gaat niet meer dicht.
    if (document.activeElement?.id !== `boundary-path-${rowId}`) {
      return;
    }

    const exact = (entry: TreeItem): boolean => entry.path.toLowerCase() === value.toLowerCase();
    // Wat precies zo getypt is, staat vooraan: Enter laat het dan staan in plaats van er een langere naam van te maken.
    const matches = entries.filter((entry) => entry.name.toLowerCase().startsWith(prefix)).sort((a, b) => Number(exact(b)) - Number(exact(a)));
    // Valt er naast wat er al staat niets te kiezen, dan komt er geen lijst.
    const items = matches.length === 1 && exact(matches[0]) ? [] : matches.slice(0, MAX_COMPLETIONS);

    this.completion.set(items.length === 0 ? null : { rowId, typed: value, items, active: 0 });
  }

  private listing(root: string, hash: string, dir: string): Promise<TreeItem[]> {

    const key = `${hash}\u0000${dir}`;
    let listing = this.listings.get(key);

    if (listing === undefined) {
      // Een map die niet bestaat, of een fout: geen lijst, en typen gaat gewoon door.
      listing = this.backend.browseTree(root, hash, dir).then(
        (result) => result.entries,
        () => [],
      );
      this.listings.set(key, listing);
    }

    return listing;
  }

  private focus(id: string): void {

    afterNextRender(() => this.host.nativeElement.querySelector<HTMLElement>(`#${id}`)?.focus(), { injector: this.injector });
  }

  private initialRows(): Row[] {

    const boundaries = this.store.boundaries();

    return boundaries.length === 0 ? [this.row('', '')] : boundaries.map((boundary) => this.row(boundary.pattern, boundary.reason));
  }

  private row(pattern: string, reason: string): Row {

    return { id: this.nextId++, pattern, reason };
  }
}

/** Een pad zoals de backend het vergelijkt: zonder spaties en / aan het eind, in kleine letters. */
function normalized(pattern: string): string {

  return pattern.trim().replace(/\/+$/, '').toLowerCase();
}

/**
 * Opent de dialoog met de grenzen voor agents van de repository in de tab.
 *
 * @returns `true` als de gebruiker ze bewaarde.
 */
export async function editBoundaries(dialog: Dialog): Promise<boolean> {

  return (await openDialog<boolean>(dialog, BoundariesDialog, { ariaLabelledBy: 'boundaries-title', ariaDescribedBy: 'boundaries-message' })) === true;
}
