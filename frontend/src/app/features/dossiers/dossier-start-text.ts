import { Status } from '../../core/wails/backend';
import { plural } from '../../shared/format';

/**
 * De groene regel als niets op je wacht: hoeveel agents werken, en hoe de branch ervoor staat tegenover zijn upstream. Alleen
 * wat de app al weet; de forge wordt er niet voor gevraagd.
 */
export function allClearText(agents: number, status: Status | null): string {

  const parts = [agents === 0 ? 'no agent is running' : `${plural(agents, 'agent')} ${agents === 1 ? 'is' : 'are'} working`];
  const branch = status?.head.branch ?? '';

  if (status !== null && branch !== '' && !status.head.detached) {
    if (status.upstream === '') {
      parts.push(`${branch} has no upstream`);
    } else if (status.ahead === 0 && status.behind === 0) {
      parts.push(`${branch} is up to date with ${status.upstream}`);
    } else if (status.behind === 0) {
      parts.push(`${branch} has ${plural(status.ahead, 'commit')} to push`);
    } else if (status.ahead === 0) {
      parts.push(`${branch} is ${plural(status.behind, 'commit')} behind ${status.upstream}`);
    } else {
      parts.push(`${branch} and ${status.upstream} have both moved on`);
    }
  }

  const text = parts.join('; ');

  return `${text.charAt(0).toUpperCase()}${text.slice(1)}.`;
}

/**
 * Een naam voor de agent die niet uit de tekst van de opdracht komt: de soort taak (of "task") en de datum, zoals "bugfix-1203".
 * De soort wordt klein en met streepjes ("new feature" wordt "new-feature"). Bestaat de naam al, dan komt er een nummer achter.
 */
export function agentName(kind: string, now: Date, taken: readonly string[] = []): string {

  const slug = kind.normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 40);
  const base = `${slug || 'task'}-${String(now.getMonth() + 1).padStart(2, '0')}${String(now.getDate()).padStart(2, '0')}`;

  if (!taken.includes(base)) {

    return base;
  }

  let n = 2;

  while (taken.includes(`${base}-${n}`)) {
    n++;
  }

  return `${base}-${n}`;
}

/** De voortgang van een agent uit zijn plan (report_status): de stap, hoeveel er zijn, en wat hij nu doet. */
export function planProgress(plan: readonly string[], step: number): { step: number; total: number; now: string } | null {

  if (plan.length === 0 || step < 1) {

    return null;
  }

  const current = Math.min(step, plan.length);

  return { step: current, total: plan.length, now: plan[current - 1] };
}
