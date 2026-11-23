import { describe, expect, it } from 'vitest';

import { CIState } from '../wails/backend';
import { isFinished, progressOfRun, progressOfState } from './ci-progress';

describe('ci-progress', () => {

  it('maakt van de status van een commit een voortgang, en zonder status is het wachten', () => {
    expect(progressOfState(CIState.CIPassed)).toBe('passed');
    expect(progressOfState(CIState.CIFailed)).toBe('failed');
    expect(progressOfState(CIState.CIRunning)).toBe('running');
    expect(progressOfState(CIState.CINone)).toBe('waiting');
    expect(progressOfState(undefined)).toBe('waiting');
  });

  it('geeft bij een run zonder oordeel null', () => {
    expect(progressOfRun('passed')).toBe('passed');
    expect(progressOfRun('running')).toBe('running');
    expect(progressOfRun('')).toBeNull();
  });

  it('noemt alleen geslaagd en gefaald klaar', () => {
    expect(isFinished('passed')).toBe(true);
    expect(isFinished('failed')).toBe(true);
    expect(isFinished('running')).toBe(false);
    expect(isFinished('waiting')).toBe(false);
    expect(isFinished(undefined)).toBe(false);
  });
});
