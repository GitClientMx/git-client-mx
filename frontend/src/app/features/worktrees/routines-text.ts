import { RoutineInfo } from '../../core/wails/backend';
import { plural } from '../../shared/format';
import { whenText } from '../start/start-recent';

/** Het ID van de ingebouwde routine die pusht (zoals `BuiltinRoutinePublish` in de backend). */
export const PUBLISH_ROUTINE_ID = 'publish';

/**
 * Of de routine een ritme heeft maar de scheduler hem niet start omdat de gebruiker de publiceerroutine niet toestond
 * vanzelf te draaien (`publishByItself`; `null` zolang de grenzen niet geladen zijn).
 */
export function publishBlocked(routine: RoutineInfo, publishByItself: boolean | null): boolean {

  return routine.id === PUBLISH_ROUTINE_ID && routine.schedule !== '' && !routine.paused && publishByItself === false;
}

/** De stand van een routine, rechts op zijn kaart (canvas D28). */
export type RoutineStand = 'idle' | 'proposal' | 'running' | 'paused';

/** Het ritme als label: "every day at 07:00", "after every merge" of "only when you run it". */
export function routineRhythm(routine: RoutineInfo): string {

  if (routine.schedule.startsWith('daily@')) {
    return `every day at ${routine.schedule.slice('daily@'.length)}`;
  }

  if (routine.schedule === 'daily') {
    return 'every day';
  }

  if (routine.schedule === 'after_merge') {
    return 'after every merge';
  }

  return 'only when you run it';
}

/** Wanneer hij laatst draaide, zoals het startscherm de tijd zegt ("today 18:58", "22 Nov"), of "never ran". */
export function routineLastRun(routine: RoutineInfo, now = new Date()): string {

  return routine.lastRun === null ? 'never ran' : `last run ${whenText(routine.lastRun, now)}`;
}

/**
 * Welke stand de kaart toont: gepauzeerd gaat voor; een open branch met eigen commits is een voorstel dat wacht;
 * een open branch zonder commits is een agent die nog bezig is (running).
 */
export function routineStand(routine: RoutineInfo): RoutineStand {

  if (routine.paused) {
    return 'paused';
  }

  if (routine.openBranch === '') {
    return 'idle';
  }

  return routine.openState === 'proposed' ? 'proposal' : 'running';
}

/** De stand in woorden: "idle", "proposal waiting", "running" of "paused". */
export function standText(stand: RoutineStand): string {

  switch (stand) {
    case 'proposal':
      return 'proposal waiting';
    default:
      return stand;
  }
}

/** Waarom de prullenbak uit staat: de branch van de vorige run is nog open. Leeg als schrappen kan. */
export function whyNotRemove(routine: RoutineInfo): string {

  return routine.openBranch === '' ? '' : `Its branch ${routine.openBranch} is still open: merge or reject it first.`;
}

/** "1 built-in routine removed" of "2 built-in routines removed". */
export function removedText(count: number): string {

  return `${plural(count, 'built-in routine')} removed`;
}

/**
 * Wat de kaart naast het ritme zegt: de laatste run, dat de laatste run niets vond, en hoeveel afwijzingen
 * achter elkaar hij al heeft. De publiceerroutine maakt nooit een commit, dus daar zegt dat niets over de uitkomst.
 */
export function routineStatus(routine: RoutineInfo, now = new Date()): string {

  const parts: string[] = [routineLastRun(routine, now)];

  if (routine.lastResult === 'nothing' && routine.id !== PUBLISH_ROUTINE_ID) {
    parts.push('nothing found');
  }

  if (routine.rejected > 0) {
    parts.push(`${plural(routine.rejected, 'rejection')} in a row`);
  }

  return parts.join(' · ');
}
