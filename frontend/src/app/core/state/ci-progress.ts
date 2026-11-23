import { CIState } from '../wails/backend';

/**
 * Hoe ver CI is, in woorden die het scherm kan tonen. `waiting` is: nog geen run of status bekend.
 * Eén plek voor wat de forge zegt, zodat het volgen van een release en het volgen van een push
 * hetzelfde antwoord geven op dezelfde vraag.
 */
export type CiProgress = 'waiting' | 'running' | 'passed' | 'failed';

/** De status van een commit (`CIState`) als voortgang; zonder status of zonder run is het wachten. */
export function progressOfState(state: CIState | undefined): CiProgress {

  switch (state) {
    case CIState.CIPassed:
      return 'passed';
    case CIState.CIFailed:
      return 'failed';
    case CIState.CIRunning:
      return 'running';
    default:
      return 'waiting';
  }
}

/** De uitkomst van één run (`RunInfo.state`) als voortgang; null als de forge geen oordeel geeft (geannuleerd, overgeslagen). */
export function progressOfRun(state: string): CiProgress | null {

  return state === 'passed' || state === 'failed' || state === 'running' ? state : null;
}

/** CI is klaar: er komt geen andere uitkomst meer. */
export function isFinished(progress: string | undefined): boolean {

  return progress === 'passed' || progress === 'failed';
}
