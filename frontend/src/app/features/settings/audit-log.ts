import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, input, output, signal } from '@angular/core';

import { AuditEntry, MCPActions } from '../../core/wails/backend';
import { ACTIONS, actionOf, timesOf } from './mcp-actions';
import { ChangedText, InputText } from '../../shared/ui/field-events';
import { nearDay } from '../../shared/format';

/** De uitkomsten van een aanvraag, in de volgorde van de samenvatting, met hun tekst voor de gebruiker (de Outcome-constanten in internal/mcp/state.go). */
export const AUDIT_OUTCOMES: readonly { readonly key: string; readonly label: string }[] = [
  { key: 'done', label: 'Done' },
  { key: 'refused', label: 'Denied' },
  { key: 'disabled', label: 'Disabled' },
  { key: 'noAnswer', label: 'No answer' },
  { key: 'failed', label: 'Failed' },
];

/** Hoeveel tools de hint over uitgezette groepen noemt. */
const MOST_DISABLED = 3;

/** De naam van een dag boven een stuk van het log: "Today", "Yesterday", "27 Nov", of met het jaar als het een ander jaar is. */
export function dayLabel(date: Date, now: Date): string {

  const near = nearDay(date, now);

  if (near !== null) {
    return near;
  }

  const options: Intl.DateTimeFormatOptions = { day: 'numeric', month: 'short', ...(date.getFullYear() === now.getFullYear() ? {} : { year: 'numeric' }) };

  return date.toLocaleDateString('en-GB', options);
}

function unique(values: readonly string[]): string[] {

  return [...new Set(values)].sort();
}

/**
 * Het auditlog van het MCP-endpoint, een eigen tabblad bij Instellingen (canvas D30): de acties die clients en de assistent vroegen en hoe ze afliepen.
 * Bovenaan de totalen per uitkomst (in aanvragen, niet in regels: herhaalde aanvragen die niet doorgingen zijn één regel met een teller), die ook het
 * filter zijn; dan wat steeds tegen een uitgezette groep aanliep, met een knop om die groep aan te zetten; filters op tekst, tool en client; en het log
 * per dag, de uitkomst vooraan.
 *
 * De filters werken op de regels die de backend gaf (de laatste 200): er is geen tweede zoekroute naast het log zelf.
 */
