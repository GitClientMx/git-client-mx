import { ScheduleRecord } from '../../core/wails/backend';

/** De uitkomst van een geplande run in gewone woorden. */
export function resultText(result: string): string {

  switch (result) {
    case 'started':
      return 'Started';
    case 'failed':
      return 'Could not start';
    case 'suspended':
      return 'Paused after failures';
    case 'passed':
      return 'Tests passed';
    case 'red':
      return 'Tests red';
    case 'not-run':
      return 'Tests not run';
    default:
      return result;
  }
}

/** De toon van de uitkomst voor de kleur: groen, rood of neutraal. */
export function resultTone(result: string): 'success' | 'danger' | 'muted' {

  if (result === 'passed' || result === 'started') {
    return 'success';
  }

  return result === 'failed' || result === 'suspended' || result === 'red' ? 'danger' : 'muted';
}

/** Waar de run vandaan kwam. */
export function sourceText(source: string): string {

  switch (source) {
    case 'routines':
      return 'Routine';
    case 'tasks':
      return 'Task queue';
    case 'test-round':
      return 'Test round';
    default:
      return source;
  }
}

/** Een moment van de scheduler: alleen het uur voor vandaag, anders met de dag. De nulwaarde van Go (jaar 1) betekent niets. */
export function momentText(moment: Date, now: Date): string | null {

  if (moment.getFullYear() <= 1) {
    return null;
  }

  const sameDay = moment.getFullYear() === now.getFullYear() && moment.getMonth() === now.getMonth() && moment.getDate() === now.getDate();
  const clock = moment.toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' });

  return sameDay ? clock : `${moment.toLocaleDateString('en-GB', { weekday: 'short', day: 'numeric', month: 'short' })} ${clock}`;
}

/** De uitkomsten die bij deze repository horen, de nieuwste eerst (de backend levert ze zo). */
export function recordsOf(history: readonly ScheduleRecord[], root: string | undefined): ScheduleRecord[] {

  return history.filter((record) => record.root === root);
}
