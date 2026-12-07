import type { PlannedTask, TaskPlan } from '../../core/wails/backend';
import { listText } from '../../shared/format';

type Placing = TaskPlan['tasks'][number];

/** Eén groep in de lijst: een golf, of wat niet ingedeeld kon worden. */
export interface WaveGroup {
  title: string;
  numbers: number[];
}

/** De golven in volgorde, met wat niet ingedeeld kon worden als laatste. */
export function waveGroups(plan: TaskPlan): WaveGroup[] {

  const groups = plan.waves.map((numbers, index) => ({ title: `Wave ${index + 1}`, numbers }));
  const unplaced = plan.tasks.flatMap((placing, index) => (placing.wave === 0 ? [index + 1] : []));

  return unplaced.length === 0 ? groups : [...groups, { title: 'Not in a wave', numbers: unplaced }];
}

function tasksText(numbers: number[]): string {

  return `${numbers.length === 1 ? 'task' : 'tasks'} ${listText(numbers.map(String))}`;
}

/** Waarom een taak bijzonder is: alleen in haar golf, of niet ingedeeld. */
export function placingNotes(placing: Placing): string[] {

  const notes: string[] = [];

  if (placing.unpredictable) {
    const why = placing.files.length === 0 ? 'Claude named no files' : 'Not every path can be used';

    notes.push(`${why}, so overlap cannot be predicted. It gets a wave of its own.`);
  }

  if (placing.unknown.length > 0) {
    notes.push(`It waits for ${tasksText(placing.unknown)}, which the proposal does not have.`);
  }

  if (placing.cycle) {
    notes.push('It waits for itself: the dependencies form a circle.');
  } else if (placing.blocked.length > 0) {
    notes.push(`It waits for ${tasksText(placing.blocked)}, which is not in a wave.`);
  }

  return notes;
}

/** De opdracht voor het vak: die van Claude, met de verwachte bestanden erbij. */
export function agentTask(task: PlannedTask, placing: Placing | undefined): string {

  const paths = (placing?.files ?? []).filter((file) => file.valid).map((file) => `- ${file.path}`);

  return paths.length === 0 ? task.task : `${task.task}\n\nExpected files (a prediction, not a limit):\n${paths.join('\n')}`;
}