@Component({
  selector: 'app-audit-log',
  imports: [DatePipe, InputText, ChangedText],
  templateUrl: './audit-log.html',
  styleUrl: './audit-log.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AuditLog {

  /** De regels van het log, de nieuwste eerst, zoals de backend ze geeft. */
  readonly entries = input.required<readonly AuditEntry[]>();
  /** Welke groepen nu aan staan; null zolang de stand van het endpoint er niet is. */
  readonly actions = input<MCPActions | null>(null);
  /** Per tool die iets verandert de groep waar hij in valt (EndpointStatus.groups). */
  readonly groups = input<Readonly<Record<string, string | undefined>>>({});
  /** De gebruiker zet een groep aan vanuit de melding over uitgezette groepen. */
  readonly turnOn = output<keyof MCPActions>();
  /** Naar het tabblad MCP endpoint. */
  readonly openEndpoint = output();

  protected readonly text = signal('');
  protected readonly tool = signal('');
  protected readonly client = signal('');
  protected readonly outcome = signal('');

  /** Hoe vaak elke uitkomst voorkwam, in aanvragen en over het hele log: de samenvatting verandert niet met de filters. */
  protected readonly summary = computed(() => {
    const counts = new Map<string, number>();

    for (const entry of this.entries()) {
      counts.set(entry.outcome, (counts.get(entry.outcome) ?? 0) + timesOf(entry));
    }

    // Eerst de bekende uitkomsten in hun volgorde, dan wat er bijkwam in de backend en hier nog geen naam heeft.
    const known = new Set(AUDIT_OUTCOMES.map((item) => item.key));
    const keys = [...AUDIT_OUTCOMES.map((item) => item.key), ...[...counts.keys()].filter((key) => !known.has(key)).sort()];

    return keys.filter((key) => counts.has(key)).map((key) => ({ key, label: this.labelOf(key), count: counts.get(key) ?? 0 }));
  });

  protected readonly tools = computed(() => unique(this.entries().map((entry) => entry.tool)));
  protected readonly clients = computed(() => unique(this.entries().map((entry) => entry.client)));

  protected readonly visible = computed(() => {
    const needle = this.text().trim().toLowerCase();

    return this.entries().filter((entry) => this.matches(entry, needle));
  });

  protected readonly filtering = computed(() => this.text().trim() !== '' || this.tool() !== '' || this.client() !== '' || this.outcome() !== '');

  /** De tools die het vaakst tegen een uitgezette groep aanliepen, met hoe vaak: de gebruiker ziet zo wat agents proberen en niet mogen. */
  protected readonly mostDisabled = computed(() => {
    const counts = new Map<string, number>();

    for (const entry of this.entries()) {
      if (entry.outcome === 'disabled') {
        counts.set(entry.tool, (counts.get(entry.tool) ?? 0) + timesOf(entry));
      }
    }

    return [...counts.entries()]
      .map(([tool, times]) => ({ tool, times }))
      .sort((a, b) => b.times - a.times || a.tool.localeCompare(b.tool))
      .slice(0, MOST_DISABLED);
  });

  /**
   * De groep achter de tool die het vaakst tegen een uitgezette groep aanliep, als die nu nog uit staat: de melding biedt dan aan hem aan te
   * zetten. Alleen groepen die een MCP-client kan krijgen; de assistent zet je bij Claude aan.
   */
  protected readonly offer = computed(() => {
    const actions = this.actions();
    const top = this.mostDisabled()[0];
    const key = top === undefined ? undefined : this.groups()[top.tool];
    const action = ACTIONS.find((item) => item.key === key);

    return actions === null || action === undefined || actions[action.key] ? null : action;
  });

  /** De zichtbare regels per dag, de nieuwste eerst. */
  protected readonly days = computed(() => {
    const now = new Date();
    const days: { label: string; entries: AuditEntry[] }[] = [];

    for (const entry of this.visible()) {
      const label = dayLabel(entry.at, now);
      const last = days.at(-1);

      if (last?.label === label) {
        last.entries.push(entry);
      } else {
        days.push({ label, entries: [entry] });
      }
    }

    return days;
  });

  protected readonly times = timesOf;

  /**
   * Een vaste sleutel per regel: een nieuwe regel komt bovenaan, en op de plek in de lijst zouden alle regels opnieuw getekend
   * worden en zou een opengeklapte tekst naar de regel eronder springen.
   */
  protected keyOf(entry: AuditEntry): string {

    return `${new Date(entry.at).getTime()}|${entry.client}|${entry.tool}|${entry.repository}|${entry.outcome}`;
  }

  /** Wat er onder een regel staat: de fout, of bij een uitgezette groep welke dat was. */
  protected why(entry: AuditEntry): string {

    if (entry.detail !== '') {

      return entry.detail;
    }

    const action = entry.outcome === 'disabled' ? actionOf(this.groups()[entry.tool] ?? '') : null;

    return action === null ? '' : `${action.label} was off at that moment.`;
  }

  protected labelOf(key: string): string {

    return AUDIT_OUTCOMES.find((item) => item.key === key)?.label ?? key;
  }

  /** Een klik op een uitkomst in de samenvatting filtert erop; nog een klik haalt het filter weg. */
  protected toggleOutcome(key: string): void {

    this.outcome.update((current) => (current === key ? '' : key));
  }

  protected clear(): void {

    this.text.set('');
    this.tool.set('');
    this.client.set('');
    this.outcome.set('');
  }

  private matches(entry: AuditEntry, needle: string): boolean {

    if (this.outcome() !== '' && entry.outcome !== this.outcome()) {
      return false;
    }

    if (this.tool() !== '' && entry.tool !== this.tool()) {
      return false;
    }

    if (this.client() !== '' && entry.client !== this.client()) {
      return false;
    }

    if (needle === '') {
      return true;
    }

    return [entry.client, entry.tool, entry.title, entry.repository, entry.detail, entry.quote].some((field) => field.toLowerCase().includes(needle));
  }
}
