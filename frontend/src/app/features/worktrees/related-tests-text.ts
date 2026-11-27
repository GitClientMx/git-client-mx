import { RelatedTest, TestReason } from '../../core/wails/backend';
import { plural } from '../../shared/format';

/** De bestandsnaam zonder map: de reden hoeft het pad niet te herhalen. */
function baseName(file: string): string {

  return file.split('/').pop() ?? file;
}

/** Eén reden in een paar woorden: "name matches parser.go", "changed with parser.go in 12 commits" of, per regel, "changed with the same lines of parser.go in 3 commits". */
export function reasonText(reason: TestReason): string {

  switch (reason.kind) {
    case 'changed':
      return 'changed in this branch';
    case 'name':
      return `name matches ${baseName(reason.source)}`;
    case 'line-change':
      return `changed with the same lines of ${baseName(reason.source)} in ${plural(reason.commits, 'commit')}`;
    default:
      return `changed with ${baseName(reason.source)} in ${plural(reason.commits, 'commit')}`;
  }
}

/** Alle redenen van een test achter elkaar. */
export function reasonsText(test: RelatedTest): string {

  return test.reasons.map(reasonText).join('; ');
}

/** De kop boven de lijst: "3 tests, 2 can be run here". */
export function relatedSummary(total: number, unrunnable: number): string {

  const runnable = total - unrunnable;

  return runnable === total ? plural(total, 'test') : `${plural(total, 'test')}, ${runnable} can be run here`;
}
