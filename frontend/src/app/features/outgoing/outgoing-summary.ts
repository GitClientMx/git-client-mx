import { formatDate } from '@angular/common';

import { Hotspot, Outgoing, OutgoingCommit, OutgoingFile, RiskLevel } from '../../core/wails/backend';
import { listText, plural } from '../../shared/format';
import { baseName } from '../../shared/paths';
import { secretPlace } from '../worktrees/branch-secrets-text';

/**
 * Wat er met een push meegaat, samengevat (canvas D16): de mappen waar het landt, de controles voor je pusht, en de
 * commits per dag.
 */

/** Hoe diep een map telt: "frontend/src/app/features/blame" is één plek. */
const AREA_DEPTH = 5;

/** Een map waar de push iets verandert. */
export interface Area {
  path: string;
  files: OutgoingFile[];
  added: number;
  deleted: number;
}

/** Een controle voor je pusht. */
export interface Check {
  kind: 'ok' | 'warn' | 'danger' | 'info';
  title: string;
  detail: string;
}

/** De commits van één dag. */
export interface Day {
  label: string;
  commits: OutgoingCommit[];
}

/** De mappen waar de push iets verandert, de meest veranderde eerst. */
export function areas(files: readonly OutgoingFile[]): Area[] {

  const byPath = new Map<string, Area>();

  for (const file of files) {
    const parts = file.path.split('/');
    const path = parts.length === 1 ? file.path : parts.slice(0, Math.min(parts.length - 1, AREA_DEPTH)).join('/');
    const area = byPath.get(path) ?? { path, files: [], added: 0, deleted: 0 };

    area.files.push(file);
    area.added += file.added;
    area.deleted += file.deleted;
    byPath.set(path, area);
  }

  return [...byPath.values()].sort((a, b) => b.added + b.deleted - (a.added + a.deleted) || a.path.localeCompare(b.path));
}

/** Of een commit een merge is. */
export function isMerge(commit: OutgoingCommit): boolean {

  return commit.parents.length > 1;
}

/** De bestanden van de push die vaak veranderen en fixes krijgen (risico medium of hoog), het hoogste eerst. */
export function hotFiles(outgoing: Outgoing, hotspots: readonly Hotspot[]): Hotspot[] {

  const paths = new Set(outgoing.files.map((file) => file.path));

  return hotspots.filter((hot) => paths.has(hot.path) && hot.risk !== RiskLevel.RiskLow);
}

/** De controle op geheimen. "Niets gevonden" geldt niet als vinkje als niet elke commit is nagelopen. */
function secretsCheck(outgoing: Outgoing, secrets: Outgoing['secrets']): Check {

  const skipped = outgoing.secretsPartial ? ' Not every commit was checked one by one: only the newest and the end result.' : '';

  if (secrets.length > 0) {
    const found = listText(secrets.slice(0, 3).map((secret) => `${secret.kind} in ${secretPlace(secret)}`));

    return { kind: 'danger', title: plural(secrets.length, 'possible secret'), detail: `${found}. Once pushed, it is out.${skipped}` };
  }

  const detail = `Nothing that looks like a key or token in the ${plural(outgoing.files.length, 'changed file')}.`;

  return outgoing.secretsPartial ? { kind: 'warn', title: 'Not all commits checked for secrets', detail: detail + skipped } : { kind: 'ok', title: 'No secrets', detail };
}

/** De controles voor je pusht: overschrijven, geheimen, binaire bestanden, hotspots, agents en handtekeningen. */
export function checks(outgoing: Outgoing, hot: readonly Hotspot[]): Check[] {

  const result: Check[] = [];
  const upstream = outgoing.upstream;
  const total = outgoing.commits.length;

  result.push(
    outgoing.behind === 0
      ? { kind: 'ok', title: 'Fast-forward', detail: `${upstream} is part of ${outgoing.branch}: nothing on the remote is overwritten.` }
      : {
          kind: 'danger',
          title: `${upstream} has ${plural(outgoing.behind, 'commit')} you don't have`,
          detail: 'The remote refuses this push. Pull first, then push. After a rebase or amend: Force push.',
        },
  );

  const secrets = outgoing.secrets.filter((secret) => !secret.low);

  result.push(secretsCheck(outgoing, secrets));

  const binaries = outgoing.files.filter((file) => file.binary);

  result.push(
    binaries.length === 0
      ? { kind: 'ok', title: 'No binary files', detail: 'Only text changes.' }
      : { kind: 'info', title: plural(binaries.length, 'binary file'), detail: listText(binaries.slice(0, 3).map((file) => file.path)) },
  );

  if (hot.length > 0) {
    result.push({
      kind: 'warn',
      title: `${plural(hot.length, 'hotspot')} touched`,
      detail: `${listText(hot.slice(0, 3).map((file) => `${baseName(file.path)}${file.risk === RiskLevel.RiskHigh ? ' (high)' : ''}`))} change often and get fixes. Worth a second look.`,
    });
  }

  const merges = outgoing.commits.filter(isMerge).length;
  const agents = outgoing.commits.filter((commit) => commit.agent).length;

  if (merges > 0 || agents > 0) {
    const parts = [merges > 0 ? plural(merges, 'merge') : '', agents > 0 ? `${plural(agents, 'commit')} by an agent` : ''].filter((part) => part !== '');

    result.push({ kind: 'info', title: listText(parts), detail: 'Their work goes out with yours.' });
  }

  const unsigned = outgoing.commits.filter((commit) => !commit.signed).length;

  result.push(
    unsigned === 0
      ? { kind: 'ok', title: 'All signed', detail: `Every one of the ${plural(total, 'commit')} has a signature.` }
      : { kind: 'info', title: 'Not signed', detail: unsigned === total ? `None of the ${plural(total, 'commit')} is signed.` : `${unsigned} of the ${total} commits are not signed.` },
  );

  return result;
}

/** Hoe zwaar een controle weegt, voor de chips: de zwaarste eerst. */
export function worst(list: readonly Check[]): Check['kind'] {

  return list.some((check) => check.kind === 'danger') ? 'danger' : list.some((check) => check.kind === 'warn') ? 'warn' : 'ok';
}

/** De commits per dag: Today, Yesterday, of de datum. */
export function days(commits: readonly OutgoingCommit[], now: Date = new Date()): Day[] {

  const result: Day[] = [];
  const key = (date: Date): string => formatDate(date, 'yyyy-MM-dd', 'en-US');
  const yesterday = new Date(now.getTime() - 24 * 60 * 60 * 1000);

  for (const commit of commits) {
    const when = new Date(commit.when);
    const label = key(when) === key(now) ? 'Today' : key(when) === key(yesterday) ? 'Yesterday' : formatDate(when, 'd MMM y', 'en-US');
    const last = result.at(-1);

    if (last?.label === label) {
      last.commits.push(commit);
    } else {
      result.push({ label, commits: [commit] });
    }
  }

  return result;
}
