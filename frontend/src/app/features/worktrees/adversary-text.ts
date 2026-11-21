import { AdversaryCheck, AdversaryResult, AdversaryRunResult } from '../../core/wails/backend';
import { plural } from '../../shared/format';

/** De uitkomst in een paar woorden voor de kop van het resultaat. */
export function verdictLabel(verdict: string): string {

  switch (verdict) {
    case 'found':
      return 'Found a test that breaks this branch';
    case 'nothing_found':
      return 'Nothing found';
    default:
      return 'Unverified';
  }
}

/** Eén kant van de controle: "fail (exit code 1)", "pass", "do not compile", "time out". */
export function runText(run: AdversaryRunResult): string {

  if (run.passed) {
    return 'pass';
  }

  if (run.timedOut) {
    return 'time out';
  }

  return run.buildFailed ? 'do not compile' : `fail (exit code ${run.exitCode})`;
}

/** De controle in één zin: "On the branch the tests fail (exit code 1); on the base they pass." */
export function checkText(check: AdversaryCheck): string {

  const branch = `On the branch the new tests ${runText(check.branch)}`;

  return check.base === null ? `${branch}; they were not run on the base.` : `${branch}; on the base they ${runText(check.base)}.`;
}

/** Wat de tegenspeler verder aanraakte en wat de app daarmee deed, of een lege tekst. */
export function untouchedText(result: AdversaryResult): string {

  const lines: string[] = [];

  if (result.modified.length > 0) {
    lines.push(`Changed existing test files, which are not checked: ${result.modified.join(', ')}.`);
  }

  if (result.ignored.length > 0) {
    lines.push(`Also touched ${plural(result.ignored.length, 'other file')}, which is ignored: ${result.ignored.join(', ')}.`);
  }

  return lines.join(' ');
}
