import { MutationResult, MutationRun } from '../../core/wails/backend';
import { plural } from '../../shared/format';

/** De uitslag in een zin: "2 of 5 mutations survived". Alleen mutaties met een oordeel tellen mee. */
export function mutationSummary(run: MutationRun): string {

  const total = run.killed + run.survived;

  if (total === 0) {

    // Zonder plaatsen in de gewijzigde regels is er niets geprobeerd; dat is iets anders dan mutaties zonder oordeel.
    if (run.candidates > 0) {
      return 'No mutation gave a verdict';
    }

    return run.safetyNet
      ? 'Nothing to try: the app lines the tests run have no comparison, && or ||, number or true/false to change'
      : 'Nothing to try: the changed lines have no comparison, && or ||, number, true/false or return to change';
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

  if (run.safetyNet) {
    notes.push(run.noReport
      ? 'Safety net: the tests wrote no coverage report that could be read, so the mutations come from all app code.'
      : 'Safety net: the mutations are on app lines that the tests run, so a survivor is a line that runs but is not checked.');
  }

  if (run.skipped > 0) {
    const where = run.safetyNet ? 'in the app code' : 'in the changed lines';

    notes.push(`Not tried because of the limit of ${run.max}: ${plural(run.skipped, 'more place')} ${where}.`);
  }

  if (run.otherFiles > 0) {
    notes.push(`${plural(run.otherFiles, 'changed file')} in a language the check cannot mutate.`);
  }

  if (run.testFiles === 0 && run.phase === 'done' && !run.safetyNet) {
    notes.push('This branch adds or changes no tests; the check shows whether the existing tests cover the changed lines.');
  }

  return notes;
}
