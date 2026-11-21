import { ReadEntry, ReadGroup, ReadOrder } from '../../core/wails/backend';

/** De koppen van de groepen in de leesvolgorde, in de volgorde van lezen. */
const GROUPS: readonly { group: ReadGroup; label: string }[] = [
  { group: ReadGroup.ReadProduction, label: 'Production code' },
  { group: ReadGroup.ReadTest, label: 'Tests' },
  { group: ReadGroup.ReadLockfile, label: 'Lockfiles' },
  { group: ReadGroup.ReadReformat, label: 'Only reformatted' },
];

/** Een groep bestanden onder één kop. */
export interface ReadSection {
  group: ReadGroup;
  label: string;
  entries: ReadEntry[];
}

/** De bestanden per groep, in de volgorde van lezen; een groep zonder bestanden valt weg. */
export function readSections(entries: readonly ReadEntry[], onlyUnread: boolean): ReadSection[] {

  const sections: ReadSection[] = [];

  for (const { group, label } of GROUPS) {
    const own = entries.filter((entry) => entry.group === group && (!onlyUnread || !entry.read));

    if (own.length > 0) {
      sections.push({ group, label, entries: own });
    }
  }

  return sections;
}

/** De regel boven de lijst: "3 of 12 files still to read", en hoeveel er sinds je lezing veranderden. */
export function readSummary(order: ReadOrder): string {

  const total = order.entries.length;
  const changed = order.entries.filter((entry) => entry.changed).length;
  const base = order.unread === 0 ? `All ${total} ${total === 1 ? 'file' : 'files'} read` : `${order.unread} of ${total} ${total === 1 ? 'file' : 'files'} still to read`;

  return changed === 0 ? base : `${base}, ${changed} changed since you read ${changed === 1 ? 'it' : 'them'}`;
}

/** De regels van een bestand: "+12 −3", of "binary". */
export function readStat(entry: ReadEntry): string {

  return entry.binary ? 'binary' : `+${entry.added} −${entry.deleted}`;
}
