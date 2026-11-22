/** Hoe ver een stap van een dossier is (docs/ONTWERP-DOSSIERS.md, Stappen). */
export type StepState = 'done' | 'current' | 'todo' | 'skipped';

/** Eén stap van een dossier, zoals "You review". */
export interface DossierStep {
  label: string;
  state: StepState;
  /** Waarom een stap is overgeslagen, of wat hij precies betekent; leeg als het label genoeg zegt. */
  title: string;
}

/** Een stap; de uitleg is leeg tenzij hij gegeven wordt. */
export function step(label: string, state: StepState, title = ''): DossierStep {

  return { label, state, title };
}

/**
 * Kort, voor in een lijst: "You review · 4 of 5". Zonder huidige stap "Done" als alles af of
 * overgeslagen is, en anders leeg.
 */
export function stepSummary(steps: readonly DossierStep[]): string {

  const index = steps.findIndex((s) => s.state === 'current');

  if (index === -1) {
    return steps.length > 0 && steps.every((s) => s.state === 'done' || s.state === 'skipped') ? 'Done' : '';
  }

  return `${steps[index].label} · ${index + 1} of ${steps.length}`;
}
