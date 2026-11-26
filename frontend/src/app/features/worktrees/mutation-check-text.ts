import { MutationResult, MutationRun } from '../../core/wails/backend';
import { plural } from '../../shared/format';

/** De uitslag in een zin: "2 of 5 mutations survived". Alleen mutaties met een oordeel tellen mee. */
export function mutationSummary(run: MutationRun): string {

  const total = run.killed + run.survived;

  if (total === 0) {

    // Zonder plaatsen in de gewijzigde regels is er niets geprobeerd; dat is iets anders dan mutaties zonder oordeel.
    return run.candidates === 0 ? 'Nothing to try: the changed Go lines have no comparison, && or ||, number or return to change' : 'No mutation gave a verdict';
  }

  return `${run.survived} of ${plural(total, 'mutation')} survived`;
}

/** Eén mutatie: "pkg/p.go:7  == becomes !=". */
export function mutationLabel(result: MutationResult): string {

  return `${result.file}:${result.line}  ${result.original} becomes ${result.replacement}`;
}

/** Wat een uitkomst betekent, in een paar woorden. */
export function outcomeText(outcome: string): string {

  switch (outcome) {
    case 'killed':
      return 'caught by the tests';
    case 'survived':
      return 'survived';
    case 'not-compiling':
      return 'does not compile';
    case 'timed-out':
      return 'timed out';
    case 'untested':
      return 'not tested';
    case 'failing':
      return 'tests already fail';
    default:
      return outcome;
  }
}

/** De kanttekeningen bij de uitslag: wat niet meetelde en wat de check niet kan. */
export function mutationNotes(run: MutationRun): string[] {

  const notes: string[] = [];

  if (run.notCompiling > 0) {
    notes.push(`${plural(run.notCompiling, 'mutation')} did not compile and are not counted.`);
  }

  if (run.timedOut > 0) {
    notes.push(`${plural(run.timedOut, 'mutation')} timed out and are not counted.`);
  }

  if (run.untested > 0) {
    notes.push(`${plural(run.untested, 'mutation')} could not be tested (no tests in the package) and are not counted.`);
  }

  if (run.failing > 0) {
    notes.push(`${plural(run.failing, 'mutation')} are in packages whose tests already fail, and are not counted.`);
  }

  if (run.skipped > 0) {
    notes.push(`Not tried because of the limit of ${run.max}: ${plural(run.skipped, 'more place')} in the changed lines.`);
  }

  if (run.otherFiles > 0) {
    notes.push(`Only Go is checked: ${plural(run.otherFiles, 'changed file')} in other languages was not mutated.`);
  }

  if (run.testFiles === 0 && run.phase === 'done') {
    notes.push('This branch adds or changes no Go tests; the check shows whether the existing tests cover the changed lines.');
  }

  return notes;
}
