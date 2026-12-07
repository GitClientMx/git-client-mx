import { ActionPreview, EdgeKind, GraphRow, LogEntry, PreviewState, ShadowCommit } from '../../core/wails/backend';

/** Een rij van de virtuele lijst: een echte commit of een schaduwcommit uit een voorvertoning. */
export type ListRow =
  | { entry: LogEntry; shadow: null }
  | { entry: null; shadow: ShadowCommit; key: string; label: string; graph: GraphRow };

const LABELS: Record<string, string> = {
  [PreviewState.StateNew]: 'New',
  [PreviewState.StateArrives]: 'Joins',
  [PreviewState.StateConflict]: 'Conflict',
  [PreviewState.StateUnknown]: 'Unknown',
};

/** De schaduwcommits om te tonen: een bestaande commit die al in de lijst staat, komt er niet nog eens boven. */
export function shadowCommits(preview: ActionPreview | null, entries: LogEntry[]): ShadowCommit[] {

  if (preview === null) {
    return [];
  }

  const arriving = new Set(preview.commits.filter((commit) => commit.state === PreviewState.StateArrives).map((commit) => commit.source));
  const loaded = new Set(arriving.size === 0 ? [] : entries.filter((entry) => arriving.has(entry.hash)).map((entry) => entry.hash));

  return preview.commits.filter((commit) => commit.state !== PreviewState.StateArrives || !loaded.has(commit.source));
}

/**
 * De schaduwcommits boven de commits. Ze hangen onderling aan elkaar; waar ze op bouwen zegt een teken bij die commit,
 * want in een virtuele lijst loopt er geen lijn naartoe.
 */
export function listRows(shadows: ShadowCommit[], entries: LogEntry[]): ListRow[] {

  const rows: ListRow[] = shadows.map((shadow, i) => ({
    entry: null,
    shadow,
    key: `preview-${i}`,
    label: LABELS[shadow.state] ?? '',
    graph: {
      column: 0,
      color: 0,
      width: 1,
      edges: [
        ...(i > 0 ? [{ from: 0, to: 0, kind: EdgeKind.EdgeTop, color: 0 }] : []),
        ...(i < shadows.length - 1 ? [{ from: 0, to: 0, kind: EdgeKind.EdgeBottom, color: 0 }] : []),
      ],
    },
  }));

  return rows.concat(entries.map((entry) => ({ entry, shadow: null })));
}

/** Wat de voorvertoning over een bestaande commit zegt: de branch komt er, of de schaduwcommits bouwen erop. */
export function previewMark(preview: ActionPreview | null, shadows: number, hash: string): string {

  if (preview === null) {
    return '';
  }

  if (hash === preview.tip) {
    return `${preview.branch} moves here`;
  }

  return shadows > 0 && hash === preview.base ? 'Preview builds on this' : '';
}
