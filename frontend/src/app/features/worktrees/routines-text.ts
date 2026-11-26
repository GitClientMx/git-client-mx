import { RoutineInfo } from '../../core/wails/backend';
import { plural } from '../../shared/format';

/**
 * Wat de lijst met routines over een routine zegt: wanneer hij laatst draaide, welke branch er open
 * staat en hoeveel afwijzingen achter elkaar hij al heeft.
 */
export function routineStatus(routine: RoutineInfo): string {

  const parts: string[] = [];

  if (routine.schedule.startsWith('daily@')) {
    parts.push(`runs every day at ${routine.schedule.slice('daily@'.length)}`);
  } else if (routine.schedule === 'daily') {
    parts.push('runs every day');
  } else if (routine.schedule === 'after_merge') {
    parts.push('runs after every merge');
  }

  parts.push(routine.lastRun === null ? 'never ran' : `last ran ${routine.lastRun.toLocaleString()}`);

  if (routine.lastResult === 'nothing') {
    parts.push('last run: nothing found');
  }

  if (routine.openBranch !== '') {
    parts.push(routine.openState === 'proposed' ? `proposal waiting: ${routine.openBranch}` : `branch ${routine.openBranch} has no proposal yet`);
  }

  if (routine.rejected > 0) {
    parts.push(`${plural(routine.rejected, 'rejection')} in a row`);
  }

  return parts.join(' · ');
}
