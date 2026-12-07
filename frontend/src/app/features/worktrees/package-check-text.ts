import { PackageCheckName, PackageFacts, PackageScripts, PackageStatus } from '../../core/wails/backend';

/** Jonger dan zoveel dagen valt een pakket op. */
const NEW_DAYS = 30;
const DAY_MS = 24 * 60 * 60 * 1000;

/** Waaraan de dialoog een naam herkent. */
export function nameKey(name: PackageCheckName): string {

  return `${name.ecosystem}\n${name.name}`;
}

/** Hoeveel namen er naar welke hosts gaan: de zin boven de knop Send. */
export function sentSummary(names: readonly PackageCheckName[]): string {

  if (names.length === 0) {
    return '';
  }

  const perHost = new Map<string, number>();

  for (const name of names) {
    for (const host of name.hosts) {
      perHost.set(host, (perHost.get(host) ?? 0) + 1);
    }
  }

  return `Send goes to ${[...perHost].map(([host, count]) => `${host} (${count})`).join(', ')}.`;
}

function ageText(created: Date, now: Date): string {

  const days = Math.max(0, Math.floor((now.getTime() - created.getTime()) / DAY_MS));

  if (days < 60) {
    return days === 1 ? '1 day' : `${days} days`;
  }

  return days < 730 ? `${Math.floor(days / 30)} months` : `${Math.floor(days / 365)} years`;
}

function date(value: Date): string {

  return value.toISOString().slice(0, 10);
}

/** Wat het register zei, een regel per gegeven; wat het niet zegt, heet "unknown". */
export function factLines(facts: PackageFacts, now: Date = new Date()): string[] {

  if (facts.status === PackageStatus.StatusMissing) {
    return ['Not found in the public registry. The name may be made up, private or withdrawn.'];
  }

  if (facts.status !== PackageStatus.StatusFound) {
    return [`Could not look it up: ${facts.error}`];
  }

  const created = facts.created ? new Date(facts.created) : null;
  const latest = facts.latest ? `${facts.latest}${facts.latestAt ? ` (${date(new Date(facts.latestAt))})` : ''}` : 'unknown';
  const scripts = facts.scripts === PackageScripts.ScriptsYes ? 'yes' : facts.scripts === PackageScripts.ScriptsNo ? 'none' : 'unknown';

  return [
    created ? `First published ${date(created)}, ${ageText(created, now)} ago${isNew(created, now) ? ' (very new)' : ''}` : 'First published: unknown',
    `Latest version: ${latest}`,
    facts.downloads === null ? 'Downloads: unknown' : `Downloads: ${facts.downloads.toLocaleString('en-US')} ${facts.downloadsPeriod}`,
    `Install scripts: ${scripts}${facts.scriptsNote ? ` (${facts.scriptsNote})` : ''}`,
  ];
}

function isNew(created: Date, now: Date): boolean {

  return now.getTime() - created.getTime() < NEW_DAYS * DAY_MS;
}

/** Rood bij wat om een blik vraagt: niet gevonden, of heel nieuw. */
export function factTone(facts: PackageFacts, now: Date = new Date()): 'bad' | 'plain' {

  const young = facts.created !== null && isNew(new Date(facts.created), now);

  return facts.status === PackageStatus.StatusMissing || young ? 'bad' : 'plain';
}
