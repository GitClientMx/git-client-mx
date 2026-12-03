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

/** Klein woordenlijstje dat niet in een branchnaam hoort. */
const SKIP = new Set(['the', 'a', 'an', 'to', 'of', 'in', 'on', 'for', 'and', 'with', 'please', 'de', 'het', 'een', 'en', 'van', 'te', 'op', 'je', 'dat']);

/**
 * Een naam voor de agent uit de opdracht: de eerste vier woorden die iets zeggen, klein en met streepjes, zonder accenten;
 * hoogstens 40 tekens. Bestaat hij al, dan komt er een nummer achter.
 */
export function nameFromTask(task: string, taken: readonly string[] = []): string {

  const words = task.normalize('NFD').replace(/[̀-ͯ]/g, '').toLowerCase().match(/[a-z0-9]+/g) ?? [];
  const base = words.filter((word) => !SKIP.has(word)).slice(0, 4).join('-').slice(0, 40).replace(/-+$/, '');

  if (base === '' || !taken.includes(base)) {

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
