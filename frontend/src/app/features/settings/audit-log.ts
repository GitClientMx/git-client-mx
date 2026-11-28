import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, input, signal } from '@angular/core';

import { AuditEntry } from '../../core/wails/backend';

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

/** Hoe vaak een regel dezelfde aanvraag was. Een log van vóór de teller heeft 0, en dat is één keer. */
export function timesOf(entry: AuditEntry): number {

  return Math.max(entry.count, 1);
}

function unique(values: readonly string[]): string[] {

  return [...new Set(values)].sort();
}

/**
 * Het auditlog van het MCP-endpoint, bij Instellingen: de acties die clients vroegen en hoe ze afliepen. Met een samenvatting per uitkomst (in aanvragen,
 * niet in regels: herhaalde aanvragen die niet doorgingen zijn één regel met een teller), filters op tekst, tool, client en uitkomst, en een hint over
 * wat steeds tegen een uitgezette groep aanliep.
 *
 * De filters werken op de regels die de backend gaf (de laatste 200): er is geen tweede zoekroute naast het log zelf.
 */
@Component({
  selector: 'app-audit-log',
  imports: [DatePipe],
  templateUrl: './audit-log.html',
  styleUrl: './audit-log.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AuditLog {

  /** De regels van het log, de nieuwste eerst, zoals de backend ze geeft. */
  readonly entries = input.required<readonly AuditEntry[]>();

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

  protected readonly times = timesOf;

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

    return [entry.client, entry.tool, entry.title, entry.repository, entry.detail].some((field) => field.toLowerCase().includes(needle));
  }
}
